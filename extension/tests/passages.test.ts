import { describe, expect, it } from 'vitest';
import { ApiError, parsePassageSyncResponse, syncPassages } from '../src/shared/api';
import {
  MAX_PASSAGE_SEGMENTS,
  MAX_PASSAGE_TEXT_LENGTH,
  PASSAGE_SYNC_BATCH_SIZE,
} from '../src/shared/constants';
import {
  chunkPassageQueue,
  createPassageQueueItem,
  describePassageSave,
  enqueuePassage,
  formatPassageSummary,
  normalizePassageInput,
  passageDedupeKey,
  passageQueueStats,
  passageSummaryFromSyncItem,
  removePassageByClientIds,
  takePassageBatch,
} from '../src/shared/passages';
import type { NormalizedPassageInput } from '../src/shared/passages';
import type {
  FetchLike,
  PassageKind,
  PassageQueueItem,
  PassageSyncResponseItem,
  SavePassageResult,
} from '../src/shared/types';

function makeNormalized(overrides: Partial<NormalizedPassageInput> = {}): NormalizedPassageInput {
  return {
    kind: 'sentence',
    title: '',
    sourceUrl: 'https://example.com/article',
    segments: [{ text: 'They abandoned the plan yesterday.', translation: '他们昨天放弃了这个计划。' }],
    collectWords: true,
    ...overrides,
  };
}

