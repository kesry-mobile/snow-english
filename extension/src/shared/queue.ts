import { ApiError } from './api';
import { MAX_QUEUE_SIZE, MAX_SOURCE_URL_BYTES, SYNC_BATCH_SIZE } from './constants';
import type { QueueItem, SaveWordInput } from './types';

/**
 * 离线单词队列的纯函数实现（不依赖 chrome API，便于单元测试）。
 *
 * 队列按入队时间从旧到新排列；同步时取队首批次，成功后按 clientId 出队。
 */

export interface CreateQueueItemOptions {
  clientId?: string;
  capturedAt?: string;
  /** 归属账号 ownerKey(serverUrl, userId)；缺省表示未标记归属，同步时由当前登录账号认领。 */
  owner?: string;
}

/** 按 UTF-8 字节数截断字符串，且不会截断在某个字符中间。 */
export function fitUtf8Bytes(value: string, maxBytes: number): string {
  const bytes = new TextEncoder().encode(value);
  if (bytes.length <= maxBytes) return value;
  let result = '';
  let used = 0;
  for (const char of value) {
    const size = new TextEncoder().encode(char).length;
    if (used + size > maxBytes) break;
    result += char;
    used += size;
  }
  return result;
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
  // 服务端限制 sourceUrl 不超过 2048 字节；超长会导致整批同步被拒绝。
  if (sourceUrl) item.sourceUrl = fitUtf8Bytes(sourceUrl, MAX_SOURCE_URL_BYTES);
  // 归属账号只在本地使用：保存时已登录才记录，不会发送到服务端（见 api.ts）。
  if (options.owner) item.owner = options.owner;
  return item;
}

/**
 * 去重键：同一个账号在同一个页面保存的同一个单词只保留一条待同步记录。
 * 归属账号也是键的一部分：其他账号暂存在队列里的同一个词不算重复，否则切换账号后新保存的词会被丢弃。
 */
export function queueDedupeKey(
  item: Pick<QueueItem, 'word' | 'sourceUrl'> & Partial<Pick<QueueItem, 'owner'>>,
): string {
  return `${item.owner ?? ''}\u0000${item.word.trim().toLowerCase()}\u0000${(item.sourceUrl ?? '').trim()}`;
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

  if (queue.some((existing) => existing.clientId === item.clientId && existing.owner === item.owner)) {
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

/**
 * 当前账号可以同步的条目：没有归属（旧版本或离线保存，由当前登录账号认领）
 * 或归属等于当前 owner 的条目。属于其他账号的条目留在队列中，不会被发送。
 * 单词队列与句子/文章队列共用。
 */
export function selectOwnedItems<T extends { owner?: string }>(queue: readonly T[], owner: string): T[] {
  return queue.filter((item) => item.owner === undefined || item.owner === owner);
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

/**
 * 服务端以 HTTP 400 拒绝了这条内容（响应体是服务端统一的错误结构）：数据本身不合法，重试也不会被接受。
 * 没有服务端错误结构的 400（例如反向代理 / WAF 的拦截页）不算，否则这类错误会把整个队列清空。
 */
export function isRejectedItemError(error: unknown): boolean {
  return error instanceof ApiError && error.status === 400 && error.fromServer;
}

export interface ItemRetryOutcome<T, R> {
  /** 服务端确认的条目及其响应。 */
  accepted: Array<{ item: T; response: R }>;
  /** 单独提交仍被拒绝（400）的条目。 */
  rejected: T[];
  /** 遇到 400 以外的错误（401 / 5xx / 网络等）时中止逐条重试，并带回该错误。 */
  error: unknown;
}

/**
 * 服务端拒绝整批内容时（某条不合法或请求体过大），逐条提交：
 * - 确认的条目正常出队；
 * - 仍被 400 拒绝的条目永远不会被接受，交给调用方丢弃，避免堵住整个队列；
 * - 其他错误立即中止，剩余条目保留在队列中等待下次同步。
 */
export async function retryBatchItemByItem<T extends { clientId: string }, R>(
  batch: readonly T[],
  send: (item: T) => Promise<R>,
  isConfirmed: (item: T, response: R) => boolean,
  onRejected?: (item: T, error: unknown) => void,
): Promise<ItemRetryOutcome<T, R>> {
  const outcome: ItemRetryOutcome<T, R> = { accepted: [], rejected: [], error: null };
  for (const item of batch) {
    try {
      const response = await send(item);
      if (!isConfirmed(item, response)) {
        outcome.error = new ApiError('BAD_RESPONSE', '服务端没有确认该条内容，已保留本地队列', 200);
        return outcome;
      }
      outcome.accepted.push({ item, response });
    } catch (error) {
      if (!isRejectedItemError(error)) {
        outcome.error = error;
        return outcome;
      }
      outcome.rejected.push(item);
      onRejected?.(item, error);
    }
  }
  return outcome;
}
