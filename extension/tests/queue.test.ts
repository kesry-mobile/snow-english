import { describe, expect, it } from 'vitest';
import {
  chunkQueue,
  createQueueItem,
  enqueueWord,
  removeByClientIds,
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