function makeItem(clientId: string, overrides: Partial<NormalizedPassageInput> = {}): PassageQueueItem {
  return createPassageQueueItem(makeNormalized(overrides), {
    clientId,
    capturedAt: '2026-12-22T08:00:00.000Z',
  });
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function makeResponseItem(
  overrides: Partial<PassageSyncResponseItem> = {},
): PassageSyncResponseItem {
  return {
    clientId: 'c1',
    id: 12,
    status: 'created',
    kind: 'sentence',
    sentenceCount: 1,
    wordCount: 5,
    grammarCount: 2,
    collectedWords: 4,
    sentences: [
      {
        id: 31,
        text: 'They abandoned the plan yesterday.',
        translation: '他们昨天放弃了这个计划。',
        grammar: [
          {
            code: 'past_simple',
            label: '一般过去时',
            explanation: '表示过去发生的动作或状态。',
            evidence: 'abandoned',
          },
        ],
        words: ['abandon', 'plan', 'yesterday'],
        matchedWordIds: [101],
      },
    ],
    ...overrides,
  };
}

function makePassageResult(overrides: Partial<SavePassageResult> = {}): SavePassageResult {
  return {
    added: true,
    duplicate: false,
    pending: 0,
    synced: false,
    loginRequired: false,
    dropped: 0,
    analysis: null,
    ...overrides,
  };
}

// ---------------------------------------------------------------------------
// payload 规范化
// ---------------------------------------------------------------------------

describe('normalizePassageInput', () => {
  it('trims fields and defaults collectWords to true', () => {
    const result = normalizePassageInput({
      kind: 'sentence',
      sourceUrl: '  https://example.com/a  ',
      segments: [{ text: '  Hello world.  ', translation: '  你好世界。  ' }],
    });
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value).toEqual({
      kind: 'sentence',
      title: '',
      sourceUrl: 'https://example.com/a',
      segments: [{ text: 'Hello world.', translation: '你好世界。' }],
      collectWords: true,
    });
  });

  it('accepts text + translation as a single segment', () => {
    const result = normalizePassageInput({
      kind: 'article',
      title: '  My day  ',
      text: '  I went to school.  ',
      translation: '  我去上学了。  ',
    });
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.kind).toBe('article');
    expect(result.value.title).toBe('My day');
    expect(result.value.segments).toEqual([{ text: 'I went to school.', translation: '我去上学了。' }]);
  });

  it('uses fallbackSourceUrl and respects collectWords=false', () => {
    const result = normalizePassageInput(
      {
        kind: 'sentence',
        segments: [{ text: 'Hello world.', translation: '你好世界。' }],
        collectWords: false,
      },
      'https://fallback.example/page',
    );
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.sourceUrl).toBe('https://fallback.example/page');
    expect(result.value.collectWords).toBe(false);
  });

  it('drops empty segments', () => {
    const result = normalizePassageInput({
      kind: 'article',
      segments: [
        { text: '   ', translation: '空' },
        { text: 'First sentence.', translation: '第一句。' },
        { text: '', translation: '空' },
        { text: 'Second sentence.', translation: '' },
      ],
    });
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.segments).toEqual([
      { text: 'First sentence.', translation: '第一句。' },
      { text: 'Second sentence.', translation: '' },
    ]);
  });

  it('rejects invalid kinds and empty passages', () => {
    const badKind = normalizePassageInput({
      kind: 'invalid' as PassageKind,
      segments: [{ text: 'Hello.', translation: '' }],
    });
    expect(badKind).toMatchObject({ ok: false, error: { code: 'INVALID_PASSAGE_KIND' } });

    const empty = normalizePassageInput({ kind: 'sentence', segments: [{ text: '  ', translation: ' ' }] });
    expect(empty).toMatchObject({ ok: false, error: { code: 'EMPTY_PASSAGE' } });

    const noSegments = normalizePassageInput({ kind: 'sentence', segments: [] });
    expect(noSegments).toMatchObject({ ok: false, error: { code: 'EMPTY_PASSAGE' } });
  });

  it('caps segments at 200', () => {
    const segments = Array.from({ length: MAX_PASSAGE_SEGMENTS + 5 }, (_, index) => ({
      text: `Sentence number ${index}.`,
      translation: '',
    }));
    const result = normalizePassageInput({ kind: 'article', segments });
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.segments).toHaveLength(MAX_PASSAGE_SEGMENTS);
    expect(result.value.segments[MAX_PASSAGE_SEGMENTS - 1].text).toBe(
      `Sentence number ${MAX_PASSAGE_SEGMENTS - 1}.`,
    );
  });

  it('caps total source text at 20000 characters', () => {
    const result = normalizePassageInput({
      kind: 'article',
      segments: [
        { text: 'a'.repeat(15000), translation: 'x' },
        { text: 'b'.repeat(10000), translation: 'y' },
        { text: 'c', translation: 'z' },
      ],
    });
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.segments).toHaveLength(2);
    expect(result.value.segments[0].text).toHaveLength(15000);
    expect(result.value.segments[1].text).toHaveLength(5000);
    const total = result.value.segments.reduce((sum, segment) => sum + segment.text.length, 0);
    expect(total).toBe(MAX_PASSAGE_TEXT_LENGTH);
  });

  it('skips segments without letters or digits, which the server rejects', () => {
    const symbolsOnly = normalizePassageInput({
      kind: 'sentence',
      segments: [{ text: '……', translation: '……' }],
    });
    expect(symbolsOnly).toMatchObject({ ok: false, error: { code: 'EMPTY_PASSAGE' } });

    const mixed = normalizePassageInput({
      kind: 'article',
      segments: [
        { text: '——', translation: '' },
        { text: 'Hello.', translation: '你好。' },
      ],
    });
    expect(mixed.ok).toBe(true);
    if (!mixed.ok) return;
    expect(mixed.value.segments).toEqual([{ text: 'Hello.', translation: '你好。' }]);
  });

  it('caps the total translation length at 20000 characters', () => {
    const result = normalizePassageInput({
      kind: 'article',
      segments: [
        { text: 'First sentence.', translation: '译'.repeat(15000) },
        { text: 'Second sentence.', translation: '译'.repeat(10000) },
      ],
    });
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.segments[0].translation).toHaveLength(15000);
    expect(result.value.segments[1].translation).toHaveLength(5000);
  });
});

// ---------------------------------------------------------------------------
// passageQueue
// ---------------------------------------------------------------------------

