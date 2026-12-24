import { describe, expect, it } from 'vitest';
import { ApiError } from '../src/shared/api';
import { ownerKey } from '../src/shared/constants';
import {
  fitUtf8Bytes,
  chunkQueue,
  createQueueItem,
  enqueueWord,
  isRejectedItemError,
  removeByClientIds,
  retryBatchItemByItem,
  selectOwnedItems,
  takeBatch,
} from '../src/shared/queue';
import type { QueueItem } from '../src/shared/types';

function makeItem(overrides: Partial<QueueItem> = {}): QueueItem {
  return {
    clientId: 'client-1',
    word: 'abandon',
    translation: '放弃',
    source: 'extension',
    capturedAt: '2026-01-01T00:00:00.000Z',
    ...overrides,
  };
}

describe('createQueueItem', () => {
  it('trims fields and fills defaults', () => {
    const item = createQueueItem(
      { word: '  abandon  ', translation: '  放弃；抛弃  ', context: '  They abandoned the plan.  ' },
      { clientId: 'fixed-id', capturedAt: '2026-12-22T08:00:00.000Z' },
    );
    expect(item).toEqual({
      clientId: 'fixed-id',
      word: 'abandon',
      translation: '放弃；抛弃',
      context: 'They abandoned the plan.',
      source: 'extension',
      capturedAt: '2026-12-22T08:00:00.000Z',
    });
  });

  it('generates unique UUID clientIds by default', () => {
    const first = createQueueItem({ word: 'hello', translation: '你好' });
    const second = createQueueItem({ word: 'world', translation: '世界' });
    expect(first.clientId).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i);
    expect(first.clientId).not.toBe(second.clientId);
    expect(first.capturedAt).toMatch(/^\d{4}-\d{2}-\d{2}T/);
  });

  it('omits optional fields when empty', () => {
    const item = createQueueItem({ word: 'hi', translation: '' });
    expect(item).not.toHaveProperty('context');
    expect(item).not.toHaveProperty('phonetic');
    expect(item).not.toHaveProperty('sourceUrl');
    expect(item.translation).toBe('');
  });

  it('caps sourceUrl at 2048 UTF-8 bytes so the server accepts the batch', () => {
    const item = createQueueItem({
      word: 'hi',
      translation: '',
      sourceUrl: `https://example.com/${'a'.repeat(3000)}`,
    });
    expect(item.sourceUrl).toHaveLength(2048);
  });
});

describe('fitUtf8Bytes', () => {
  it('keeps values within the byte limit', () => {
    expect(fitUtf8Bytes('https://example.com/a', 2048)).toBe('https://example.com/a');
  });

  it('cuts by UTF-8 bytes without splitting a character', () => {
    expect(fitUtf8Bytes('a'.repeat(3000), 2048)).toHaveLength(2048);
    // 每个汉字占 3 字节：2048 字节容纳 682 个完整字符。
    expect(fitUtf8Bytes('汉'.repeat(1000), 2048)).toHaveLength(682);
  });
});

