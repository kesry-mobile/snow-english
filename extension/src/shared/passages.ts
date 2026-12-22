import {
  MAX_PASSAGE_QUEUE_SIZE,
  MAX_PASSAGE_SEGMENTS,
  MAX_PASSAGE_SOURCE_URL_LENGTH,
  MAX_PASSAGE_TEXT_LENGTH,
  MAX_PASSAGE_TITLE_LENGTH,
  PASSAGE_SYNC_BATCH_SIZE,
} from './constants';
import type {
  PassageKind,
  PassageQueueItem,
  PassageQueueStats,
  PassageSegment,
  PassageSummary,
  PassageSyncResponseItem,
  SavePassageInput,
  SavePassageResult,
} from './types';

/**
 * 句子/整篇文章保存与同步的纯函数（不依赖 chrome API，便于单元测试）。
 *
 * - normalizePassageInput：整理并裁剪 payload（segments ≤200、原文总长 ≤20000、collectWords 默认 true）；
 * - passageQueue：幂等 clientId、内容去重、队列上限、批量 ≤20；
 * - 分析摘要：从服务端 /passages/sync 响应提取并格式化句子数/单词数/语法点数。
 */

export interface NormalizedPassageInput {
  kind: PassageKind;
  title: string;
  sourceUrl: string;
  segments: PassageSegment[];
  collectWords: boolean;
}

export type NormalizePassageResult =
  | { ok: true; value: NormalizedPassageInput }
  | { ok: false; error: { code: string; message: string } };

/** 规范化保存请求：过滤空段、限制段数与原文总长、补默认值。 */
export function normalizePassageInput(
  input: SavePassageInput,
  fallbackSourceUrl?: string,
): NormalizePassageResult {
  const kind = input.kind;
  if (kind !== 'sentence' && kind !== 'article') {
    return { ok: false, error: { code: 'INVALID_PASSAGE_KIND', message: '不支持的保存类型' } };
  }

  let rawSegments: PassageSegment[] = [];
  if (Array.isArray(input.segments) && input.segments.length > 0) {
    rawSegments = input.segments.map((segment) => ({
      text: typeof segment?.text === 'string' ? segment.text : '',
      translation: typeof segment?.translation === 'string' ? segment.translation : '',
    }));
  } else if (typeof input.text === 'string' && input.text.trim()) {
    rawSegments = [
      { text: input.text, translation: typeof input.translation === 'string' ? input.translation : '' },
    ];
  }

  const segments: PassageSegment[] = [];
  let totalTextLength = 0;
  for (const raw of rawSegments) {
    if (segments.length >= MAX_PASSAGE_SEGMENTS) break;
    const text = raw.text.trim();
    if (!text) continue;
    const remaining = MAX_PASSAGE_TEXT_LENGTH - totalTextLength;
    if (remaining <= 0) break;
    const clipped = text.length > remaining ? text.slice(0, remaining) : text;
    if (!clipped) break;
    totalTextLength += clipped.length;
    segments.push({ text: clipped, translation: raw.translation.trim() });
  }

  if (segments.length === 0) {
    return { ok: false, error: { code: 'EMPTY_PASSAGE', message: '没有可保存的句子或段落' } };
  }

  const title = (input.title ?? '').trim().slice(0, MAX_PASSAGE_TITLE_LENGTH);
  const sourceUrl = (input.sourceUrl ?? fallbackSourceUrl ?? '')
    .trim()
    .slice(0, MAX_PASSAGE_SOURCE_URL_LENGTH);

  return {
    ok: true,
    value: {
      kind,
      title,
      sourceUrl,
      segments,
      // collectWords 默认 true（只有显式传 false 才关闭）
      collectWords: input.collectWords !== false,
    },
  };
}

export interface CreatePassageQueueItemOptions {
  clientId?: string;
  capturedAt?: string;
}

/** 生成队列项；clientId 使用 crypto.randomUUID()，服务端据此幂等去重。 */
export function createPassageQueueItem(
  input: NormalizedPassageInput,
  options: CreatePassageQueueItemOptions = {},
): PassageQueueItem {
  return {
    clientId: options.clientId ?? crypto.randomUUID(),
    kind: input.kind,
    title: input.title,
    sourceUrl: input.sourceUrl,
    segments: input.segments.map((segment) => ({ ...segment })),
    collectWords: input.collectWords,
    capturedAt: options.capturedAt ?? new Date().toISOString(),
  };
}

/** 内容去重键：同一页面上相同 kind + 原文文本的整句/整篇只保留一条待同步记录。 */
export function passageDedupeKey(
  item: Pick<PassageQueueItem, 'kind' | 'sourceUrl' | 'segments'>,
): string {
  const texts = item.segments.map((segment) => segment.text.trim()).join('\n');
  return `${item.kind}\u0000${(item.sourceUrl ?? '').trim()}\u0000${texts}`;
}