describe('passageQueue', () => {
  it('creates queue items with unique UUID clientIds', () => {
    const first = createPassageQueueItem(makeNormalized());
    const second = createPassageQueueItem(makeNormalized());
    expect(first.clientId).toMatch(
      /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i,
    );
    expect(first.clientId).not.toBe(second.clientId);
    expect(first.kind).toBe('sentence');
    expect(first.segments).toEqual(makeNormalized().segments);
    expect(first.capturedAt).toMatch(/^\d{4}-\d{2}-\d{2}T/);
  });

  it('appends new items without mutating the input queue', () => {
    const queue = [makeItem('c1')];
    const result = enqueuePassage(queue, makeItem('c2', { segments: [{ text: 'Another sentence.', translation: '另一句。' }] }));
    expect(result.added).toBe(true);
    expect(result.duplicate).toBe(false);
    expect(result.queue).toHaveLength(2);
    expect(result.queue[1].clientId).toBe('c2');
    expect(queue).toHaveLength(1);
  });

  it('ignores duplicate clientIds', () => {
    const queue = [makeItem('c1')];
    const result = enqueuePassage(
      queue,
      makeItem('c1', { segments: [{ text: 'Different text.', translation: '' }] }),
    );
    expect(result.added).toBe(false);
    expect(result.duplicate).toBe(true);
    expect(result.queue).toHaveLength(1);
  });

  it('dedupes identical content on the same page', () => {
    const queue = [makeItem('c1')];
    const result = enqueuePassage(queue, {
      ...makeItem('c2'),
      // 文本相同但译文不同，也视为同一条（按 kind + sourceUrl + 原文去重）
      segments: [{ text: 'They abandoned the plan yesterday.', translation: '不同的译文' }],
    });
    expect(result.added).toBe(false);
    expect(result.duplicate).toBe(true);
    expect(result.queue).toHaveLength(1);
    expect(passageDedupeKey(queue[0])).toContain('sentence');
  });

  it('keeps identical text from a different page or of a different kind', () => {
    const queue = [makeItem('c1')];
    const otherPage = enqueuePassage(
      queue,
      makeItem('c2', { sourceUrl: 'https://example.com/other' }),
    );
    expect(otherPage.added).toBe(true);
    expect(otherPage.queue).toHaveLength(2);

    const otherKind = enqueuePassage(
      queue,
      makeItem('c3', { kind: 'article' }),
    );
    expect(otherKind.added).toBe(true);
    expect(otherKind.queue).toHaveLength(2);
  });

  it('drops the oldest items when exceeding the limit', () => {
    const queue = Array.from({ length: 5 }, (_, index) =>
      makeItem(`c${index}`, { segments: [{ text: `Sentence ${index}.`, translation: '' }] }),
    );
    const result = enqueuePassage(
      queue,
      makeItem('c5', { segments: [{ text: 'Sentence 5.', translation: '' }] }),
      { max: 5 },
    );
    expect(result.added).toBe(true);
    expect(result.dropped).toBe(1);
    expect(result.queue.map((item) => item.clientId)).toEqual(['c1', 'c2', 'c3', 'c4', 'c5']);
  });

  it('takes batches of at most 20 by default', () => {
    const queue = Array.from({ length: 45 }, (_, index) =>
      makeItem(`c${index}`, { segments: [{ text: `Sentence ${index}.`, translation: '' }] }),
    );
    const batch = takePassageBatch(queue);
    expect(batch).toHaveLength(PASSAGE_SYNC_BATCH_SIZE);
    expect(batch[0].clientId).toBe('c0');
    expect(batch[19].clientId).toBe('c19');
    expect(takePassageBatch(queue, 0)).toEqual([]);
    expect(takePassageBatch(queue, 3).map((item) => item.clientId)).toEqual(['c0', 'c1', 'c2']);
  });

  it('removes acknowledged clientIds and keeps the rest', () => {
    const queue = [makeItem('a'), makeItem('b'), makeItem('c')];
    const remaining = removePassageByClientIds(queue, new Set(['a', 'c', 'unknown']));
    expect(remaining.map((item) => item.clientId)).toEqual(['b']);
    expect(queue).toHaveLength(3);
    expect(removePassageByClientIds(queue, new Set())).toHaveLength(3);
  });

  it('chunks the queue into batches of 20', () => {
    const queue = Array.from({ length: 45 }, (_, index) =>
      makeItem(`c${index}`, { segments: [{ text: `Sentence ${index}.`, translation: '' }] }),
    );
    expect(chunkPassageQueue(queue).map((chunk) => chunk.length)).toEqual([20, 20, 5]);
  });

  it('computes sentence/article stats', () => {
    const queue = [
      makeItem('s1', { kind: 'sentence' }),
      makeItem('a1', { kind: 'article', segments: [{ text: 'Article text.', translation: '' }] }),
      makeItem('s2', { kind: 'sentence', segments: [{ text: 'Second sentence.', translation: '' }] }),
    ];
    expect(passageQueueStats(queue)).toEqual({ total: 3, sentences: 2, articles: 1 });
    expect(passageQueueStats([])).toEqual({ total: 0, sentences: 0, articles: 0 });
  });
});

