import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  BING_SESSION_TTL_MS,
  BING_TRANSLATOR_URL,
  isBingSessionFresh,
  parseBingResponse,
  parseBingTranslatorPage,
  resetBingSessionCache,
  translateBing,
} from '../src/shared/providers/bing';
import { translateChromeBuiltin, isChromeTranslatorAvailable } from '../src/shared/providers/chromeBuiltin';
import {
  isInvalidMyMemoryTranslation,
  parseMyMemoryResponse,
  translateMyMemory,
} from '../src/shared/providers/mymemory';
import { parseYoudaoResponse, translateYoudao } from '../src/shared/providers/youdao';
import type { FetchLike } from '../src/shared/types';
import { ProviderError } from '../src/shared/types';

interface CapturedCall {
  url: string;
  init?: RequestInit;
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function textResponse(text: string, status = 200): Response {
  return new Response(text, { status, headers: { 'Content-Type': 'text/plain' } });
}

function bingPageHtml(token = 'token-abc'): string {
  return `
    <html>
      <head><script>var cfg = { IG:"ABCDEF1234" };</script></head>
      <body>
        <div id="rich_web" data-iid="translator.5023"></div>
        <script>params_AbusePreventionHelper = [1234567890,"${token}",3600000];</script>
      </body>
    </html>`;
}

function htmlResponse(html: string, url: string, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    url,
    text: async () => html,
  } as unknown as Response;
}

function makeFetch(
  handler: (url: string, init?: RequestInit) => Response,
): { fetchImpl: FetchLike; calls: CapturedCall[] } {
  const calls: CapturedCall[] = [];
  const fetchImpl: FetchLike = async (url, init) => {
    calls.push({ url, init });
    return handler(url, init);
  };
  return { fetchImpl, calls };
}

// ---------------------------------------------------------------------------
// 必应
// ---------------------------------------------------------------------------

