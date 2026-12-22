import type { FetchLike } from '../types';
import { ProviderError } from '../types';
import type { ProviderFn, ProviderRequest } from '../translate';
import { isChineseTarget } from '../translate';

/**
 * 有道词典（jsonapi）——英文单词 → 中文的高质量释义源。
 *
 * GET https://dict.youdao.com/jsonapi?q=<word>
 * 解析 ec.word[0].trs[].tr[].l.i[] 拼接释义（与 server/internal/dict 保持一致：去重、用“；”连接），
 * 并提取 ec.word[0].ukphone / usphone 作为音标（可选）。
 */

export const YOUDAO_DICT_URL = 'https://dict.youdao.com/jsonapi';

export interface YoudaoDictEntry {
  translation: string;
  phoneticUk: string;
  phoneticUs: string;
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

function asRecord(value: unknown): Record<string, unknown> | null {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : null;
}

function asString(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

/** 解析有道词典响应；没有 ec.word[0] 或释义为空时抛 ProviderError。 */
export function parseYoudaoDictResponse(data: unknown): YoudaoDictEntry {
  const root = asRecord(data);
  const ec = asRecord(root?.ec);
  const words = Array.isArray(ec?.word) ? ec.word : [];
  const word = asRecord(words[0]);
  if (!word) {
    throw new ProviderError('EMPTY_RESULT', '有道词典未返回词条', { provider: 'youdaoDict' });
  }

  const parts: string[] = [];
  const seen = new Set<string>();
  const trsList = Array.isArray(word.trs) ? word.trs : [];
  for (const trs of trsList) {
    const trsRecord = asRecord(trs);
    const trList = Array.isArray(trsRecord?.tr) ? trsRecord.tr : [];
    for (const tr of trList) {
      const trRecord = asRecord(tr);
      const l = asRecord(trRecord?.l);
      const items = Array.isArray(l?.i) ? l.i : [];
      for (const item of items) {
        if (typeof item !== 'string') continue;
        const cleaned = item.trim().replace(/^[；;\s]+|[；;\s]+$/g, '');
        if (!cleaned || seen.has(cleaned)) continue;
        seen.add(cleaned);
        parts.push(cleaned);
      }
    }
  }

  const translation = parts.join('；');
  if (!translation) {
    throw new ProviderError('EMPTY_RESULT', '有道词典未返回释义', { provider: 'youdaoDict' });
  }
  return {
    translation,
    phoneticUk: asString(word.ukphone).trim(),
    phoneticUs: asString(word.usphone).trim(),
  };
}

/** 仅返回释义文本的便捷解析（provider 使用）。 */
export function parseYoudaoDictTranslation(data: unknown): string {
  return parseYoudaoDictResponse(data).translation;
}

async function requestYoudaoDict(req: ProviderRequest, fetchImpl: FetchLike): Promise<string> {
  const word = req.text.trim();
  if (!word) {
    throw new ProviderError('EMPTY_TEXT', '没有可翻译的文本', { provider: 'youdaoDict' });
  }
  if (!isChineseTarget(req.to)) {
    throw new ProviderError('UNSUPPORTED_LANGUAGE', '有道词典仅支持翻译为中文', {
      provider: 'youdaoDict',
    });
  }
  const url = `${YOUDAO_DICT_URL}?q=${encodeURIComponent(word)}`;
  let response: Response;
  try {
    response = await fetchImpl(url, {
      method: 'GET',
      headers: { Accept: 'application/json' },
      ...(req.signal ? { signal: req.signal } : {}),
    });
  } catch (error) {
    throw new ProviderError('NETWORK_ERROR', `有道词典请求失败：${errorMessage(error)}`, {
      provider: 'youdaoDict',
    });
  }
  if (!response.ok) {
    throw new ProviderError('HTTP_ERROR', `有道词典请求失败（HTTP ${response.status}）`, {
      provider: 'youdaoDict',
    });
  }
  let data: unknown;
  try {
    data = await response.json();
  } catch (error) {
    throw new ProviderError('BAD_RESPONSE', `有道词典响应解析失败：${errorMessage(error)}`, {
      provider: 'youdaoDict',
    });
  }
  return parseYoudaoDictTranslation(data);
}

export function youdaoDictProvider(fetchImpl: FetchLike = fetch): ProviderFn {
  return (req: ProviderRequest) => requestYoudaoDict(req, fetchImpl);
}

export async function translateYoudaoDict(
  req: ProviderRequest,
  deps: { fetchImpl?: FetchLike } = {},
): Promise<string> {
  return requestYoudaoDict(req, deps.fetchImpl ?? fetch);
}