// ---------------------------------------------------------------------------
// 分析摘要
// ---------------------------------------------------------------------------

describe('passage analysis summaries', () => {
  it('builds a summary from a sync response item', () => {
    const summary = passageSummaryFromSyncItem(makeResponseItem());
    expect(summary).toEqual({
      clientId: 'c1',
      id: 12,
      status: 'created',
      kind: 'sentence',
      sentenceCount: 1,
      wordCount: 5,
      grammarCount: 2,
      collectedWords: 4,
    });
  });

  it('uses the fallback kind when the response omits kind', () => {
    const summary = passageSummaryFromSyncItem(
      makeResponseItem({ kind: undefined }),
      'article',
    );
    expect(summary.kind).toBe('article');
  });

  it('formats sentence/word/grammar counts', () => {
    expect(
      formatPassageSummary({ sentenceCount: 1, wordCount: 5, grammarCount: 2, collectedWords: 4 }),
    ).toBe('1 句 · 5 词 · 2 个语法点 · 收集 4 个单词');
    expect(
      formatPassageSummary({ sentenceCount: 12, wordCount: 80, grammarCount: 15, collectedWords: 0 }),
    ).toBe('12 句 · 80 词 · 15 个语法点');
  });

  it('describes saved/queued results', () => {
    const analysis = {
      clientId: 'c1',
      id: 12,
      status: 'created',
      kind: 'sentence' as const,
      sentenceCount: 1,
      wordCount: 5,
      grammarCount: 2,
      collectedWords: 4,
    };
    expect(describePassageSave('句子', makePassageResult({ synced: true, analysis }))).toBe(
      '已保存句子：1 句 · 5 词 · 2 个语法点 · 收集 4 个单词',
    );
    expect(describePassageSave('整篇', makePassageResult({ duplicate: true }))).toBe(
      '该整篇已在待同步队列中',
    );
    expect(describePassageSave('整篇', makePassageResult({ loginRequired: true }))).toBe(
      '已暂存整篇，登录后自动同步',
    );
    expect(describePassageSave('整篇', makePassageResult({ synced: true }))).toBe(
      '已保存整篇，等待分析',
    );
    expect(describePassageSave('整篇', makePassageResult())).toBe('已保存整篇，等待同步');
  });
});

// ---------------------------------------------------------------------------
// API：POST /passages/sync 与响应解析
// ---------------------------------------------------------------------------

