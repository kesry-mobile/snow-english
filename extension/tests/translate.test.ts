import { describe, expect, it, vi } from 'vitest';
import {
  autoProviderOrder,
  createMemoryCache,
  isChineseTarget,
  isEnglishWord,
  splitLongText,
  translateCacheKey,
  translateText,
} from '../src/shared/translate';
import type { ProviderFn } from '../src/shared/translate';
import { ProviderError } from '../src/shared/types';
import type { ProviderId } from '../src/shared/types';

function failingProvider(id: ProviderId, calls: ProviderId[]): ProviderFn {
  return async () => {
    calls.push(id);
    throw new Error(`${id} is down`);
  };
}

describe('translateText', () => {
  it('falls back in auto order bing → youdao → mymemory → chrome', async () => {
    const calls: ProviderId[] = [];
    const chrome = vi.fn<ProviderFn>(async () => 'chrome result');
    const youdaoDict = vi.fn<ProviderFn>(async () => 'should not be used');
    const result = await translateText(
      { text: 'Hello world.', to: 'zh-Hans' },
      {
        providers: {
          bing: failingProvider('bing', calls),
          youdao: failingProvider('youdao', calls),
          youdaoDict,
          mymemory: async () => {
            calls.push('mymemory');
            return '你好';
          },
          chrome,
        },
      },
    );

    expect(result.text).toBe('你好');
    expect(result.provider).toBe('mymemory');
    expect(result.requested).toBe('auto');
    expect(result.cached).toBe(false);
    expect(calls).toEqual(['bing', 'youdao', 'mymemory']);
    expect(chrome).not.toHaveBeenCalled();
    expect(youdaoDict).not.toHaveBeenCalled();
  });

  it('skips providers that are not available in the environment', async () => {
    const result = await translateText(
      { text: 'Hello world.', to: 'zh-Hans' },
      {
        providers: {
          mymemory: async () => '你好',
        },
      },
    );
    expect(result.text).toBe('你好');
    expect(result.provider).toBe('mymemory');
  });

  it('uses only the requested provider and reports ALL_PROVIDERS_FAILED when it fails', async () => {
    const calls: ProviderId[] = [];
    const bing = vi.fn<ProviderFn>(async () => 'should not be used');

    const error = await translateText(
      { text: 'hello', to: 'zh-Hans', provider: 'youdao' },
      {
        providers: {
          bing,
          youdao: failingProvider('youdao', calls),
        },
      },
    ).catch((reason: unknown) => reason);

    expect(error).toBeInstanceOf(ProviderError);
    expect((error as ProviderError).code).toBe('ALL_PROVIDERS_FAILED');
    expect(calls).toEqual(['youdao']);
    expect(bing).not.toHaveBeenCalled();
  });

  it('preserves the provider error code when an explicit provider fails with a ProviderError', async () => {
    const error = await translateText(
      { text: 'hello', to: 'zh-Hans', provider: 'chrome' },
      {
        providers: {
          chrome: async () => {
            throw new ProviderError('PROVIDER_UNAVAILABLE', 'Chrome 内置翻译不可用', {
              provider: 'chrome',
            });
          },
        },
      },
    ).catch((reason: unknown) => reason);

    expect(error).toBeInstanceOf(ProviderError);
    expect((error as ProviderError).code).toBe('PROVIDER_UNAVAILABLE');
    expect((error as ProviderError).message).toContain('Chrome 内置翻译不可用');
  });

  it('throws ALL_PROVIDERS_FAILED with attempt details when every provider fails', async () => {
    const calls: ProviderId[] = [];
    const error = await translateText(
      { text: 'Hello world.', to: 'zh-Hans' },
      {
        providers: {
          bing: failingProvider('bing', calls),
          youdao: failingProvider('youdao', calls),
          mymemory: failingProvider('mymemory', calls),
          chrome: failingProvider('chrome', calls),
        },
      },
    ).catch((reason: unknown) => reason);

    expect(error).toBeInstanceOf(ProviderError);
    const providerError = error as ProviderError;
    expect(providerError.code).toBe('ALL_PROVIDERS_FAILED');
    expect(providerError.attempts).toHaveLength(4);
    expect(providerError.message).toContain('bing is down');
    expect(providerError.message).toContain('chrome is down');
    expect(calls).toEqual(['bing', 'youdao', 'mymemory', 'chrome']);
  });

  it('rejects empty text', async () => {
    await expect(translateText({ text: '   ' }, { providers: {} })).rejects.toMatchObject({
      code: 'EMPTY_TEXT',
    });
  });

  it('does not fall back once aborted', async () => {
    const controller = new AbortController();
    const calls: ProviderId[] = [];
    const youdao = vi.fn<ProviderFn>(async () => 'should not be used');

    const error = await translateText(
      { text: 'Hello world.', to: 'zh-Hans', signal: controller.signal },
      {
        providers: {
          bing: async () => {
            calls.push('bing');
            controller.abort();
            throw new Error('aborted request');
          },
          youdao,
        },
      },
    ).catch((reason: unknown) => reason);

    expect(error).toBeInstanceOf(ProviderError);
    expect((error as ProviderError).code).toBe('ABORTED');
    expect(calls).toEqual(['bing']);
    expect(youdao).not.toHaveBeenCalled();
  });
});

