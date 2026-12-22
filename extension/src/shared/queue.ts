import { MAX_QUEUE_SIZE, SYNC_BATCH_SIZE } from './constants';
import type { QueueItem, SaveWordInput } from './types';

/**
 * 离线单词队列的纯函数实现（不依赖 chrome API，便于单元测试）。
 *
 * 队列按入队时间从旧到新排列；同步时取队首批次，成功后按 clientId 出队。
 */

export interface CreateQueueItemOptions {
  clientId?: string;
  capturedAt?: string;
}

/** 生成队列项；clientId 使用 crypto.randomUUID()，服务端据此幂等去重。 */
export function createQueueItem(input: SaveWordInput, options: CreateQueueItemOptions = {}): QueueItem {
  const word = input.word.trim();
  const translation = (input.translation ?? '').trim();
  const item: QueueItem = {
    clientId: options.clientId ?? crypto.randomUUID(),
    word,
    translation,
    source: 'extension',
    capturedAt: options.capturedAt ?? new Date().toISOString(),
  };
  const phonetic = input.phonetic?.trim();
  if (phonetic) item.phonetic = phonetic;
  const context = input.context?.trim();
  if (context) item.context = context;
  const sourceUrl = input.sourceUrl?.trim();
  if (sourceUrl) item.sourceUrl = sourceUrl;
  return item;
}

/** 去重键：同一个单词在同一页面只保留一条待同步记录。 */
export function queueDedupeKey(item: Pick<QueueItem, 'word' | 'sourceUrl'>): string {
  return `${item.word.trim().toLowerCase()}\u0000${(item.sourceUrl ?? '').trim()}`;
}

export interface EnqueueResult {
  queue: QueueItem[];
  /** 是否真正加入队列（false 表示重复）。 */
  added: boolean;
  duplicate: boolean;
  /** 因超出上限被丢弃的最旧条目数。 */
  dropped: number;
}

export interface EnqueueOptions {
  max?: number;
}

/**
 * 入队：
 * - 相同 clientId 直接忽略；
 * - 相同 word + sourceUrl（忽略大小写与首尾空白）视为重复，忽略；
 * - 超过上限时丢弃最旧的条目。
 */
export function enqueueWord(
  queue: readonly QueueItem[],
  item: QueueItem,
  options: EnqueueOptions = {},
): EnqueueResult {
  const max = Math.max(1, Math.floor(options.max ?? MAX_QUEUE_SIZE));

  if (queue.some((existing) => existing.clientId === item.clientId)) {
    return { queue: [...queue], added: false, duplicate: true, dropped: 0 };
  }

  const key = queueDedupeKey(item);
  if (queue.some((existing) => queueDedupeKey(existing) === key)) {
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

/** 取队首一批待同步条目（默认 ≤100）。 */
export function takeBatch(queue: readonly QueueItem[], limit: number = SYNC_BATCH_SIZE): QueueItem[] {
  if (limit <= 0) return [];
  return queue.slice(0, limit);
}

/** 按 clientId 移除已同步（服务端已接受或判定为重复）的条目。 */
export function removeByClientIds(queue: readonly QueueItem[], clientIds: Iterable<string>): QueueItem[] {
  const ids = clientIds instanceof Set ? clientIds : new Set(clientIds);
  if (ids.size === 0) return [...queue];
  return queue.filter((item) => !ids.has(item.clientId));
}

/** 队列分批（测试与调试用）。 */
export function chunkQueue(queue: readonly QueueItem[], size: number = SYNC_BATCH_SIZE): QueueItem[][] {
  const batchSize = Math.max(1, Math.floor(size));
  const batches: QueueItem[][] = [];
  for (let i = 0; i < queue.length; i += batchSize) {
    batches.push(queue.slice(i, i + batchSize));
  }
  return batches;
}