export interface PassageEnqueueResult {
  queue: PassageQueueItem[];
  added: boolean;
  duplicate: boolean;
  /** 因超出上限被丢弃的最旧条目数。 */
  dropped: number;
}

export interface PassageEnqueueOptions {
  max?: number;
}

/**
 * 入队：
 * - 相同 clientId 直接忽略；
 * - 相同 kind + sourceUrl + 原文文本视为重复，忽略；
 * - 超过上限时丢弃最旧的条目。
 */
export function enqueuePassage(
  queue: readonly PassageQueueItem[],
  item: PassageQueueItem,
  options: PassageEnqueueOptions = {},
): PassageEnqueueResult {
  const max = Math.max(1, Math.floor(options.max ?? MAX_PASSAGE_QUEUE_SIZE));

  if (queue.some((existing) => existing.clientId === item.clientId)) {
    return { queue: [...queue], added: false, duplicate: true, dropped: 0 };
  }

  const key = passageDedupeKey(item);
  if (queue.some((existing) => passageDedupeKey(existing) === key)) {
    return { queue: [...queue], added: false, duplicate: true, dropped: 0 };
  }

  const next = [...queue, item];
  let dropped = 0;
  while (next.length > max) {
    next.shift();
    dropped += 1;
  }
  return { queue: next, added: true, duplicate: false, dropped };
}

/** 取队首一批待同步条目（默认 ≤20）。 */
export function takePassageBatch(
  queue: readonly PassageQueueItem[],
  limit: number = PASSAGE_SYNC_BATCH_SIZE,
): PassageQueueItem[] {
  if (limit <= 0) return [];
  return queue.slice(0, limit);
}

/** 按 clientId 移除已同步（服务端已接受或判定为重复）的条目。 */
export function removePassageByClientIds(
  queue: readonly PassageQueueItem[],
  clientIds: Iterable<string>,
): PassageQueueItem[] {
  const ids = clientIds instanceof Set ? clientIds : new Set(clientIds);
  if (ids.size === 0) return [...queue];
  return queue.filter((item) => !ids.has(item.clientId));
}

/** 队列分批（测试与调试用）。 */
export function chunkPassageQueue(
  queue: readonly PassageQueueItem[],
  size: number = PASSAGE_SYNC_BATCH_SIZE,
): PassageQueueItem[][] {
  const batchSize = Math.max(1, Math.floor(size));
  const batches: PassageQueueItem[][] = [];
  for (let i = 0; i < queue.length; i += batchSize) {
    batches.push(queue.slice(i, i + batchSize));
  }
  return batches;
}

export function passageQueueStats(queue: readonly PassageQueueItem[]): PassageQueueStats {
  let sentences = 0;
  let articles = 0;
  for (const item of queue) {
    if (item.kind === 'article') articles += 1;
    else sentences += 1;
  }
  return { total: queue.length, sentences, articles };
}

/** 从 /passages/sync 的响应项生成摘要；响应缺少 kind 时用 fallbackKind。 */
export function passageSummaryFromSyncItem(
  item: PassageSyncResponseItem,
  fallbackKind: PassageKind = 'sentence',
): PassageSummary {
  return {
    clientId: item.clientId,
    id: Number.isFinite(item.id) ? item.id : null,
    status: item.status,
    kind: item.kind ?? fallbackKind,
    sentenceCount: item.sentenceCount,
    wordCount: item.wordCount,
    grammarCount: item.grammarCount,
    collectedWords: item.collectedWords,
  };
}

/** 分析摘要文案：句子数 · 单词数 · 语法点数（以及自动收集的单词数）。 */
export function formatPassageSummary(
  summary: Pick<PassageSummary, 'sentenceCount' | 'wordCount' | 'grammarCount' | 'collectedWords'>,
): string {
  const parts = [
    `${summary.sentenceCount} 句`,
    `${summary.wordCount} 词`,
    `${summary.grammarCount} 个语法点`,
  ];
  if (summary.collectedWords > 0) parts.push(`收集 ${summary.collectedWords} 个单词`);
  return parts.join(' · ');
}

/** 保存成功/暂存后的用户提示（content 卡片与 popup 共用）。 */
export function describePassageSave(label: string, result: SavePassageResult): string {
  if (result.analysis) {
    return `已保存${label}：${formatPassageSummary(result.analysis)}`;
  }
  if (result.duplicate && !result.synced) {
    return `该${label}已在待同步队列中`;
  }
  if (result.loginRequired) {
    return `已暂存${label}，登录后自动同步`;
  }
  if (result.synced) {
    return `已保存${label}，等待分析`;
  }
  return `已保存${label}，等待同步`;
}
