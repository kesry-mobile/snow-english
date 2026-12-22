import type { FetchLike } from '../types';
import { ProviderError } from '../types';
import type { ProviderFn, ProviderRequest } from '../translate';
import { isChineseTarget, isEnglishWord } from '../translate';
import { translateYoudaoDict } from './youdaoDict';

/**
 * 有道免费翻译（JSON 接口）。
 *
 * POST https://fanyi.youdao.com/translate?&doctype=json&type=AUTO&i=<encodeURIComponent(text)>
 * 响应：{ errorCode: 0, translateResult: [[{ src, tgt }]] }
 * 失败条件：非 200、errorCode !== 0、translateResult 为空。
 */

export const YOUDAO_TRANSLATE_URL = 'https://fanyi.youdao.com/translate';

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

/** 解析有道翻译响应，按行拼接 tgt。 */
export function parseYoudaoResponse(data: unknown): string {
  if (!data || typeof data !== 'object') {
    throw new ProviderError('BAD_RESPONSE', '有道翻译返回格式异常', { provider: 'youdao' });
  }
  const parsed = data as { errorCode?: unknown; translateResult?: unknown };
  if (Number(parsed.errorCode) !== 0) {
    throw new ProviderError('BAD_RESPONSE', `有道翻译返回错误（errorCode=${String(parsed.errorCode)}）`, {
      provider: 'youdao',
    });
  }
  if (!Array.isArray(parsed.translateResult)) {
    throw new ProviderError('BAD_RESPONSE', '有道翻译缺少 translateResult', { provider: 'youdao' });
  }

  const lines: string[] = [];
  for (const line of parsed.translateResult) {
    if (!Array.isArray(line)) continue;
    let text = '';
    for (const segment of line) {
      const tgt = (segment as { tgt?: unknown } | null)?.tgt;
      if (typeof tgt === 'string') text += tgt;
    }
    if (text.trim()) lines.push(text.trim());
  }
  const result = lines.join('\n').trim();
  if (!result) {
    throw new ProviderError('EMPTY_RESULT', '有道翻译返回了空译文', { provider: 'youdao' });
  }
  return result;
}

async function requestYoudaoTranslate(req: ProviderRequest, fetchImpl: FetchLike): Promise<string> {
  const url = `${YOUDAO_TRANSLATE_URL}?&doctype=json&type=AUTO&i=${encodeURIComponent(req.text)}`;
  let response: Response;
  try {
    response = await fetchImpl(url, {
      method: 'POST',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
      ...(req.signal ? { signal: req.signal } : {}),
    });
  } catch (error) {
    throw new ProviderError('NETWORK_ERROR', `有道翻译请求失败：${errorMessage(error)}`, { provider: 'youdao' });
  }
  if (!response.ok) {
    throw new ProviderError('HTTP_ERROR', `有道翻译失败（HTTP ${response.status}）`, { provider: 'youdao' });
  }
  let data: unknown;
  try {
    data = await response.json();
  } catch (error) {
    throw new ProviderError('BAD_RESPONSE', `有道翻译响应解析失败：${errorMessage(error)}`, { provider: 'youdao' });
  }
  return parseYoudaoResponse(data);
}

/**
 * 有道源：优先 fanyi 翻译接口；失败/空结果时用有道词典兜底
 * （当前网络下 fanyi 可能返回空，词典仍可用）。
 */
async function requestYoudao(req: ProviderRequest, fetchImpl: FetchLike): Promise<string> {
  try {
    return await requestYoudaoTranslate(req, fetchImpl);
  } catch (error) {
    if (req.signal?.aborted) throw error;
    if (error instanceof ProviderError && error.code === 'ABORTED') throw error;
    // 词典兜底只适用于“英文单词 → 中文”；其他语言/句子不要把中文释义混进译文。
    if (!isChineseTarget(req.to) || !isEnglishWord(req.text) || !['auto', 'en'].includes(req.from)) {
      throw error;
    }
    try {
      return await translateYoudaoDict(req, { fetchImpl });
    } catch (dictError) {
      if (error instanceof ProviderError) {
        const detail = dictError instanceof Error ? dictError.message : String(dictError);
        throw new ProviderError(error.code, `${error.message}（有道词典兜底失败：${detail}）`, {
          provider: 'youdao',
        });
      }
      throw dictError;
    }
  }
}

export function youdaoProvider(fetchImpl: FetchLike = fetch): ProviderFn {
  return (req: ProviderRequest) => requestYoudao(req, fetchImpl);
}

export async function translateYoudao(req: ProviderRequest, deps: { fetchImpl?: FetchLike } = {}): Promise<string> {
  return requestYoudao(req, deps.fetchImpl ?? fetch);
}