describe('word translation provider order', () => {
  it('detects single English words and Chinese targets', () => {
    expect(isEnglishWord('configuration')).toBe(true);
    expect(isEnglishWord("don't")).toBe(true);
    expect(isEnglishWord('well-known')).toBe(true);
    expect(isEnglishWord('Hello world')).toBe(false);
    expect(isEnglishWord('configuration.')).toBe(false);
    expect(isEnglishWord('配置')).toBe(false);

    expect(isChineseTarget('zh-Hans')).toBe(true);
    expect(isChineseTarget('zh-Hant')).toBe(true);
    expect(isChineseTarget('zh-CN')).toBe(true);
    expect(isChineseTarget('ja')).toBe(false);
    expect(isChineseTarget('en')).toBe(false);

    expect(autoProviderOrder('configuration', 'zh-Hans')).toEqual([
      'youdaoDict',
      'bing',
      'chrome',
    ]);
    expect(autoProviderOrder('configuration', 'ja')).toEqual([
      'bing',
      'youdao',
      'mymemory',
      'chrome',
    ]);
    expect(autoProviderOrder('Hello world.', 'zh-Hans')).toEqual([
      'bing',
      'youdao',
      'mymemory',
      'chrome',
    ]);
  });

  it('uses youdaoDict first for a single English word → Chinese and never calls MyMemory', async () => {
    const calls: ProviderId[] = [];
    const result = await translateText(
      { text: 'configuration', to: 'zh-Hans' },
      {
        providers: {
          youdaoDict: async () => {
            calls.push('youdaoDict');
            return 'n. 布局，构造；配置';
          },
          bing: async () => {
            calls.push('bing');
            return '必应';
          },
          youdao: async () => {
            calls.push('youdao');
            return '有道';
          },
          mymemory: async () => {
            calls.push('mymemory');
            return '和';
          },
          chrome: async () => {
            calls.push('chrome');
            return 'Chrome';
          },
        },
      },
    );

    expect(result.text).toBe('n. 布局，构造；配置');
    expect(result.provider).toBe('youdaoDict');
    expect(result.requested).toBe('auto');
    expect(calls).toEqual(['youdaoDict']);
  });

  it('falls back from youdaoDict to bing then chrome for words, skipping youdao and MyMemory', async () => {
    const calls: ProviderId[] = [];
    const result = await translateText(
      { text: 'configuration', to: 'zh-Hans' },
      {
        providers: {
          youdaoDict: failingProvider('youdaoDict', calls),
          bing: failingProvider('bing', calls),
          youdao: async () => {
            calls.push('youdao');
            return '有道';
          },
          mymemory: async () => {
            calls.push('mymemory');
            return '和';
          },
          chrome: async () => {
            calls.push('chrome');
            return 'Chrome 配置';
          },
        },
      },
    );

    expect(result.text).toBe('Chrome 配置');
    expect(result.provider).toBe('chrome');
    expect(calls).toEqual(['youdaoDict', 'bing', 'chrome']);
  });
});

