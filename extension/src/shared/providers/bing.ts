import type { FetchLike } from '../types';
import { ProviderError } from '../types';
import type { ProviderFn, ProviderRequest } from '../translate';

/**
 * 必应免费翻译。
 *
 * 1. GET https://edge.microsoft.com/translate/auth → JWT（约 10 分钟有效，模块内缓存）
 * 2. POST https://api-edge.cognitive.microsofttranslator.com/translate?api-version=3.0&to=<to>
 *    Authorization: Bearer <jwt>，body: [{ "Text": "..." }]
 * 3. 响应：[{ "translations": [{ "text": "...", "to": "..." }] }]
 */

export const BING_AUTH_URL = 'https://edge.microsoft.com/translate/auth';
export const BING_TRANSLATE_URL = 'https://api-edge.cognitive.microsofttranslator.com/translate';

interface CachedToken {
  value: string;
  expiresAt: number;
}

let cachedToken: CachedToken | null = null;

/** 测试用：清除模块级 token 缓存。 */
export function resetBingTokenCache(): void {
  cachedToken = null;
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

/** 解析 JWT 的 exp（毫秒）；解析失败返回 0。 */
function jwtExpiry(jwt: string): number {
  try {
    const payload = jwt.split('.')[1];
    if (!payload) return 0;
    const base64 = payload.replace(/-/g, '+').replace(/_/g, '/');
    const padded = base64 + '='.repeat((4 - (base64.length % 4)) % 4);
    const parsed = JSON.parse(atob(padded)) as { exp?: unknown };
    return typeof parsed.exp === 'number' ? parsed.exp * 1000 : 0;
  } catch {
    return 0;
  }
}

/** 获取（并缓存）必应翻译 JWT。 */
export async function getBingToken(fetchImpl: FetchLike = fetch): Promise<string> {
  const now = Date.now();
  if (cachedToken && cachedToken.expiresAt > now + 30_000) return cachedToken.value;

  let response: Response;
  try {
    response = await fetchImpl(BING_AUTH_URL, { method: 'GET' });
  } catch (error) {
    throw new ProviderError('NETWORK_ERROR', `必应翻译鉴权请求失败：${errorMessage(error)}`, { provider: 'bing' });
  }
  if (!response.ok) {
    throw new ProviderError('HTTP_ERROR', `必应翻译鉴权失败（HTTP ${response.status}）`, { provider: 'bing' });
  }

  let token: string;
  try {
    token = (await response.text()).trim();
  } catch (error) {
    throw new ProviderError('BAD_RESPONSE', `必应翻译鉴权响应读取失败：${errorMessage(error)}`, { provider: 'bing' });
  }
  // 少数情况下响应可能带 JSON 引号，这里统一剥掉。
  if ((token.startsWith('"') && token.endsWith('"')) || (token.startsWith("'") && token.endsWith("'"))) {
    token = token.slice(1, -1);
  }
  if (!token) {
    throw new ProviderError('BAD_RESPONSE', '必应翻译鉴权返回了空 token', { provider: 'bing' });
  }

  const exp = jwtExpiry(token);
  cachedToken = {
    value: token,
    // JWT 有效期约 10 分钟：有 exp 时提前 30 秒过期，否则按 8 分钟缓存。
    expiresAt: exp > now + 60_000 ? exp - 30_000 : now + 8 * 60_000,
  };
  return token;
}

/** 解析必应翻译响应，返回拼接后的译文。 */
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

async function requestBing(req: ProviderRequest, fetchImpl: FetchLike): Promise<string> {
  const token = await getBingToken(fetchImpl);
  const url = new URL(BING_TRANSLATE_URL);
  url.searchParams.set('api-version', '3.0');
  url.searchParams.set('to', req.to);
  if (req.from && req.from !== 'auto') url.searchParams.set('from', req.from);

  let response: Response;
  try {
    response = await fetchImpl(url.toString(), {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${token}`,
      },
      body: JSON.stringify([{ Text: req.text }]),
      ...(req.signal ? { signal: req.signal } : {}),
    });
  } catch (error) {
    throw new ProviderError('NETWORK_ERROR', `必应翻译请求失败：${errorMessage(error)}`, { provider: 'bing' });
  }

  if (response.status === 401) {
    // token 可能已失效，清掉缓存让下次重新获取。
    cachedToken = null;
    throw new ProviderError('HTTP_ERROR', '必应翻译鉴权已过期（HTTP 401）', { provider: 'bing' });
  }
  if (!response.ok) {
    throw new ProviderError('HTTP_ERROR', `必应翻译失败（HTTP ${response.status}）`, { provider: 'bing' });
  }

  let data: unknown;
  try {
    data = await response.json();
  } catch (error) {
    throw new ProviderError('BAD_RESPONSE', `必应翻译响应解析失败：${errorMessage(error)}`, { provider: 'bing' });
  }
  return parseBingResponse(data);
}

/** 以 ProviderFn 形式暴露，便于注入 mock fetch。 */
export function bingProvider(fetchImpl: FetchLike = fetch): ProviderFn {
  return (req: ProviderRequest) => requestBing(req, fetchImpl);
}

export async function translateBing(req: ProviderRequest, deps: { fetchImpl?: FetchLike } = {}): Promise<string> {
  return requestBing(req, deps.fetchImpl ?? fetch);
}