describe('bing provider', () => {
  beforeEach(() => {
    resetBingSessionCache();
  });

  it('parses IG, IID, token and key from the translator page', () => {
    expect(parseBingTranslatorPage(bingPageHtml())).toEqual({
      ig: 'ABCDEF1234',
      iid: 'translator.5023',
      token: 'token-abc',
      key: '1234567890',
    });
  });

  it('fetches the page, posts to the final origin ttranslatev3 and parses translations', async () => {
    const { fetchImpl, calls } = makeFetch((url) => {
      if (url === BING_TRANSLATOR_URL) {
        return htmlResponse(bingPageHtml(), 'https://cn.bing.com/translator');
      }
      return jsonResponse([{ translations: [{ text: '配置' }] }]);
    });

    const result = await translateBing(
      { text: 'configuration', from: 'auto', to: 'zh-Hans' },
      { fetchImpl },
    );

    expect(result).toBe('配置');
    expect(calls).toHaveLength(2);
    expect(calls[0].url).toBe(BING_TRANSLATOR_URL);
    expect(calls[0].init?.method).toBe('GET');
    expect(calls[0].init?.redirect).toBe('follow');
    expect(calls[1].url).toBe(
      'https://cn.bing.com/ttranslatev3?isVertical=1&&IG=ABCDEF1234&IID=translator.5023',
    );
    expect(calls[1].init?.method).toBe('POST');
    const headers = calls[1].init?.headers as Record<string, string>;
    expect(headers['Content-Type']).toBe('application/x-www-form-urlencoded');
    const body = new URLSearchParams(String(calls[1].init?.body));
    expect(body.get('fromLang')).toBe('auto-detect');
    expect(body.get('to')).toBe('zh-Hans');
    expect(body.get('text')).toBe('configuration');
    expect(body.get('token')).toBe('token-abc');
    expect(body.get('key')).toBe('1234567890');
  });

  it('passes an explicit source language to bing', async () => {
    const { fetchImpl, calls } = makeFetch((url) => {
      if (url === BING_TRANSLATOR_URL) {
        return htmlResponse(bingPageHtml(), 'https://www.bing.com/translator');
      }
      return jsonResponse([{ translations: [{ text: 'Hello' }] }]);
    });

    const result = await translateBing({ text: '你好', from: 'zh-Hans', to: 'en' }, { fetchImpl });
    expect(result).toBe('Hello');
    const body = new URLSearchParams(String(calls[1].init?.body));
    expect(body.get('fromLang')).toBe('zh-Hans');
    expect(body.get('to')).toBe('en');
  });

  it('caches the page token across calls and expires after ten minutes', async () => {
    const { fetchImpl, calls } = makeFetch((url) => {
      if (url === BING_TRANSLATOR_URL) {
        return htmlResponse(bingPageHtml(), 'https://www.bing.com/translator');
      }
      return jsonResponse([{ translations: [{ text: '译文' }] }]);
    });

    await translateBing({ text: 'one', from: 'auto', to: 'zh-Hans' }, { fetchImpl });
    await translateBing({ text: 'two', from: 'auto', to: 'zh-Hans' }, { fetchImpl });

    expect(calls.filter((call) => call.url === BING_TRANSLATOR_URL)).toHaveLength(1);
    expect(calls.filter((call) => call.url.includes('/ttranslatev3'))).toHaveLength(2);
    expect(isBingSessionFresh(0, BING_SESSION_TTL_MS - 1)).toBe(true);
    expect(isBingSessionFresh(0, BING_SESSION_TTL_MS)).toBe(false);
  });

  it('refreshes the page token and retries once when a translation request fails', async () => {
    let pageCalls = 0;
    let postCalls = 0;
    const calls: CapturedCall[] = [];
    const fetchImpl: FetchLike = async (url, init) => {
      calls.push({ url, init });
      if (url === BING_TRANSLATOR_URL) {
        pageCalls += 1;
        return htmlResponse(
          bingPageHtml(pageCalls === 1 ? 'token-1' : 'token-2'),
          'https://www.bing.com/translator',
        );
      }
      postCalls += 1;
      if (postCalls === 1) return jsonResponse({ error: 'expired' }, 401);
      return jsonResponse([{ translations: [{ text: '配置' }] }]);
    };

    const result = await translateBing(
      { text: 'configuration', from: 'auto', to: 'zh-Hans' },
      { fetchImpl },
    );
    expect(result).toBe('配置');
    expect(pageCalls).toBe(2);
    expect(postCalls).toBe(2);
    const secondPostBody = new URLSearchParams(String(calls[3].init?.body));
    expect(secondPostBody.get('token')).toBe('token-2');
  });

  it('throws after the retry also fails', async () => {
    let pageCalls = 0;
    let postCalls = 0;
    const fetchImpl: FetchLike = async (url) => {
      if (url === BING_TRANSLATOR_URL) {
        pageCalls += 1;
        return htmlResponse(bingPageHtml(), 'https://www.bing.com/translator');
      }
      postCalls += 1;
      return textResponse('bad gateway', 502);
    };
    await expect(
      translateBing({ text: 'configuration', from: 'auto', to: 'zh-Hans' }, { fetchImpl }),
    ).rejects.toMatchObject({ code: 'HTTP_ERROR' });
    expect(pageCalls).toBe(2);
    expect(postCalls).toBe(2);
  });

  it('parses bing responses and rejects malformed ones', () => {
    expect(() => parseBingTranslatorPage('<html>nope</html>')).toThrow(ProviderError);
    expect(parseBingResponse([{ translations: [{ text: '你好' }] }])).toBe('你好');
    expect(parseBingResponse([{ translations: [{ text: 'a' }] }, { translations: [{ text: 'b' }] }])).toBe(
      'a\nb',
    );
    expect(() => parseBingResponse({})).toThrow(ProviderError);
    expect(() => parseBingResponse([{ translations: [] }])).toThrow(ProviderError);
  });
});

// ---------------------------------------------------------------------------
// 有道
// ---------------------------------------------------------------------------