describe('translate cache', () => {
  it('returns cached results without calling the provider again', async () => {
    let now = 1_000_000;
    const cache = createMemoryCache({}, () => now);
    const provider = vi.fn<ProviderFn>(async () => '你好');

    const first = await translateText(
      { text: 'hello', to: 'zh-Hans' },
      { providers: { bing: provider }, cache },
    );
    const second = await translateText(
      { text: '  hello  ', to: 'zh-Hans' },
      { providers: { bing: provider }, cache },
    );

    expect(first.cached).toBe(false);
    expect(first.provider).toBe('bing');
    expect(second.cached).toBe(true);
    expect(second.provider).toBeNull();
    expect(second.text).toBe('你好');
    expect(provider).toHaveBeenCalledTimes(1);
    expect(cache.size()).toBe(1);

    now += 1000;
    const third = await translateText(
      { text: 'hello', to: 'zh-Hans' },
      { providers: { bing: provider }, cache },
    );
    expect(third.cached).toBe(true);
    expect(provider).toHaveBeenCalledTimes(1);
  });

  it('expires cache entries after the 7-day TTL', async () => {
    let now = 1_000_000;
    const cache = createMemoryCache({}, () => now);
    const provider = vi.fn<ProviderFn>(async () => '你好');

    await translateText({ text: 'hello', to: 'zh-Hans' }, { providers: { bing: provider }, cache });
    now += 7 * 24 * 60 * 60 * 1000 + 1;
    const second = await translateText(
      { text: 'hello', to: 'zh-Hans' },
      { providers: { bing: provider }, cache },
    );

    expect(second.cached).toBe(false);
    expect(provider).toHaveBeenCalledTimes(2);
  });

  it('uses different cache keys for different providers and target languages', () => {
    expect(translateCacheKey('hello', 'zh-Hans', 'auto')).not.toBe(
      translateCacheKey('hello', 'zh-Hans', 'bing'),
    );
    expect(translateCacheKey('hello', 'zh-Hans', 'bing')).not.toBe(
      translateCacheKey('hello', 'ja', 'bing'),
    );
    expect(translateCacheKey('hello  world', 'zh-Hans', 'bing')).toBe(
      translateCacheKey(' hello world ', 'zh-Hans', 'bing'),
    );
  });

  it('versions cache keys and ignores legacy v1 entries', async () => {
    const key = translateCacheKey('configuration', 'zh-Hans', 'auto');
    expect(key.startsWith('v2\u0000')).toBe(true);
    expect(key).not.toBe('auto\u0000zh-Hans\u0000configuration');

    const now = 1_000_000;
    const legacyKey = 'auto\u0000zh-Hans\u0000configuration';
    const cache = createMemoryCache(
      { [legacyKey]: { t: '和', ts: now } },
      () => now,
    );
    const dict = vi.fn<ProviderFn>(async () => 'n. 布局，构造；配置');
    const result = await translateText(
      { text: 'configuration', to: 'zh-Hans' },
      { providers: { youdaoDict: dict }, cache },
    );

    expect(result.cached).toBe(false);
    expect(result.provider).toBe('youdaoDict');
    expect(result.text).toBe('n. 布局，构造；配置');
    expect(dict).toHaveBeenCalledTimes(1);
    expect(cache.get(key)).toBe('n. 布局，构造；配置');
  });

  it('keeps at most 500 cache entries, dropping the oldest', () => {
    let now = 1_000_000;
    const cache = createMemoryCache({}, () => now);
    for (let i = 0; i < 505; i += 1) {
      now += 1;
      cache.set(`key-${i}`, `value-${i}`);
    }
    expect(cache.size()).toBe(500);
    expect(cache.get('key-0')).toBeNull();
    expect(cache.get('key-4')).toBeNull();
    expect(cache.get('key-5')).toBe('value-5');
    expect(cache.get('key-504')).toBe('value-504');
  });
});

describe('splitLongText', () => {
  it('returns a single chunk for short text', () => {
    expect(splitLongText('  hello world  ', 2000)).toEqual(['hello world']);
    expect(splitLongText('   ', 2000)).toEqual([]);
  });

  it('splits long text into chunks no longer than the limit', () => {
    const sentence = 'This is a fairly long English sentence used for testing. ';
    const text = sentence.repeat(120); // 7140 chars
    const chunks = splitLongText(text, 2000);
    expect(chunks.length).toBeGreaterThan(1);
    for (const chunk of chunks) {
      expect(chunk.length).toBeLessThanOrEqual(2000);
      expect(chunk.length).toBeGreaterThan(0);
    }
    // 所有内容都应保留（忽略空白归一化差异）
    const joined = chunks.join(' ').replace(/\s+/g, '');
    expect(joined).toBe(text.replace(/\s+/g, ''));
  });

  it('hard-cuts text without punctuation', () => {
    const text = 'a'.repeat(2500);
    const chunks = splitLongText(text, 1000);
    expect(chunks.map((chunk) => chunk.length)).toEqual([1000, 1000, 500]);
  });

  it('translates long text chunk by chunk and joins the results', async () => {
    const seen: string[] = [];
    const provider: ProviderFn = async ({ text }) => {
      seen.push(text);
      return `[${text.length}]`;
    };
    const text = `${'Hello world. '.repeat(150)}`; // 1950 chars
    const longText = `${text}\n\n${text}`; // 3902 chars
    const result = await translateText(
      { text: longText, to: 'zh-Hans', provider: 'bing' },
      { providers: { bing: provider } },
    );
    expect(seen.length).toBeGreaterThan(1);
    for (const chunk of seen) expect(chunk.length).toBeLessThanOrEqual(2000);
    expect(result.text.split('\n')).toHaveLength(seen.length);
  });
});