describe('enqueueWord', () => {
  it('appends a new item without mutating the input queue', () => {
    const queue = [makeItem()];
    const result = enqueueWord(queue, makeItem({ clientId: 'client-2', word: 'bright' }));
    expect(result.added).toBe(true);
    expect(result.duplicate).toBe(false);
    expect(result.queue).toHaveLength(2);
    expect(result.queue[1].clientId).toBe('client-2');
    expect(queue).toHaveLength(1);
  });

  it('ignores duplicate clientId', () => {
    const queue = [makeItem()];
    const result = enqueueWord(queue, makeItem({ word: 'different-word' }));
    expect(result.added).toBe(false);
    expect(result.duplicate).toBe(true);
    expect(result.queue).toHaveLength(1);
  });

  it('dedupes same word + sourceUrl case-insensitively', () => {
    const queue = [makeItem({ word: 'Abandon', sourceUrl: 'https://example.com/a' })];
    const result = enqueueWord(
      queue,
      makeItem({
        clientId: 'client-2',
        word: '  abandon ',
        sourceUrl: 'https://example.com/a',
      }),
    );
    expect(result.added).toBe(false);
    expect(result.duplicate).toBe(true);
    expect(result.queue).toHaveLength(1);
  });

  it('keeps the same word captured on different pages', () => {
    const queue = [makeItem({ word: 'abandon', sourceUrl: 'https://example.com/a' })];
    const result = enqueueWord(
      queue,
      makeItem({ clientId: 'client-2', word: 'abandon', sourceUrl: 'https://example.com/b' }),
    );
    expect(result.added).toBe(true);
    expect(result.queue).toHaveLength(2);
  });

  it('does not treat another account\'s pending word as a duplicate', () => {
    const queue = [{ ...makeItem({ clientId: 'a', word: 'hello' }), owner: 'https://api.example.com|1' }];
    const result = enqueueWord(queue, {
      ...makeItem({ clientId: 'b', word: 'hello' }),
      owner: 'https://api.example.com|2',
    });
    expect(result.added).toBe(true);
    expect(result.duplicate).toBe(false);
    expect(result.queue.map((item) => item.clientId)).toEqual(['a', 'b']);
    // The same account saving the same word again is still a duplicate.
    const again = enqueueWord(result.queue, {
      ...makeItem({ clientId: 'c', word: 'hello' }),
      owner: 'https://api.example.com|2',
    });
    expect(again.added).toBe(false);
    expect(again.duplicate).toBe(true);
  });

  it('drops the oldest items when exceeding the limit', () => {
    const queue = Array.from({ length: 5 }, (_, index) =>
      makeItem({ clientId: `c${index}`, word: `word${index}`, sourceUrl: `https://example.com/${index}` }),
    );
    const result = enqueueWord(
      queue,
      makeItem({ clientId: 'c5', word: 'word5', sourceUrl: 'https://example.com/5' }),
      { max: 5 },
    );
    expect(result.added).toBe(true);
    expect(result.dropped).toBe(1);
    expect(result.queue).toHaveLength(5);
    expect(result.queue.map((item) => item.clientId)).toEqual(['c1', 'c2', 'c3', 'c4', 'c5']);
  });
});

describe('takeBatch / removeByClientIds / chunkQueue', () => {
  it('takes at most 100 items by default', () => {
    const queue = Array.from({ length: 150 }, (_, index) =>
      makeItem({ clientId: `c${index}`, word: `word${index}` }),
    );
    const batch = takeBatch(queue);
    expect(batch).toHaveLength(100);
    expect(batch[0].clientId).toBe('c0');
    expect(batch[99].clientId).toBe('c99');
    expect(queue).toHaveLength(150);
  });

  it('honours an explicit batch size', () => {
    const queue = Array.from({ length: 10 }, (_, index) =>
      makeItem({ clientId: `c${index}`, word: `word${index}` }),
    );
    expect(takeBatch(queue, 3).map((item) => item.clientId)).toEqual(['c0', 'c1', 'c2']);
    expect(takeBatch(queue, 0)).toEqual([]);
  });

  it('removes only acknowledged clientIds', () => {
    const queue = [
      makeItem({ clientId: 'a' }),
      makeItem({ clientId: 'b' }),
      makeItem({ clientId: 'c' }),
    ];
    const remaining = removeByClientIds(queue, new Set(['a', 'c', 'unknown']));
    expect(remaining.map((item) => item.clientId)).toEqual(['b']);
    expect(queue).toHaveLength(3);
  });

  it('returns all items when no ids are given', () => {
    const queue = [makeItem({ clientId: 'a' })];
    expect(removeByClientIds(queue, new Set())).toHaveLength(1);
  });

  it('chunks the queue into batches of 100', () => {
    const queue = Array.from({ length: 250 }, (_, index) =>
      makeItem({ clientId: `c${index}`, word: `word${index}` }),
    );
    const chunks = chunkQueue(queue);
    expect(chunks.map((chunk) => chunk.length)).toEqual([100, 100, 50]);
    expect(chunks[2][0].clientId).toBe('c200');
  });
});

