import { describe, expect, it } from 'vitest';
import {
  AUTO_SAVE_STATUS_TEXT,
  autoSaveStatusFromResult,
  autoSaveStatusText,
  buildAutoArticlePassage,
  buildAutoQuickPassage,
  buildAutoSentencePassage,
  shouldAutoSavePage,
  shouldSyncAutoSave,
} from '../src/shared/autoSave';
import { DEFAULT_SERVER_URL, isServerConfigured } from '../src/shared/constants';
import {
  autoPassageClientId,
  autoPassageClientIdInput,
  createAutoPassageQueueItem,
  enqueuePassage,
  normalizeAutoPassageText,
  normalizeAutoSourceUrl,
  normalizeAutoText,
  normalizePassageInput,
} from '../src/shared/passages';
import type { PagePassagePayload } from '../src/shared/types';

describe('auto-save triggers', () => {
  it('auto-saves after page translation completes or stops with translated blocks', () => {
    expect(shouldAutoSavePage('translated', 4)).toBe(true);
    expect(shouldAutoSavePage('stopped', 2)).toBe(true);
    expect(shouldAutoSavePage('stopped', 0)).toBe(false);
    expect(shouldAutoSavePage('translating', 3)).toBe(false);
    expect(shouldAutoSavePage('idle', 0)).toBe(false);
    expect(shouldAutoSavePage('idle', 3)).toBe(false);
  });

  it('builds sentence auto-save payloads for words, phrases and sentences', () => {
    for (const text of ['abandon', 'give up', 'They abandoned the plan yesterday.']) {
      expect(buildAutoSentencePassage(text, `译:${text}`, 'https://example.com/a')).toEqual({
        kind: 'sentence',
        title: '',
        sourceUrl: 'https://example.com/a',
        segments: [{ text, translation: `译:${text}` }],
        collectWords: true,
        auto: true,
      });
    }
  });

  it('builds quick translation auto-save payloads with an empty sourceUrl', () => {
    expect(buildAutoQuickPassage('hello world', '你好世界')).toEqual({
      kind: 'sentence',
      title: '',
      sourceUrl: '',
      segments: [{ text: 'hello world', translation: '你好世界' }],
      collectWords: true,
      auto: true,
    });
  });

  it('builds article auto-save payloads and skips empty pages', () => {
    const payload: PagePassagePayload = {
      title: 'Article',
      sourceUrl: 'https://example.com/a',
      segments: [
        { text: 'One.', translation: '一。' },
        { text: 'Two.', translation: '二。' },
      ],
    };
    const input = buildAutoArticlePassage(payload);
    expect(input).toEqual({
      kind: 'article',
      title: 'Article',
      sourceUrl: 'https://example.com/a',
      segments: payload.segments,
      collectWords: true,
      auto: true,
    });
    expect(buildAutoArticlePassage({ title: '', sourceUrl: '', segments: [] })).toBeNull();
  });

  it('only syncs auto-saves when a real server is configured and logged in', () => {
    expect(isServerConfigured('')).toBe(false);
    expect(isServerConfigured('   ')).toBe(false);
    expect(isServerConfigured(DEFAULT_SERVER_URL)).toBe(false);
    expect(isServerConfigured(`${DEFAULT_SERVER_URL}/`)).toBe(false);
    expect(isServerConfigured('https://api.example.com')).toBe(true);
    expect(isServerConfigured('http://localhost:8080')).toBe(true);

    expect(shouldSyncAutoSave(DEFAULT_SERVER_URL, true)).toBe(false);
    expect(shouldSyncAutoSave('', true)).toBe(false);
    expect(shouldSyncAutoSave('https://api.example.com', false)).toBe(false);
    expect(shouldSyncAutoSave('https://api.example.com', true)).toBe(true);
  });

  it('maps save results to auto-save status text', () => {
    expect(autoSaveStatusFromResult({ synced: true })).toBe('saved');
    expect(autoSaveStatusFromResult({ synced: false })).toBe('queued');
    expect(autoSaveStatusText('saved')).toBe('已自动保存');
    expect(autoSaveStatusText('queued')).toBe('已暂存，稍后同步');
    expect(autoSaveStatusText('saving')).toBe('正在自动保存…');
    expect(autoSaveStatusText('error')).toBe('自动保存失败');
    expect(AUTO_SAVE_STATUS_TEXT.none).toBe('未自动保存');
  });
});

