import type { FetchLike } from '../types';
import { ProviderError } from '../types';
import { splitLongText } from '../translate';
import type { ProviderFn, ProviderRequest } from '../translate';

/**
 * MyMemory 免费翻译。
 *
 * GET https://api.mymemory.translated.net/get?q=<text>&langpair=<from>|<to>
 * 响应：{ responseStatus: 200, responseData: { translatedText } }
 *
 * 注意：
 * - 源语言默认 en（自动检测不可靠）；to=zh-Hans 映射为 zh-CN，zh-Hant → zh-TW。
 * - 免费接口单次查询上限约 500 字符，长文本在 provider 内切成 ≤400 字符的小段。
 */

export const MYMEMORY_URL = 'https://api.mymemory.translated.net/get';

export const MYMEMORY_MAX_QUERY_LENGTH = 400;

const LANG_MAP: Record<string, string> = {
  'zh-Hans': 'zh-CN',
  'zh-Hant': 'zh-TW',
  'zh-CN': 'zh-CN',
  'zh-TW': 'zh-TW',
  en: 'en',
  ja: 'ja',
  ko: 'ko',
};

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

/** 把扩展语言代码映射为 MyMemory 语言代码；auto 时源语言使用 en。 */
export function mapMyMemoryLang(lang: string, fallback: string): string {
  if (!lang || lang === 'auto') return fallback;
  if (lang === 'autodetect') return 'autodetect';
  return LANG_MAP[lang] ?? lang;
}

/** 解析 MyMemory 响应。 */
export function parseMyMemoryResponse(data: unknown): string {
  if (!data || typeof data !== 'object') {
    throw new ProviderError('BAD_RESPONSE', 'MyMemory 返回格式异常', { provider: 'mymemory' });
  }
  const parsed = data as {
    responseStatus?: unknown;
    responseData?: { translatedText?: unknown } | null;
  };
  if (Number(parsed.responseStatus) !== 200) {
    throw new ProviderError('BAD_RESPONSE', `MyMemory 翻译失败（status=${String(parsed.responseStatus)}）`, {
      provider: 'mymemory',
    });
  }
  const text = parsed.responseData?.translatedText;
  if (typeof text !== 'string' || !text.trim()) {
    throw new ProviderError('EMPTY_RESULT', 'MyMemory 返回了空译文', { provider: 'mymemory' });
  }
  return text.trim();
}

async function requestMyMemoryChunk(text: string, from: string, to: string, fetchImpl: FetchLike, signal?: AbortSignal): Promise<string> {
  const langpair = `${from}|${to}`;
  const url = `${MYMEMORY_URL}?q=${encodeURIComponent(text)}&langpair=${encodeURIComponent(langpair)}`;
  let response: Response;
  try {
    response = await fetchImpl(url, {
      method: 'GET',
      ...(signal ? { signal } : {}),
    });
  } catch (error) {
    throw new ProviderError('NETWORK_ERROR', `MyMemory 请求失败：${errorMessage(error)}`, { provider: 'mymemory' });
  }
  if (!response.ok) {
    throw new ProviderError('HTTP_ERROR', `MyMemory 翻译失败（HTTP ${response.status}）`, { provider: 'mymemory' });
  }
  let data: unknown;
  try {
    data = await response.json();
  } catch (error) {
    throw new ProviderError('BAD_RESPONSE', `MyMemory 响应解析失败：${errorMessage(error)}`, { provider: 'mymemory' });
  }
  return parseMyMemoryResponse(data);
}

async function requestMyMemory(req: ProviderRequest, fetchImpl: FetchLike): Promise<string> {
  // 自动检测不可靠：auto 时按设计默认 en；显式传入 autodetect 才使用自动检测。
  const from = mapMyMemoryLang(req.from, 'en');
  const to = mapMyMemoryLang(req.to, 'zh-CN');
  const chunks = splitLongText(req.text, MYMEMORY_MAX_QUERY_LENGTH);
  if (chunks.length === 0) {
    throw new ProviderError('EMPTY_TEXT', '没有可翻译的文本', { provider: 'mymemory' });
  }
  const parts: string[] = [];
  for (const chunk of chunks) {
    if (req.signal?.aborted) throw new ProviderError('ABORTED', '翻译已取消', { provider: 'mymemory' });
    parts.push(await requestMyMemoryChunk(chunk, from, to, fetchImpl, req.signal));
  }
  return parts.join('\n').trim();
}

export function mymemoryProvider(fetchImpl: FetchLike = fetch): ProviderFn {
  return (req: ProviderRequest) => requestMyMemory(req, fetchImpl);
}

export async function translateMyMemory(req: ProviderRequest, deps: { fetchImpl?: FetchLike } = {}): Promise<string> {
  return requestMyMemory(req, deps.fetchImpl ?? fetch);
}
