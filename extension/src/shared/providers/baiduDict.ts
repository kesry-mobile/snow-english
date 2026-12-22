import type { FetchLike } from '../types';
import { ProviderError } from '../types';
import { isChineseTarget } from '../translate';
import type { ProviderFn, ProviderRequest } from '../translate';

/**
 * 百度词典（fanyi.baidu.com/sug）——英文单词 → 中文的多语境释义源。
 *
 * GET https://fanyi.baidu.com/sug?kw=<encoded>
 * 响应：{ errno: 0, data: [{ k, v }] }
 * 选择 k 与查询词忽略大小写完全匹配的条目（如 java → Java），没有精确匹配时用第一条；
 * 返回 v（多语境释义，如 configuration → n. 配置; 布局，构造; [化]...; [物]...）。
 *
 * 仅用于目标语言为中文的翻译；非中文目标抛 UNSUPPORTED_LANGUAGE。
 */

export const BAIDU_DICT_URL = 'https://fanyi.baidu.com/sug';

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

interface BaiduDictEntry {
  k: string;
  v: string;
}

/** 解析百度词典响应；errno≠0、空数据、无有效释义或格式异常时抛 ProviderError。 */
export function parseBaiduDictResponse(data: unknown, query: string): string {
  if (!data || typeof data !== 'object' || Array.isArray(data)) {
    throw new ProviderError('BAD_RESPONSE', '百度词典返回格式异常', { provider: 'baiduDict' });
  }
  const record = data as Record<string, unknown>;
  const errno = Number(record.errno);
  if (!Number.isFinite(errno) || errno !== 0) {
    throw new ProviderError('BAD_RESPONSE', `百度词典返回错误（errno=${String(record.errno)}）`, {
      provider: 'baiduDict',
    });
  }

  const rawItems = Array.isArray(record.data) ? record.data : [];
  const entries: BaiduDictEntry[] = [];
  for (const item of rawItems) {
    if (!item || typeof item !== 'object' || Array.isArray(item)) continue;
    const entry = item as Record<string, unknown>;
    const k = typeof entry.k === 'string' ? entry.k.trim() : '';
    const v = typeof entry.v === 'string' ? entry.v.trim() : '';
    if (v) entries.push({ k, v });
  }
  if (entries.length === 0) {
    throw new ProviderError('EMPTY_RESULT', '百度词典未返回释义', { provider: 'baiduDict' });
  }

  const needle = query.trim().toLowerCase();
  const exact = entries.find((entry) => entry.k.toLowerCase() === needle);
  return (exact ?? entries[0]).v;
}

async function requestBaiduDict(req: ProviderRequest, fetchImpl: FetchLike): Promise<string> {
  if (!isChineseTarget(req.to)) {
    throw new ProviderError('UNSUPPORTED_LANGUAGE', '百度词典仅支持中文目标语言', {
      provider: 'baiduDict',
    });
  }
  const word = req.text.trim();
  if (!word) {
    throw new ProviderError('EMPTY_TEXT', '没有可翻译的文本', { provider: 'baiduDict' });
  }

  const url = `${BAIDU_DICT_URL}?kw=${encodeURIComponent(word)}`;
  let response: Response;
  try {
    response = await fetchImpl(url, {
      method: 'GET',
      credentials: 'omit',
      headers: {
        Accept: 'application/json',
        'Accept-Language': 'zh-CN,zh;q=0.9,en;q=0.8',
      },
      ...(req.signal ? { signal: req.signal } : {}),
    });
  } catch (error) {
    throw new ProviderError('NETWORK_ERROR', `百度词典请求失败：${errorMessage(error)}`, {
      provider: 'baiduDict',
    });
  }
  if (!response.ok) {
    throw new ProviderError('HTTP_ERROR', `百度词典请求失败（HTTP ${response.status}）`, {
      provider: 'baiduDict',
    });
  }
  let data: unknown;
  try {
    data = await response.json();
  } catch (error) {
    throw new ProviderError('BAD_RESPONSE', `百度词典响应解析失败：${errorMessage(error)}`, {
      provider: 'baiduDict',
    });
  }
  return parseBaiduDictResponse(data, word);
}

export function baiduDictProvider(fetchImpl: FetchLike = fetch): ProviderFn {
  return (req: ProviderRequest) => requestBaiduDict(req, fetchImpl);
}

export async function translateBaiduDict(
  req: ProviderRequest,
  deps: { fetchImpl?: FetchLike } = {},
): Promise<string> {
  return requestBaiduDict(req, deps.fetchImpl ?? fetch);
}
