import type { FetchLike } from '../types';
import { ProviderError } from '../types';
import type { ProviderFn, ProviderRequest } from '../translate';

/**
 * 必应免费翻译（网页版 translator，无需 API Key）。
 *
 * 流程（已实测可用）：
 * 1. GET https://www.bing.com/translator（浏览器自动带 UA，跟随重定向，最终可能是 cn.bing.com）；
 * 2. 从最终页面 HTML 解析：
 *    - IG: `IG:"([0-9A-F]+)"`
 *    - IID: `data-iid="([^"]+)"`
 *    - token/key: `params_AbusePreventionHelper = [<key>,"<token>"`
 * 3. POST 到最终 origin 的 `/ttranslatev3?isVertical=1&&IG=<IG>&IID=<IID>`，
 *    表单 `fromLang=en|auto-detect&to=<to>&text=<text>&token=<token>&key=<key>`；
 * 4. 响应 `[{"translations":[{"text":"..."}]}]`。
 *
 * 页面 token/IG/IID 缓存约 10 分钟；翻译失败或 token 过期时重新拉页面并重试一次。
 */

export const BING_TRANSLATOR_URL = 'https://www.bing.com/translator';
export const BING_SESSION_TTL_MS = 10 * 60 * 1000;

export interface BingSession {
  origin: string;
  ig: string;
  iid: string;
  token: string;
  key: string;
  fetchedAt: number;
}

export interface BingPageParams {
  ig: string;
  iid: string;
  token: string;
  key: string;
}

let cachedSession: BingSession | null = null;
let sessionPromise: Promise<BingSession> | null = null;

/** 测试用：清除模块级页面 token 缓存。 */
export function resetBingSessionCache(): void {
  cachedSession = null;
  sessionPromise = null;
}

export function isBingSessionFresh(fetchedAt: number, now: number = Date.now()): boolean {
  return now - fetchedAt < BING_SESSION_TTL_MS;
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

/** 从 Bing translator 页面 HTML 解析 IG / IID / token / key。 */
export function parseBingTranslatorPage(html: string): BingPageParams {
  const ig = html.match(/IG:"([0-9A-Fa-f]+)"/);
  const iid = html.match(/data-iid="([^"]+)"/);
  const helper = html.match(/params_AbusePreventionHelper\s*=\s*\[(\d+),\s*"([^"]+)"/);
  if (!ig || !iid || !helper) {
    throw new ProviderError('BAD_RESPONSE', 'Bing 翻译页面解析失败', { provider: 'bing' });
  }
  return {
    ig: ig[1],
    iid: iid[1],
    key: helper[1],
    token: helper[2],
  };
}

/** 解析 ttranslatev3 响应，拼接 translations[].text。 */
export function parseBingResponse(data: unknown): string {
  if (!Array.isArray(data)) {
    throw new ProviderError('BAD_RESPONSE', '必应翻译返回格式异常', { provider: 'bing' });
  }
  const parts: string[] = [];
  for (const entry of data) {
    const translations = (entry as { translations?: unknown } | null)?.translations;
    if (!Array.isArray(translations)) continue;
    for (const translation of translations) {
      const text = (translation as { text?: unknown } | null)?.text;
      if (typeof text === 'string') parts.push(text);
    }
  }
  const result = parts.join('\n').trim();
  if (!result) {
    throw new ProviderError('EMPTY_RESULT', '必应翻译返回了空译文', { provider: 'bing' });
  }
  return result;
}

async function fetchBingSession(fetchImpl: FetchLike): Promise<BingSession> {
  let response: Response;
  try {
    response = await fetchImpl(BING_TRANSLATOR_URL, {
      method: 'GET',
      redirect: 'follow',
      credentials: 'omit',
      headers: {
        Accept: 'text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8',
        'Accept-Language': 'zh-CN,zh;q=0.9,en;q=0.8',
      },
    });
  } catch (error) {
    throw new ProviderError('NETWORK_ERROR', `Bing 翻译页面请求失败：${errorMessage(error)}`, {
      provider: 'bing',
    });
  }
  if (!response.ok) {
    throw new ProviderError('HTTP_ERROR', `Bing 翻译页面请求失败（HTTP ${response.status}）`, {
      provider: 'bing',
    });
  }
  let html: string;
  try {
    html = await response.text();
  } catch (error) {
    throw new ProviderError('BAD_RESPONSE', `Bing 翻译页面读取失败：${errorMessage(error)}`, {
      provider: 'bing',
    });
  }
  const params = parseBingTranslatorPage(html);
  const finalUrl = response.url || BING_TRANSLATOR_URL;
  let origin = 'https://www.bing.com';
  try {
    origin = new URL(finalUrl).origin;
  } catch {
    // 保持默认 origin
  }
  return { ...params, origin, fetchedAt: Date.now() };
}