describe('retryBatchItemByItem', () => {
  const item = (clientId: string): QueueItem => makeItem({ clientId, word: `word-${clientId}` });
  const isConfirmed = (it: QueueItem, response: { items: { clientId: string }[] }): boolean =>
    response.items.some((result) => result.clientId === it.clientId);
  const accept = async (it: QueueItem): Promise<{ items: { clientId: string }[] }> => ({
    items: [{ clientId: it.clientId }],
  });

  it('accepts confirmed items and reports the ones the server rejects with 400', async () => {
    const sent: string[] = [];
    const rejected: string[] = [];
    const outcome = await retryBatchItemByItem(
      [item('a'), item('b'), item('c')],
      async (it) => {
        sent.push(it.clientId);
        if (it.clientId === 'b') throw new ApiError('BAD_REQUEST', '第 2 条字段过长', 400, true);
        return accept(it);
      },
      isConfirmed,
      (it) => rejected.push(it.clientId),
    );

    expect(sent).toEqual(['a', 'b', 'c']);
    expect(outcome.accepted.map(({ item: it }) => it.clientId)).toEqual(['a', 'c']);
    expect(outcome.rejected.map((it) => it.clientId)).toEqual(['b']);
    expect(rejected).toEqual(['b']);
    expect(outcome.error).toBeNull();
  });

  it('stops at the first other error so the remaining items are retried later', async () => {
    const sent: string[] = [];
    const outcome = await retryBatchItemByItem(
      [item('a'), item('b'), item('c')],
      async (it) => {
        sent.push(it.clientId);
        if (it.clientId === 'b') throw new ApiError('UNAUTHORIZED', '需要登录', 401, true);
        return accept(it);
      },
      isConfirmed,
    );

    expect(sent).toEqual(['a', 'b']);
    expect(outcome.accepted).toHaveLength(1);
    expect(outcome.rejected).toHaveLength(0);
    expect((outcome.error as ApiError).status).toBe(401);
  });

  it('reports an item the server did not acknowledge instead of dropping it', async () => {
    const outcome = await retryBatchItemByItem(
      [item('a'), item('b')],
      async () => ({ items: [] }),
      isConfirmed,
    );

    expect(outcome.accepted).toHaveLength(0);
    expect(outcome.rejected).toHaveLength(0);
    expect((outcome.error as ApiError).code).toBe('BAD_RESPONSE');
  });

  it('treats only HTTP 400 as a permanent rejection', () => {
    expect(isRejectedItemError(new ApiError('BAD_REQUEST', 'bad', 400, true))).toBe(true);
    // 没有服务端错误结构的 400（代理 / WAF 的拦截页）不能当作数据无效，否则会清空整个队列。
    expect(isRejectedItemError(new ApiError('BAD_REQUEST', '请求参数有误', 400))).toBe(false);
    expect(isRejectedItemError(new ApiError('UNAUTHORIZED', 'expired', 401))).toBe(false);
    expect(isRejectedItemError(new ApiError('INTERNAL', 'boom', 500))).toBe(false);
    expect(isRejectedItemError(new Error('boom'))).toBe(false);
    expect(isRejectedItemError(null)).toBe(false);
  });
});

describe('selectOwnedItems / ownerKey', () => {
  const owned = (clientId: string, owner?: string): QueueItem => {
    const it = makeItem({ clientId, word: `word-${clientId}` });
    return owner ? { ...it, owner } : it;
  };

  it('builds the owner key from the normalized server url and the user id', () => {
    expect(ownerKey('https://api.example.com/', 7)).toBe('https://api.example.com|7');
  });

  it('selects unowned and own items and leaves other accounts\' items in the queue', () => {
    const queue = [owned('a'), owned('b', 'https://api.example.com|1'), owned('c', 'https://api.example.com|2')];
    expect(selectOwnedItems(queue, 'https://api.example.com|1').map((it) => it.clientId)).toEqual(['a', 'b']);
    expect(selectOwnedItems(queue, 'https://api.example.com|2').map((it) => it.clientId)).toEqual(['a', 'c']);
    // The input queue is not modified.
    expect(queue).toHaveLength(3);
  });
});