describe('youdao provider', () => {
  it('POSTs to the JSON endpoint and joins tgt segments', async () => {
    const { fetchImpl, calls } = makeFetch(() =>
      jsonResponse({
        errorCode: 0,
        translateResult: [
          [{ src: 'hello', tgt: '你好' }],
          [{ src: 'world', tgt: '世界' }],
        ],
      }),
    );

    const result = await translateYoudao(
      { text: 'hello world', from: 'auto', to: 'zh-Hans' },
      { fetchImpl },
    );

    expect(result).toBe('你好\n世界');
    expect(calls[0].init?.method).toBe('POST');
    expect(calls[0].url.startsWith('https://fanyi.youdao.com/translate?&doctype=json&type=AUTO&i=')).toBe(
      true,
    );
    expect(decodeURIComponent(calls[0].url.split('i=')[1] ?? '')).toBe('hello world');
  });

  it('rejects on non-200 responses', async () => {
    const { fetchImpl } = makeFetch(() => textResponse('bad gateway', 502));
    await expect(
      translateYoudao({ text: 'hello', from: 'auto', to: 'zh-Hans' }, { fetchImpl }),
    ).rejects.toMatchObject({ code: 'HTTP_ERROR' });
  });

  it('does not fall back to a dictionary when the translate endpoint returns an empty result', async () => {
    const { fetchImpl, calls } = makeFetch(() =>
      jsonResponse({ errorCode: 0, translateResult: [] }),
    );
    await expect(
      translateYoudao({ text: 'configuration', from: 'auto', to: 'zh-Hans' }, { fetchImpl }),
    ).rejects.toMatchObject({ code: 'EMPTY_RESULT' });
    expect(calls).toHaveLength(1);
    expect(calls[0].url).toContain('fanyi.youdao.com/translate');
  });

  it('parses youdao responses and rejects error codes / empty results', () => {
    expect(
      parseYoudaoResponse({ errorCode: 0, translateResult: [[{ src: 'hi', tgt: '嗨' }]] }),
    ).toBe('嗨');
    expect(() => parseYoudaoResponse({ errorCode: 50, translateResult: [] })).toThrow(ProviderError);
    expect(() => parseYoudaoResponse({ errorCode: 0, translateResult: [] })).toThrow(ProviderError);
    expect(() => parseYoudaoResponse({ errorCode: 0, translateResult: 'oops' })).toThrow(ProviderError);
    expect(() => parseYoudaoResponse(null)).toThrow(ProviderError);
  });
});

// ---------------------------------------------------------------------------
// MyMemory
// ---------------------------------------------------------------------------

describe('mymemory provider', () => {
  it('defaults auto source to en and maps zh-Hans to zh-CN', async () => {
    const { fetchImpl, calls } = makeFetch(() =>
      jsonResponse({ responseStatus: 200, responseData: { translatedText: '你好 世界' } }),
    );

    const result = await translateMyMemory(
      { text: 'hello world', from: 'auto', to: 'zh-Hans' },
      { fetchImpl },
    );

    expect(result).toBe('你好 世界');
    expect(calls[0].init?.method).toBe('GET');
    expect(calls[0].url).toContain('q=hello%20world');
    expect(calls[0].url).toContain('langpair=en%7Czh-CN');
  });

  it('maps explicit source and target languages', async () => {
    const { fetchImpl, calls } = makeFetch(() =>
      jsonResponse({ responseStatus: 200, responseData: { translatedText: 'Hello' } }),
    );

    const result = await translateMyMemory({ text: '你好', from: 'zh-Hans', to: 'en' }, { fetchImpl });
    expect(result).toBe('Hello');
    expect(calls[0].url).toContain('langpair=zh-CN%7Cen');
  });

  it('rejects on HTTP errors and error responseStatus', async () => {
    const httpError = makeFetch(() => textResponse('rate limited', 429));
    await expect(
      translateMyMemory({ text: 'hello', from: 'auto', to: 'zh-Hans' }, { fetchImpl: httpError.fetchImpl }),
    ).rejects.toMatchObject({ code: 'HTTP_ERROR' });

    const apiError = makeFetch(() =>
      jsonResponse({ responseStatus: 403, responseData: { translatedText: 'quota exceeded' } }),
    );
    await expect(
      translateMyMemory({ text: 'hello', from: 'auto', to: 'zh-Hans' }, { fetchImpl: apiError.fetchImpl }),
    ).rejects.toMatchObject({ code: 'BAD_RESPONSE' });
  });

  it('parses responses and rejects empty translations', () => {
    expect(parseMyMemoryResponse({ responseStatus: 200, responseData: { translatedText: ' 你好 ' } })).toBe(
      '你好',
    );
    expect(() => parseMyMemoryResponse({ responseStatus: 200, responseData: { translatedText: '' } })).toThrow(
      ProviderError,
    );
    expect(() => parseMyMemoryResponse({ responseStatus: 429, responseData: {} })).toThrow(ProviderError);
  });

  it('filters translations that equal the source text or contain MyMemory warnings', async () => {
    expect(
      parseMyMemoryResponse(
        { responseStatus: 200, responseData: { translatedText: 'n. 布局，构造；配置' } },
        'configuration',
      ),
    ).toBe('n. 布局，构造；配置');
    expect(() =>
      parseMyMemoryResponse(
        { responseStatus: 200, responseData: { translatedText: ' Configuration ' } },
        'configuration',
      ),
    ).toThrow(ProviderError);
    expect(() =>
      parseMyMemoryResponse(
        {
          responseStatus: 200,
          responseData: { translatedText: 'MYMEMORY WARNING: YOU USED ALL AVAILABLE FREE TRANSLATIONS.' },
        },
        'configuration',
      ),
    ).toThrow(ProviderError);
    expect(() =>
      parseMyMemoryResponse(
        {
          responseStatus: 200,
          quotaFinished: true,
          responseData: { translatedText: '你好' },
        },
        'hello',
      ),
    ).toThrow(ProviderError);

    expect(isInvalidMyMemoryTranslation('configuration', 'configuration')).toBe(true);
    expect(isInvalidMyMemoryTranslation('configuration', '   ')).toBe(true);
    expect(isInvalidMyMemoryTranslation('configuration', 'n. 布局，构造；配置')).toBe(false);
    expect(isInvalidMyMemoryTranslation('configuration', 'MYMEMORY WARNING: QUOTA')).toBe(true);

    const { fetchImpl } = makeFetch(() =>
      jsonResponse({ responseStatus: 200, responseData: { translatedText: 'configuration' } }),
    );
    await expect(
      translateMyMemory({ text: 'configuration', from: 'auto', to: 'zh-Hans' }, { fetchImpl }),
    ).rejects.toMatchObject({ code: 'INVALID_TRANSLATION' });
  });

  it('splits long text into queries of at most 400 characters', async () => {
    const { fetchImpl, calls } = makeFetch(() =>
      jsonResponse({ responseStatus: 200, responseData: { translatedText: 'x' } }),
    );

    const result = await translateMyMemory(
      { text: 'a'.repeat(900), from: 'en', to: 'zh-Hans' },
      { fetchImpl },
    );

    expect(calls).toHaveLength(3);
    expect(result).toBe('x\nx\nx');
    for (const call of calls) {
      const query = new URL(call.url).searchParams.get('q') ?? '';
      expect(query.length).toBeLessThanOrEqual(400);
      expect(query.length).toBeGreaterThan(0);
    }
  });
});