describe('syncPassages', () => {
  it('POSTs items to /api/v1/passages/sync and parses the analysis', async () => {
    const item = makeItem('c1');
    const calls: { url: string; init?: RequestInit }[] = [];
    const fetchImpl: FetchLike = async (url, init) => {
      calls.push({ url, init });
      return jsonResponse({
        accepted: 1,
        duplicates: 0,
        items: [makeResponseItem({ clientId: 'c1' })],
      });
    };

    const response = await syncPassages('https://api.example.com/', 'token-1', [item], {
      fetchImpl,
    });

    expect(calls).toHaveLength(1);
    expect(calls[0].url).toBe('https://api.example.com/api/v1/passages/sync');
    expect(calls[0].init?.method).toBe('POST');
    const headers = calls[0].init?.headers as Record<string, string>;
    expect(headers.Authorization).toBe('Bearer token-1');
    expect(headers['Content-Type']).toBe('application/json');
    expect(JSON.parse(String(calls[0].init?.body))).toEqual({ items: [item] });

    expect(response).toEqual({
      accepted: 1,
      duplicates: 0,
      items: [makeResponseItem({ clientId: 'c1' })],
    });
  });

  it('returns an empty result without a network call for an empty queue', async () => {
    let called = false;
    const fetchImpl: FetchLike = async () => {
      called = true;
      return jsonResponse({});
    };
    const response = await syncPassages('https://api.example.com', 'token-1', [], { fetchImpl });
    expect(called).toBe(false);
    expect(response).toEqual({ accepted: 0, duplicates: 0, items: [] });
  });

  it('rejects more than 20 items without sending a request', async () => {
    let called = false;
    const fetchImpl: FetchLike = async () => {
      called = true;
      return jsonResponse({});
    };
    const items = Array.from({ length: PASSAGE_SYNC_BATCH_SIZE + 1 }, (_, index) =>
      makeItem(`c${index}`, { segments: [{ text: `Sentence ${index}.`, translation: '' }] }),
    );
    const error = await syncPassages('https://api.example.com', 'token-1', items, {
      fetchImpl,
    }).catch((reason: unknown) => reason);
    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).code).toBe('BAD_REQUEST');
    expect(called).toBe(false);
  });

  it('maps a 401 response to UNAUTHORIZED', async () => {
    const fetchImpl: FetchLike = async () =>
      jsonResponse({ error: { code: 'UNAUTHORIZED', message: '缺少或无效 token' } }, 401);
    const error = await syncPassages('https://api.example.com', 'expired', [makeItem('c1')], {
      fetchImpl,
    }).catch((reason: unknown) => reason);
    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).code).toBe('UNAUTHORIZED');
    expect((error as ApiError).status).toBe(401);
  });

  it('rejects malformed sync responses', async () => {
    const fetchImpl: FetchLike = async () => jsonResponse({ accepted: 1 });
    await expect(
      syncPassages('https://api.example.com', 'token-1', [makeItem('c1')], { fetchImpl }),
    ).rejects.toMatchObject({ code: 'BAD_RESPONSE' });
  });
});

describe('parsePassageSyncResponse', () => {
  it('parses items, counts and sentences', () => {
    const parsed = parsePassageSyncResponse({
      accepted: 1,
      duplicates: 0,
      items: [makeResponseItem()],
    });
    expect(parsed.items[0].sentences[0]).toEqual({
      id: 31,
      text: 'They abandoned the plan yesterday.',
      translation: '他们昨天放弃了这个计划。',
      grammar: [
        {
          code: 'past_simple',
          label: '一般过去时',
          explanation: '表示过去发生的动作或状态。',
          evidence: 'abandoned',
        },
      ],
      words: ['abandon', 'plan', 'yesterday'],
      matchedWordIds: [101],
    });
  });

  it('uses defaults for missing optional fields and skips invalid items', () => {
    const parsed = parsePassageSyncResponse({
      items: [
        { clientId: 'c1' },
        null,
        {},
        { clientId: 'c2', sentences: 'bad', kind: 'weird' },
      ],
    });
    expect(parsed.items).toHaveLength(2);
    expect(parsed.items[0]).toEqual({
      clientId: 'c1',
      id: 0,
      status: '',
      sentenceCount: 0,
      wordCount: 0,
      grammarCount: 0,
      collectedWords: 0,
      sentences: [],
    });
    expect(parsed.items[1]).toEqual({
      clientId: 'c2',
      id: 0,
      status: '',
      sentenceCount: 0,
      wordCount: 0,
      grammarCount: 0,
      collectedWords: 0,
      sentences: [],
    });
    expect(parsed.accepted).toBe(0);
    expect(parsed.duplicates).toBe(0);
  });

  it('rejects malformed top-level responses', () => {
    expect(() => parsePassageSyncResponse(null)).toThrow(ApiError);
    expect(() => parsePassageSyncResponse('nope')).toThrow(ApiError);
    expect(() => parsePassageSyncResponse({ items: 'nope' })).toThrow(ApiError);
  });
});