describe('deterministic auto clientId', () => {
  it('normalizes source URLs (drops hash and trailing slash)', () => {
    expect(normalizeAutoSourceUrl(' https://example.com/a/#frag ')).toBe('https://example.com/a');
    expect(normalizeAutoSourceUrl('https://example.com/')).toBe('https://example.com');
    expect(normalizeAutoSourceUrl('https://example.com/a?x=1#y')).toBe('https://example.com/a?x=1');
    expect(normalizeAutoSourceUrl('')).toBe('');
  });

  it('normalizes text and joins article segments with a newline', () => {
    expect(normalizeAutoText('  a\t b\n c  ')).toBe('a b c');
    expect(
      normalizeAutoPassageText([
        { text: '  First   sentence. ', translation: 'x' },
        { text: 'Second\nsentence.', translation: 'y' },
        { text: '   ', translation: 'z' },
      ]),
    ).toBe('First sentence.\nSecond sentence.');
    expect(
      autoPassageClientIdInput('article', 'https://example.com/a#x', [
        { text: 'First sentence.', translation: '' },
        { text: 'Second sentence.', translation: '' },
      ]),
    ).toBe('article|https://example.com/a|First sentence.\nSecond sentence.');
  });

  it('matches the documented formula for a sentence', async () => {
    const id = await autoPassageClientId('sentence', 'https://example.com/article#section', [
      { text: '  They   abandoned the plan yesterday.  ', translation: '他们昨天放弃了这个计划。' },
    ]);
    expect(id).toBe('auto-3ec2a89af476563b43cfe537325fa14f651e2c83');
  });

  it('matches the documented formula for an article', async () => {
    const id = await autoPassageClientId('article', 'https://example.com/article', [
      { text: 'First sentence.', translation: '一。' },
      { text: 'Second sentence.', translation: '二。' },
    ]);
    expect(id).toBe('auto-a44b67102ceda2667102033abf59c08b3d2ce5ef');
  });

  it('matches the documented formula for a popup quick translation (empty sourceUrl)', async () => {
    const id = await autoPassageClientId('sentence', '', [
      { text: '  hello   world ', translation: '你好世界' },
    ]);
    expect(id).toBe('auto-6aeffc88f7ea7b4b0e85bffeeec252937ce7f0a1');

    const repeated = await autoPassageClientId('sentence', '', [
      { text: 'hello world', translation: '不同译文' },
    ]);
    expect(repeated).toBe(id);
  });

  it('is stable across whitespace/hash/trailing-slash differences and ignores translation', async () => {
    const first = await autoPassageClientId('sentence', 'https://example.com/a#x', [
      { text: 'They  abandoned\tthe plan. ', translation: '译1' },
    ]);
    const second = await autoPassageClientId('sentence', 'https://example.com/a/', [
      { text: 'They abandoned the plan.', translation: '译2' },
    ]);
    expect(first).toBe(second);
    expect(first).toMatch(/^auto-[0-9a-f]{40}$/);
    expect(first).toHaveLength(45);
  });

  it('changes when kind, sourceUrl or text changes', async () => {
    const base = await autoPassageClientId('sentence', 'https://example.com/a', [
      { text: 'Hello world.', translation: '' },
    ]);
    const otherKind = await autoPassageClientId('article', 'https://example.com/a', [
      { text: 'Hello world.', translation: '' },
    ]);
    const otherUrl = await autoPassageClientId('sentence', 'https://example.com/b', [
      { text: 'Hello world.', translation: '' },
    ]);
    const otherText = await autoPassageClientId('sentence', 'https://example.com/a', [
      { text: 'Hello world!', translation: '' },
    ]);
    expect(new Set([base, otherKind, otherUrl, otherText]).size).toBe(4);
  });

  it('enqueues auto items and dedupes repeated translations by deterministic clientId', async () => {
    const first = normalizePassageInput(
      buildAutoSentencePassage(
        'They abandoned the plan.',
        '他们放弃了这个计划。',
        'https://example.com/a',
      ),
    );
    const second = normalizePassageInput(
      buildAutoSentencePassage(
        '  They   abandoned the plan. ',
        '不同的译文',
        'https://example.com/a/#frag',
      ),
    );
    expect(first.ok && second.ok).toBe(true);
    if (!first.ok || !second.ok) return;

    const item1 = await createAutoPassageQueueItem(first.value);
    const item2 = await createAutoPassageQueueItem(second.value);
    expect(item1.clientId).toMatch(/^auto-[0-9a-f]{40}$/);
    expect(item1.clientId).toBe(item2.clientId);
    expect(item1.collectWords).toBe(true);

    const enqueued = enqueuePassage([], item1);
    expect(enqueued.added).toBe(true);
    expect(enqueued.queue).toHaveLength(1);

    const repeated = enqueuePassage(enqueued.queue, item2);
    expect(repeated.added).toBe(false);
    expect(repeated.duplicate).toBe(true);
    expect(repeated.queue).toHaveLength(1);
  });

  it('keeps an auto article item queued when the server is not configured', async () => {
    const input = buildAutoArticlePassage({
      title: 'T',
      sourceUrl: 'https://example.com/a',
      segments: [{ text: 'One.', translation: '一。' }],
    });
    expect(input).not.toBeNull();
    if (!input) return;
    const normalized = normalizePassageInput(input);
    expect(normalized.ok).toBe(true);
    if (!normalized.ok) return;
    const item = await createAutoPassageQueueItem(normalized.value);
    const result = enqueuePassage([], item);
    expect(result.added).toBe(true);
    expect(result.queue).toHaveLength(1);
    expect(item.kind).toBe('article');
    expect(item.clientId).toMatch(/^auto-[0-9a-f]{40}$/);
    // 未配置服务端（默认占位）时不应尝试同步，只保留本地队列。
    expect(shouldSyncAutoSave(DEFAULT_SERVER_URL, true)).toBe(false);
  });
});