async function getBingSession(fetchImpl: FetchLike, force = false): Promise<BingSession> {
  if (sessionPromise) return sessionPromise;
  if (!force && cachedSession && isBingSessionFresh(cachedSession.fetchedAt)) {
    return cachedSession;
  }
  cachedSession = null;
  const promise = fetchBingSession(fetchImpl)
    .then((session) => {
      cachedSession = session;
      return session;
    })
    .finally(() => {
      sessionPromise = null;
    });
  sessionPromise = promise;
  return promise;
}

function invalidateBingSession(): void {
  cachedSession = null;
}

async function requestBingWithSession(
  session: BingSession,
  req: ProviderRequest,
  fetchImpl: FetchLike,
): Promise<string> {
  const fromLang = req.from && req.from !== 'auto' ? req.from : 'auto-detect';
  const form = new URLSearchParams({
    fromLang,
    to: req.to,
    text: req.text,
    token: session.token,
    key: session.key,
  });
  const url = `${session.origin}/ttranslatev3?isVertical=1&&IG=${encodeURIComponent(session.ig)}&IID=${encodeURIComponent(session.iid)}`;

  let response: Response;
  try {
    response = await fetchImpl(url, {
      method: 'POST',
      credentials: 'omit',
      headers: {
        'Content-Type': 'application/x-www-form-urlencoded',
        Accept: 'application/json',
      },
      body: form.toString(),
      ...(req.signal ? { signal: req.signal } : {}),
    });
  } catch (error) {
    throw new ProviderError('NETWORK_ERROR', `必应翻译请求失败：${errorMessage(error)}`, {
      provider: 'bing',
    });
  }
  if (!response.ok) {
    throw new ProviderError('HTTP_ERROR', `必应翻译失败（HTTP ${response.status}）`, {
      provider: 'bing',
    });
  }
  let data: unknown;
  try {
    data = await response.json();
  } catch (error) {
    throw new ProviderError('BAD_RESPONSE', `必应翻译响应解析失败：${errorMessage(error)}`, {
      provider: 'bing',
    });
  }
  return parseBingResponse(data);
}

/**
 * 请求必应翻译：使用缓存页面 token；失败/过期时清除缓存、重新拉页面并重试一次。
 */
async function requestBing(req: ProviderRequest, fetchImpl: FetchLike): Promise<string> {
  if (req.signal?.aborted) {
    throw new ProviderError('ABORTED', '翻译已取消', { provider: 'bing' });
  }
  let lastError: unknown;
  for (let attempt = 0; attempt < 2; attempt += 1) {
    if (req.signal?.aborted) {
      throw new ProviderError('ABORTED', '翻译已取消', { provider: 'bing' });
    }
    let session: BingSession;
    try {
      session = await getBingSession(fetchImpl, attempt > 0);
    } catch (error) {
      lastError = error;
      if (req.signal?.aborted) {
        throw new ProviderError('ABORTED', '翻译已取消', { provider: 'bing' });
      }
      if (attempt === 0) continue;
      throw error;
    }
    try {
      return await requestBingWithSession(session, req, fetchImpl);
    } catch (error) {
      lastError = error;
      invalidateBingSession();
      if (req.signal?.aborted) {
        throw new ProviderError('ABORTED', '翻译已取消', { provider: 'bing' });
      }
      if (attempt === 0) continue;
      throw error;
    }
  }
  if (lastError instanceof ProviderError) throw lastError;
  throw new ProviderError('TRANSLATE_FAILED', `必应翻译失败：${errorMessage(lastError)}`, {
    provider: 'bing',
  });
}

export function bingProvider(fetchImpl: FetchLike = fetch): ProviderFn {
  return (req: ProviderRequest) => requestBing(req, fetchImpl);
}

export async function translateBing(
  req: ProviderRequest,
  deps: { fetchImpl?: FetchLike } = {},
): Promise<string> {
  return requestBing(req, deps.fetchImpl ?? fetch);
}
