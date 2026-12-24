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
  it('falls back in auto order bing → chrome → mymemory for sentences', async () => {
    const calls: ProviderId[] = [];
    const baiduDict = vi.fn<ProviderFn>(async () => 'should not be used');
    const result = await translateText(
      { text: 'Hello world.', to: 'zh-Hans' },
      {
        providers: {
          bing: failingProvider('bing', calls),
          chrome: failingProvider('chrome', calls),
          baiduDict,
          mymemory: async () => {
            calls.push('mymemory');
            return '你好';
          },
        },
      },
    );

    expect(result.text).toBe('你好');
    expect(result.provider).toBe('mymemory');
    expect(result.requested).toBe('auto');
    expect(result.cached).toBe(false);
    expect(calls).toEqual(['bing', 'chrome', 'mymemory']);
    expect(baiduDict).not.toHaveBeenCalled();
  });

  it('uses bing first for a sentence and does not call chrome or MyMemory', async () => {
    const calls: ProviderId[] = [];
    const result = await translateText(
      { text: 'Hello world.', to: 'zh-Hans' },
      {
        providers: {
          bing: async () => {
            calls.push('bing');
            return '你好世界';
          },
          chrome: async () => {
            calls.push('chrome');
            return 'Chrome';
          },
          mymemory: async () => {
            calls.push('mymemory');
            return '和';
          },
        },
      },
    );

    expect(result.text).toBe('你好世界');
    expect(result.provider).toBe('bing');
    expect(calls).toEqual(['bing']);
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
      { text: 'configuration', to: 'zh-Hans', provider: 'baiduDict' },
      {
        providers: {
          bing,
          baiduDict: failingProvider('baiduDict', calls),
        },
      },
    ).catch((reason: unknown) => reason);

    expect(error).toBeInstanceOf(ProviderError);
    expect((error as ProviderError).code).toBe('ALL_PROVIDERS_FAILED');
    expect(calls).toEqual(['baiduDict']);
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
          chrome: failingProvider('chrome', calls),
          mymemory: failingProvider('mymemory', calls),
        },
      },
    ).catch((reason: unknown) => reason);

    expect(error).toBeInstanceOf(ProviderError);
    const providerError = error as ProviderError;
    expect(providerError.code).toBe('ALL_PROVIDERS_FAILED');
    expect(providerError.attempts).toHaveLength(3);
    expect(providerError.message).toContain('bing is down');
    expect(providerError.message).toContain('chrome is down');
    expect(calls).toEqual(['bing', 'chrome', 'mymemory']);
  });

  it('rejects empty text', async () => {
    await expect(translateText({ text: '   ' }, { providers: {} })).rejects.toMatchObject({
      code: 'EMPTY_TEXT',
    });
  });

  it('does not fall back once aborted', async () => {
    const controller = new AbortController();
    const calls: ProviderId[] = [];
    const chrome = vi.fn<ProviderFn>(async () => 'should not be used');

    const error = await translateText(
      { text: 'Hello world.', to: 'zh-Hans', signal: controller.signal },
      {
        providers: {
          bing: async () => {
            calls.push('bing');
            controller.abort();
            throw new Error('aborted request');
          },
          chrome,
        },
      },
    ).catch((reason: unknown) => reason);

    expect(error).toBeInstanceOf(ProviderError);
    expect((error as ProviderError).code).toBe('ABORTED');
    expect(calls).toEqual(['bing']);
    expect(chrome).not.toHaveBeenCalled();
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
      'baiduDict',
      'bing',
      'chrome',
    ]);
    expect(autoProviderOrder('configuration', 'ja')).toEqual([
      'bing',
      'chrome',
      'mymemory',
    ]);
    expect(autoProviderOrder('Hello world.', 'zh-Hans')).toEqual([
      'bing',
      'chrome',
      'mymemory',
    ]);
    // 整页/段落文本模式：即使是单个英文单词也不走词典链。
    expect(autoProviderOrder('Overview', 'zh-Hans', 'text')).toEqual([
      'bing',
      'chrome',
      'mymemory',
    ]);
  });

  it('page text mode never uses the dictionary provider for a single word', async () => {
    const calls: ProviderId[] = [];
    const baiduDict = vi.fn<ProviderFn>(async () => 'n. 概观；总的看法');
    const result = await translateText(
      { text: 'Overview', to: 'zh-Hans', mode: 'text' },
      {
        providers: {
          baiduDict,
          bing: async () => {
            calls.push('bing');
            return '概述';
          },
          chrome: async () => {
            calls.push('chrome');
            return 'Chrome 概述';
          },
          mymemory: async () => {
            calls.push('mymemory');
            return '和概述';
          },
        },
      },
    );

    expect(result.text).toBe('概述');
    expect(result.provider).toBe('bing');
    expect(calls).toEqual(['bing']);
    expect(baiduDict).not.toHaveBeenCalled();
  });

  it('page text mode overrides an explicitly selected dictionary provider', async () => {
    const calls: ProviderId[] = [];
    const baiduDict = vi.fn<ProviderFn>(async () => 'n. 概观；总的看法');
    const result = await translateText(
      { text: 'Overview', to: 'zh-Hans', mode: 'text', provider: 'baiduDict' },
      {
        providers: {
          baiduDict,
          bing: async () => {
            calls.push('bing');
            return '概述';
          },
        },
      },
    );

    expect(result.text).toBe('概述');
    expect(result.provider).toBe('bing');
    expect(calls).toEqual(['bing']);
    expect(baiduDict).not.toHaveBeenCalled();
  });

  it('uses baiduDict first for a single English word → Chinese and never calls MyMemory', async () => {
    const calls: ProviderId[] = [];
    const result = await translateText(
      { text: 'configuration', to: 'zh-Hans' },
      {
        providers: {
          baiduDict: async () => {
            calls.push('baiduDict');
            return 'n. 配置; 布局，构造; [化]（分子中原子的）组态，排列; [物]位形，组态';
          },
          bing: async () => {
            calls.push('bing');
            return '必应配置';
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

    expect(result.text).toBe('n. 配置; 布局，构造; [化]（分子中原子的）组态，排列; [物]位形，组态');
    expect(result.provider).toBe('baiduDict');
    expect(result.requested).toBe('auto');
    expect(calls).toEqual(['baiduDict']);
  });

  it('falls back from baiduDict to bing then chrome for words, skipping MyMemory', async () => {
    const calls: ProviderId[] = [];
    const result = await translateText(
      { text: 'configuration', to: 'zh-Hans' },
      {
        providers: {
          baiduDict: failingProvider('baiduDict', calls),
          bing: failingProvider('bing', calls),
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
    expect(calls).toEqual(['baiduDict', 'bing', 'chrome']);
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
    expect(second.provider).toBe('bing');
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
    expect(translateCacheKey('hello', 'zh-Hans', 'bing')).not.toBe(
      translateCacheKey('hello', 'zh-Hans', 'baiduDict'),
    );
    expect(translateCacheKey('hello', 'zh-Hans', 'bing')).not.toBe(
      translateCacheKey('hello', 'ja', 'bing'),
    );
    expect(translateCacheKey('hello  world', 'zh-Hans', 'bing')).toBe(
      translateCacheKey(' hello world ', 'zh-Hans', 'bing'),
    );
  });

  it('requests the preferred word provider even when only a fallback cache exists', async () => {
    const now = 1_000_000;
    const chromeKey = translateCacheKey('configuration', 'zh-Hans', 'chrome');
    const baiduKey = translateCacheKey('configuration', 'zh-Hans', 'baiduDict');
    const cache = createMemoryCache({ [chromeKey]: { t: 'Chrome 组态', ts: now } }, () => now);
    const calls: ProviderId[] = [];
    const baiduDict = vi.fn<ProviderFn>(async () => {
      calls.push('baiduDict');
      return 'n. 配置; 布局，构造';
    });
    const chrome = vi.fn<ProviderFn>(async () => {
      calls.push('chrome');
      return 'Chrome 组态';
    });

    const result = await translateText(
      { text: 'configuration', to: 'zh-Hans' },
      { providers: { baiduDict, chrome }, cache },
    );

    expect(result.text).toBe('n. 配置; 布局，构造');
    expect(result.provider).toBe('baiduDict');
    expect(result.cached).toBe(false);
    expect(calls).toEqual(['baiduDict']);
    expect(chrome).not.toHaveBeenCalled();
    expect(cache.get(baiduKey)).toBe('n. 配置; 布局，构造');
    expect(cache.get(chromeKey)).toBe('Chrome 组态');
  });

  it('returns the preferred provider cache hit without requesting any provider', async () => {
    const now = 1_000_000;
    const baiduKey = translateCacheKey('configuration', 'zh-Hans', 'baiduDict');
    const cache = createMemoryCache(
      { [baiduKey]: { t: 'n. 配置; 布局，构造', ts: now } },
      () => now,
    );
    const baiduDict = vi.fn<ProviderFn>(async () => 'should not be used');
    const bing = vi.fn<ProviderFn>(async () => 'should not be used');
    const chrome = vi.fn<ProviderFn>(async () => 'should not be used');

    const result = await translateText(
      { text: 'configuration', to: 'zh-Hans' },
      { providers: { baiduDict, bing, chrome }, cache },
    );

    expect(result.text).toBe('n. 配置; 布局，构造');
    expect(result.provider).toBe('baiduDict');
    expect(result.cached).toBe(true);
    expect(result.key).toBe(baiduKey);
    expect(baiduDict).not.toHaveBeenCalled();
    expect(bing).not.toHaveBeenCalled();
    expect(chrome).not.toHaveBeenCalled();
  });

  it('uses a fallback provider cache only after the preferred provider fails', async () => {
    const now = 1_000_000;
    const chromeKey = translateCacheKey('configuration', 'zh-Hans', 'chrome');
    const cache = createMemoryCache({ [chromeKey]: { t: 'Chrome 配置', ts: now } }, () => now);
    const baiduDict = vi.fn<ProviderFn>(async () => {
      throw new ProviderError('NETWORK_ERROR', 'baidu down', { provider: 'baiduDict' });
    });
    const chrome = vi.fn<ProviderFn>(async () => 'should not be used');

    const result = await translateText(
      { text: 'configuration', to: 'zh-Hans' },
      { providers: { baiduDict, chrome }, cache },
    );

    expect(result.text).toBe('Chrome 配置');
    expect(result.provider).toBe('chrome');
    expect(result.cached).toBe(true);
    expect(result.key).toBe(chromeKey);
    expect(baiduDict).toHaveBeenCalledTimes(1);
    expect(chrome).not.toHaveBeenCalled();
  });

  it('uses bing before a cached chrome fallback for sentences', async () => {
    const now = 1_000_000;
    const chromeKey = translateCacheKey('Hello world.', 'zh-Hans', 'chrome');
    const bingKey = translateCacheKey('Hello world.', 'zh-Hans', 'bing');
    const cache = createMemoryCache({ [chromeKey]: { t: 'Chrome 你好世界', ts: now } }, () => now);
    const bing = vi.fn<ProviderFn>(async () => '你好世界');
    const chrome = vi.fn<ProviderFn>(async () => 'should not be used');

    const result = await translateText(
      { text: 'Hello world.', to: 'zh-Hans' },
      { providers: { bing, chrome }, cache },
    );

    expect(result.text).toBe('你好世界');
    expect(result.provider).toBe('bing');
    expect(result.cached).toBe(false);
    expect(bing).toHaveBeenCalledTimes(1);
    expect(chrome).not.toHaveBeenCalled();
    expect(cache.get(bingKey)).toBe('你好世界');
  });

  it('uses only the explicit provider cache', async () => {
    const now = 1_000_000;
    const baiduKey = translateCacheKey('configuration', 'zh-Hans', 'baiduDict');
    const bingKey = translateCacheKey('configuration', 'zh-Hans', 'bing');
    const cache = createMemoryCache(
      {
        [baiduKey]: { t: '百度缓存', ts: now },
        [bingKey]: { t: '必应缓存', ts: now },
      },
      () => now,
    );
    const baiduDict = vi.fn<ProviderFn>(async () => 'should not be used');
    const bing = vi.fn<ProviderFn>(async () => 'should not be used');

    const result = await translateText(
      { text: 'configuration', to: 'zh-Hans', provider: 'bing' },
      { providers: { baiduDict, bing }, cache },
    );

    expect(result.text).toBe('必应缓存');
    expect(result.provider).toBe('bing');
    expect(result.cached).toBe(true);
    expect(result.key).toBe(bingKey);
    expect(baiduDict).not.toHaveBeenCalled();
    expect(bing).not.toHaveBeenCalled();
  });

  it('versions cache keys to v5 and ignores legacy v4 auto entries', async () => {
    const key = translateCacheKey('configuration', 'zh-Hans', 'baiduDict');
    expect(key.startsWith('v5\u0000')).toBe(true);
    expect(key).not.toBe('v4\u0000auto\u0000zh-Hans\u0000configuration');

    const now = 1_000_000;
    const legacyKey = 'v4\u0000auto\u0000zh-Hans\u0000configuration';
    const cache = createMemoryCache(
      { [legacyKey]: { t: '组态', ts: now } },
      () => now,
    );
    const baiduDict = vi.fn<ProviderFn>(async () => 'n. 配置; 布局，构造');
    const result = await translateText(
      { text: 'configuration', to: 'zh-Hans' },
      { providers: { baiduDict }, cache },
    );

    expect(result.cached).toBe(false);
    expect(result.provider).toBe('baiduDict');
    expect(result.text).toBe('n. 配置; 布局，构造');
    expect(baiduDict).toHaveBeenCalledTimes(1);
    expect(cache.get(key)).toBe('n. 配置; 布局，构造');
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

  it('times out a hanging provider and falls back to the next one', async () => {
    const hanging: ProviderFn = (req) =>
      new Promise<string>((_resolve, reject) => {
        req.signal?.addEventListener('abort', () =>
          reject(new ProviderError('ABORTED', '翻译已取消', { provider: 'bing' })),
        );
      });
    const result = await translateText(
      { text: 'Hello world.', to: 'zh-Hans' },
      {
        providers: { bing: hanging, chrome: async () => '你好，世界。' },
        providerTimeoutMs: 20,
      },
    );
    expect(result.text).toBe('你好，世界。');
    expect(result.provider).toBe('chrome');
  });

  it('does not fall back when the caller cancels', async () => {
    const hanging: ProviderFn = () => new Promise<string>(() => undefined);
    const controller = new AbortController();
    const pending = translateText(
      { text: 'Hello world.', to: 'zh-Hans', signal: controller.signal },
      {
        providers: { bing: hanging, chrome: async () => '不应被调用' },
        providerTimeoutMs: 20,
      },
    );
    controller.abort();
    await expect(pending).rejects.toMatchObject({ code: 'ABORTED' });
  });
});