// ---------------------------------------------------------------------------
// Chrome 内置翻译
// ---------------------------------------------------------------------------

describe('chrome builtin provider', () => {
  afterEach(() => {
    delete (globalThis as unknown as { Translator?: unknown }).Translator;
  });

  it('reports PROVIDER_UNAVAILABLE when globalThis.Translator is missing', async () => {
    delete (globalThis as unknown as { Translator?: unknown }).Translator;
    expect(isChromeTranslatorAvailable()).toBe(false);
    await expect(
      translateChromeBuiltin({ text: 'hello', from: 'en', to: 'zh-Hans' }),
    ).rejects.toMatchObject({ code: 'PROVIDER_UNAVAILABLE' });
  });

  it('creates a translator with mapped language codes and translates', async () => {
    const translate = vi.fn(async (text: string) => `译:${text}`);
    const destroy = vi.fn();
    const create = vi.fn(async () => ({ translate, destroy }));
    const availability = vi.fn(async () => 'available');
    (globalThis as unknown as { Translator?: unknown }).Translator = { create, availability };

    expect(isChromeTranslatorAvailable()).toBe(true);
    const result = await translateChromeBuiltin({ text: 'hello', from: 'auto', to: 'zh-Hans' });

    expect(result).toBe('译:hello');
    expect(availability).toHaveBeenCalledWith({ sourceLanguage: 'en', targetLanguage: 'zh' });
    expect(create).toHaveBeenCalledWith({ sourceLanguage: 'en', targetLanguage: 'zh' });
    expect(translate).toHaveBeenCalledWith('hello');
    expect(destroy).toHaveBeenCalled();
  });

  it('fails with PROVIDER_UNAVAILABLE when the language pair is unavailable', async () => {
    const create = vi.fn(async () => ({ translate: vi.fn(async () => 'x') }));
    (globalThis as unknown as { Translator?: unknown }).Translator = {
      create,
      availability: async () => 'unavailable',
    };

    await expect(
      translateChromeBuiltin({ text: 'hello', from: 'en', to: 'zh-Hans' }),
    ).rejects.toMatchObject({ code: 'PROVIDER_UNAVAILABLE' });
    expect(create).not.toHaveBeenCalled();
  });

  it('rejects when source and target languages are identical', async () => {
    const create = vi.fn(async () => ({ translate: vi.fn(async () => 'x') }));
    (globalThis as unknown as { Translator?: unknown }).Translator = { create };

    await expect(
      translateChromeBuiltin({ text: 'hello', from: 'en', to: 'en' }),
    ).rejects.toMatchObject({ code: 'PROVIDER_UNAVAILABLE' });
    expect(create).not.toHaveBeenCalled();
  });
});
