import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  BING_AUTH_URL,
  parseBingResponse,
  resetBingTokenCache,
  translateBing,
} from '../src/shared/providers/bing';
import { translateChromeBuiltin, isChromeTranslatorAvailable } from '../src/shared/providers/chromeBuiltin';
import {
  isInvalidMyMemoryTranslation,
  parseMyMemoryResponse,
  translateMyMemory,
} from '../src/shared/providers/mymemory';
import { parseYoudaoResponse, translateYoudao } from '../src/shared/providers/youdao';
import {
  YOUDAO_DICT_URL,
  parseYoudaoDictResponse,
  parseYoudaoDictTranslation,
  translateYoudaoDict,
} from '../src/shared/providers/youdaoDict';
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

/** 构造一个带 exp 的假 JWT（只需要能被 atob 解析）。 */
function makeJwt(expSeconds: number): string {
  const encode = (value: unknown): string =>
    btoa(JSON.stringify(value)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '');
  return `${encode({ alg: 'HS256', typ: 'JWT' })}.${encode({ exp: expSeconds })}.signature`;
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
    resetBingTokenCache();
  });

  it('fetches a JWT then translates with the Bearer token', async () => {
    const jwt = makeJwt(Math.floor(Date.now() / 1000) + 600);
    const { fetchImpl, calls } = makeFetch((url) => {
      if (url === BING_AUTH_URL) return textResponse(jwt);
      return jsonResponse([{ translations: [{ text: '你好', to: 'zh-Hans' }] }]);
    });

    const result = await translateBing(
      { text: 'hello', from: 'auto', to: 'zh-Hans' },
      { fetchImpl },
    );

    expect(result).toBe('你好');
    expect(calls).toHaveLength(2);
    expect(calls[0].url).toBe(BING_AUTH_URL);
    expect(calls[1].url).toContain('api-edge.cognitive.microsofttranslator.com/translate');
    expect(calls[1].url).toContain('api-version=3.0');
    expect(calls[1].url).toContain('to=zh-Hans');
    expect(calls[1].url).not.toContain('from=');

    const headers = calls[1].init?.headers as Record<string, string>;
    expect(headers.Authorization).toBe(`Bearer ${jwt}`);
    expect(headers['Content-Type']).toBe('application/json');
    expect(calls[1].init?.method).toBe('POST');
    expect(JSON.parse(String(calls[1].init?.body))).toEqual([{ Text: 'hello' }]);
  });

  it('passes an explicit source language to bing', async () => {
    const jwt = makeJwt(Math.floor(Date.now() / 1000) + 600);
    const { fetchImpl, calls } = makeFetch((url) => {
      if (url === BING_AUTH_URL) return textResponse(jwt);
      return jsonResponse([{ translations: [{ text: 'Hello' }] }]);
    });

    await translateBing({ text: '你好', from: 'zh-Hans', to: 'en' }, { fetchImpl });
    expect(calls[1].url).toContain('from=zh-Hans');
    expect(calls[1].url).toContain('to=en');
  });

  it('caches the auth token across calls', async () => {
    const jwt = makeJwt(Math.floor(Date.now() / 1000) + 600);
    const { fetchImpl, calls } = makeFetch((url) => {
      if (url === BING_AUTH_URL) return textResponse(jwt);
      return jsonResponse([{ translations: [{ text: '译文' }] }]);
    });

    await translateBing({ text: 'one', from: 'auto', to: 'zh-Hans' }, { fetchImpl });
    await translateBing({ text: 'two', from: 'auto', to: 'zh-Hans' }, { fetchImpl });

    expect(calls.filter((call) => call.url === BING_AUTH_URL)).toHaveLength(1);
    expect(calls.filter((call) => call.url !== BING_AUTH_URL)).toHaveLength(2);
  });

  it('rejects when the auth endpoint fails', async () => {
    const { fetchImpl } = makeFetch(() => textResponse('oops', 500));
    await expect(
      translateBing({ text: 'hello', from: 'auto', to: 'zh-Hans' }, { fetchImpl }),
    ).rejects.toMatchObject({ code: 'HTTP_ERROR' });
  });

  it('clears the cached token and retries auth after a 401', async () => {
    const jwt = makeJwt(Math.floor(Date.now() / 1000) + 600);
    let translateAttempts = 0;
    const { fetchImpl, calls } = makeFetch((url) => {
      if (url === BING_AUTH_URL) return textResponse(jwt);
      translateAttempts += 1;
      if (translateAttempts === 1) return textResponse('unauthorized', 401);
      return jsonResponse([{ translations: [{ text: 'ok' }] }]);
    });

    await expect(
      translateBing({ text: 'hello', from: 'auto', to: 'zh-Hans' }, { fetchImpl }),
    ).rejects.toMatchObject({ code: 'HTTP_ERROR' });

    const result = await translateBing({ text: 'hello', from: 'auto', to: 'zh-Hans' }, { fetchImpl });
    expect(result).toBe('ok');
    expect(calls.filter((call) => call.url === BING_AUTH_URL)).toHaveLength(2);
  });

  it('parses bing responses and rejects malformed ones', () => {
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

  it('falls back to the Youdao dictionary when the translate endpoint returns an empty result', async () => {
    const { fetchImpl, calls } = makeFetch((url) => {
      if (url.startsWith(YOUDAO_DICT_URL)) {
        return jsonResponse({
          ec: {
            word: [
              {
                trs: [{ tr: [{ l: { i: ['n. 布局，构造；配置'] } }] }],
              },
            ],
          },
        });
      }
      return jsonResponse({ errorCode: 0, translateResult: [] });
    });

    const result = await translateYoudao(
      { text: 'configuration', from: 'auto', to: 'zh-Hans' },
      { fetchImpl },
    );

    expect(result).toBe('n. 布局，构造；配置');
    expect(calls).toHaveLength(2);
    expect(calls[0].url).toContain('fanyi.youdao.com/translate');
    expect(calls[1].url).toBe(`${YOUDAO_DICT_URL}?q=configuration`);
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
// 有道词典
// ---------------------------------------------------------------------------

describe('youdao dictionary provider', () => {
  it('parses configuration definitions and phonetics', () => {
    const data = {
      ec: {
        word: [
          {
            ukphone: 'kənˌfɪɡəˈreɪʃ(ə)n',
            usphone: 'kənˌfɪɡjəˈreɪʃ(ə)n',
            trs: [{ tr: [{ l: { i: ['n. 布局，构造；配置'] } }] }],
          },
        ],
      },
    };

    expect(parseYoudaoDictResponse(data)).toEqual({
      translation: 'n. 布局，构造；配置',
      phoneticUk: 'kənˌfɪɡəˈreɪʃ(ə)n',
      phoneticUs: 'kənˌfɪɡjəˈreɪʃ(ə)n',
    });
    expect(parseYoudaoDictTranslation(data)).toBe('n. 布局，构造；配置');
  });

  it('joins multiple definition entries with a Chinese semicolon and dedupes them', () => {
    const data = {
      ec: {
        word: [
          {
            trs: [
              { tr: [{ l: { i: ['v. 跑；', ' n. 跑步 '] } }] },
              { tr: [{ l: { i: ['v. 跑', 'n. 跑步'] } }] },
            ],
          },
        ],
      },
    };

    expect(parseYoudaoDictTranslation(data)).toBe('v. 跑；n. 跑步');
  });

  it('GETs the jsonapi endpoint with an encoded query and returns the definition', async () => {
    const { fetchImpl, calls } = makeFetch(() =>
      jsonResponse({
        ec: {
          word: [{ trs: [{ tr: [{ l: { i: ['n. 布局，构造；配置'] } }] }] }],
        },
      }),
    );

    const result = await translateYoudaoDict(
      { text: 'configuration', from: 'auto', to: 'zh-Hans' },
      { fetchImpl },
    );

    expect(result).toBe('n. 布局，构造；配置');
    expect(calls).toHaveLength(1);
    expect(calls[0].url).toBe(`${YOUDAO_DICT_URL}?q=configuration`);
    expect(calls[0].init?.method).toBe('GET');
  });

  it('rejects when the dictionary has no entry or no definitions', () => {
    expect(() => parseYoudaoDictResponse({})).toThrow(ProviderError);
    expect(() => parseYoudaoDictResponse({ ec: { word: [] } })).toThrow(ProviderError);
    expect(() =>
      parseYoudaoDictResponse({ ec: { word: [{ trs: [{ tr: [{ l: { i: ['  '] } }] }] }] } }),
    ).toThrow(ProviderError);
  });

  it('rejects on HTTP errors', async () => {
    const { fetchImpl } = makeFetch(() => textResponse('bad gateway', 502));
    await expect(
      translateYoudaoDict({ text: 'configuration', from: 'auto', to: 'zh-Hans' }, { fetchImpl }),
    ).rejects.toMatchObject({ code: 'HTTP_ERROR' });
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
