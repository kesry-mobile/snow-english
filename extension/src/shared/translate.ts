import {
  AUTO_PROVIDER_ORDER,
  AUTO_WORD_PROVIDER_ORDER,
  DEFAULT_SETTINGS,
  MAX_CACHEABLE_TEXT_LENGTH,
  MAX_TEXT_LENGTH,
  PROVIDER_TIMEOUT_MS,
  TRANSLATE_CACHE_MAX_ENTRIES,
  TRANSLATE_CACHE_TTL_MS,
  TRANSLATE_CACHE_VERSION,
} from './constants';
import type {
  ProviderId,
  ProviderSetting,
  TranslateCache,
  TranslateCacheEntry,
} from './types';
import { ProviderError } from './types';

/**
 * 翻译调度与回退。
 *
 * - 纯函数 + 依赖注入：翻译源以 map 传入，缓存以 accessor 传入，便于单元测试。
 * - auto 顺序：句子/短语 bing → chrome → mymemory；
 *   单个英文单词 → 中文 baiduDict → bing → chrome（跳过 MyMemory）。
 * - 缓存按实际 provider 存储（不再写 auto 键）；auto 只信任首选 provider 的缓存，
 *   首选失败后才使用后备 provider 的缓存/请求（TTL 7 天，最多 500 条）。
 * - 长文本（>2000 字符）按段落/句子切分后逐段翻译再拼接。
 * - 每个翻译源请求都有超时（默认 15 秒）：超时记为“<id>: 请求超时”并回退到下一个翻译源；
 *   调用方取消（signal 中止）时不回退，直接抛出 ABORTED。
 */

export interface ProviderRequest {
  text: string;
  from: string;
  to: string;
  signal?: AbortSignal;
}

export type ProviderFn = (req: ProviderRequest) => Promise<string>;

export type TranslateMode = 'word' | 'text';

export interface TranslateRequest {
  text: string;
  from?: string;
  to?: string;
  provider?: ProviderSetting;
  /** word（默认）：单个英文单词可用词典多义；text：整页/整段按句子翻译，不使用词典词条。 */
  mode?: TranslateMode;
  signal?: AbortSignal;
}

export interface CacheAccessor {
  get(key: string): string | null;
  set(key: string, value: string): void;
  snapshot(): TranslateCache;
  size(): number;
}

export interface TranslateDeps {
  providers: Partial<Record<ProviderId, ProviderFn>>;
  cache?: CacheAccessor;
  now?: () => number;
  /** 单个翻译源请求的超时（毫秒），默认 PROVIDER_TIMEOUT_MS；≤0 表示不设超时。 */
  providerTimeoutMs?: number;
}

export interface TranslateResult {
  text: string;
  /** 实际使用的翻译源；命中缓存时为缓存所属 provider。 */
  provider: ProviderId | null;
  /** 请求指定的翻译源（auto 或具体 id）。 */
  requested: ProviderSetting;
  cached: boolean;
  /** 本次结果对应的缓存键，供后台持久化。 */
  key: string;
  to: string;
  from: string;
}

function normalizeForCache(text: string): string {
  return text.replace(/\s+/g, ' ').trim();
}

/** 缓存键：(版本, 实际 provider, to, text)，文本做空白归一化；不使用 auto 键。 */
export function translateCacheKey(text: string, to: string, provider: ProviderId): string {
  return `${TRANSLATE_CACHE_VERSION}\u0000${provider}\u0000${to}\u0000${normalizeForCache(text)}`;
}

/** 单个英文单词（允许内部连字符/撇号），用于选择单词优先链（baiduDict → bing → chrome）。 */
export function isEnglishWord(text: string): boolean {
  return /^[A-Za-z][A-Za-z'-]*$/.test(text.trim());
}

const CHINESE_TARGETS = new Set(['zh', 'zh-hans', 'zh-hant', 'zh-cn', 'zh-tw']);

/** 目标语言是否为中文。 */
export function isChineseTarget(to: string): boolean {
  return CHINESE_TARGETS.has(to.toLowerCase());
}

/** auto 模式的翻译源顺序：英文单词 → 中文走高精度词典链，其余保持通用链。 */
export function autoProviderOrder(
  text: string,
  to: string,
  mode: TranslateMode = 'word',
): ProviderId[] {
  if (mode !== 'text' && isEnglishWord(text) && isChineseTarget(to)) {
    return [...AUTO_WORD_PROVIDER_ORDER];
  }
  return [...AUTO_PROVIDER_ORDER];
}

/**
 * 内存缓存访问器。传入从 chrome.storage 读出的缓存对象，
 * 读取时校验 TTL，写入时按最近使用时间裁剪到 500 条。
 */
export function createMemoryCache(
  initial: TranslateCache = {},
  now: () => number = Date.now,
): CacheAccessor {
  const entries: TranslateCache = {};
  for (const [key, entry] of Object.entries(initial)) {
    if (
      entry &&
      typeof entry.t === 'string' &&
      typeof entry.ts === 'number' &&
      Number.isFinite(entry.ts)
    ) {
      entries[key] = { t: entry.t, ts: entry.ts };
    }
  }

  const prune = (): void => {
    const current = now();
    for (const [key, entry] of Object.entries(entries)) {
      if (current - entry.ts > TRANSLATE_CACHE_TTL_MS) delete entries[key];
    }
  };

  const trim = (): void => {
    const keys = Object.keys(entries);
    if (keys.length <= TRANSLATE_CACHE_MAX_ENTRIES) return;
    keys.sort((a, b) => entries[b].ts - entries[a].ts);
    for (const key of keys.slice(TRANSLATE_CACHE_MAX_ENTRIES)) delete entries[key];
  };

  return {
    get(key: string): string | null {
      const entry: TranslateCacheEntry | undefined = entries[key];
      if (!entry) return null;
      if (now() - entry.ts > TRANSLATE_CACHE_TTL_MS) {
        delete entries[key];
        return null;
      }
      return entry.t;
    },
    set(key: string, value: string): void {
      prune();
      entries[key] = { t: value, ts: now() };
      trim();
    },
    snapshot(): TranslateCache {
      prune();
      const copy: TranslateCache = {};
      for (const [key, entry] of Object.entries(entries)) copy[key] = { ...entry };
      return copy;
    },
    size(): number {
      prune();
      return Object.keys(entries).length;
    },
  };
}

/**
 * 把长文本切成每段 ≤ maxLength 的块：
 * 先按空行分段，再按句末标点断句，最后按长度硬切；相邻短句合并以减少请求数。
 */
export function splitLongText(text: string, maxLength: number = MAX_TEXT_LENGTH): string[] {
  const limit = Math.max(1, Math.floor(maxLength));
  const normalized = text.replace(/\r\n?/g, '\n').trim();
  if (!normalized) return [];
  if (normalized.length <= limit) return [normalized];

  const units: string[] = [];
  for (const paragraph of normalized.split(/\n{2,}/)) {
    const trimmed = paragraph.trim();
    if (!trimmed) continue;
    if (trimmed.length <= limit) {
      units.push(trimmed);
      continue;
    }
    const sentences = trimmed
      .split(/(?<=[.!?。！？；;])\s+|\n+/)
      .map((sentence) => sentence.trim())
      .filter(Boolean);
    for (const sentence of sentences) {
      if (sentence.length <= limit) {
        units.push(sentence);
      } else {
        for (let i = 0; i < sentence.length; i += limit) {
          units.push(sentence.slice(i, i + limit));
        }
      }
    }
  }

  const chunks: string[] = [];
  let current = '';
  for (const unit of units) {
    if (!current) {
      current = unit;
      continue;
    }
    if (current.length + 1 + unit.length <= limit) {
      current = `${current} ${unit}`;
    } else {
      chunks.push(current);
      current = unit;
    }
  }
  if (current) chunks.push(current);
  return chunks;
}

function cacheableText(raw: string, text: string): boolean {
  return raw.length <= MAX_CACHEABLE_TEXT_LENGTH && text.length <= MAX_CACHEABLE_TEXT_LENGTH;
}

/**
 * translateWithProvider 因超时而中止请求时使用的 AbortSignal.reason。
 * 熔断器据此区分“翻译源挂起超时”（计入失败）与“调用方取消”（不计入失败）。
 */
export const PROVIDER_TIMEOUT_ABORT_REASON: unique symbol = Symbol('snow-provider-timeout');

/**
 * 调用翻译源并施加超时：
 * - 翻译源收到的是组合后的 signal：调用方取消（req.signal 中止）时一并中止；
 * - 超时后中止请求，并以 ProviderError(TIMEOUT) 结束等待（即使翻译源不响应 signal 也不会一直挂起）；
 * - 无论成功或失败都会清除定时器并移除对调用方 signal 的监听。
 */
async function callProviderWithTimeout(
  id: ProviderId,
  provider: ProviderFn,
  req: ProviderRequest,
  timeoutMs: number,
): Promise<string> {
  const controller = new AbortController();
  const external = req.signal;
  const onExternalAbort = (): void => controller.abort();
  if (external) {
    if (external.aborted) controller.abort();
    else external.addEventListener('abort', onExternalAbort, { once: true });
  }

  let timedOut = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const timeout = new Promise<never>((_resolve, reject) => {
    if (timeoutMs > 0) {
      timer = setTimeout(() => {
        timedOut = true;
        controller.abort(PROVIDER_TIMEOUT_ABORT_REASON);
        reject(new ProviderError('TIMEOUT', '请求超时', { provider: id }));
      }, timeoutMs);
    }
  });

  try {
    return await Promise.race([provider({ ...req, signal: controller.signal }), timeout]);
  } catch (error) {
    // 超时后翻译源自身也会因 signal 中止而报错：统一按“请求超时”记录，便于回退与熔断统计。
    if (timedOut && !external?.aborted) throw new ProviderError('TIMEOUT', '请求超时', { provider: id });
    throw error;
  } finally {
    if (timer !== undefined) clearTimeout(timer);
    external?.removeEventListener('abort', onExternalAbort);
  }
}

async function translateWithProvider(
  id: ProviderId,
  provider: ProviderFn,
  raw: string,
  from: string,
  to: string,
  signal: AbortSignal | undefined,
  cache: CacheAccessor | undefined,
  key: string,
  timeoutMs: number,
): Promise<string> {
  const chunks = splitLongText(raw, MAX_TEXT_LENGTH);
  const parts: string[] = [];
  for (const chunk of chunks) {
    if (signal?.aborted) throw new ProviderError('ABORTED', '翻译已取消');
    const translated = await callProviderWithTimeout(id, provider, { text: chunk, from, to, signal }, timeoutMs);
    const trimmed = (translated ?? '').trim();
    if (!trimmed) {
      throw new ProviderError('EMPTY_RESULT', `${id} 返回了空译文`, { provider: id });
    }
    parts.push(trimmed);
  }
  const text = parts.join('\n');
  // 长文本不写入缓存，避免长段落译文占满 chrome.storage.local 配额。
  if (cacheableText(raw, text)) cache?.set(key, text);
  return text;
}

/**
 * 翻译入口：按顺序尝试翻译源。
 * - auto：先查/请求首选 provider；首选失败后才查后备 provider 缓存，再请求后备；
 *   全部失败抛出 ALL_PROVIDERS_FAILED（消息中列出每次尝试）。
 * - 指定具体源：只使用该源的缓存/请求，失败时保留该源的错误码
 *   （例如 Chrome 内置不可用 → PROVIDER_UNAVAILABLE）。
 * 缓存按实际 provider 存储；auto 不使用 auto 缓存键。
 * 调用方取消（signal.aborted）时不再回退，直接抛出 ABORTED。
 */
export async function translateText(req: TranslateRequest, deps: TranslateDeps): Promise<TranslateResult> {
  const raw = typeof req.text === 'string' ? req.text.trim() : '';
  if (!raw) throw new ProviderError('EMPTY_TEXT', '没有可翻译的文本');

  const requested: ProviderSetting = req.provider ?? 'auto';
  const mode: TranslateMode = req.mode ?? 'word';
  // Whole-page/paragraph translation must never use the word dictionary chain,
  // even if the user picked the dictionary provider explicitly.
  const effectiveRequested: ProviderSetting = mode === 'text' && requested === 'baiduDict' ? 'auto' : requested;
  const to = req.to ?? DEFAULT_SETTINGS.targetLang;
  const from = req.from ?? 'auto';
  const cache = deps.cache;
  const providerTimeoutMs = deps.providerTimeoutMs ?? PROVIDER_TIMEOUT_MS;

  const cachedResult = (id: ProviderId): TranslateResult | null => {
    const key = translateCacheKey(raw, to, id);
    const value = cache?.get(key);
    if (typeof value === 'string' && value.length > 0) {
      // 命中任意实际 provider 的缓存都返回该 provider 并标记 cached（卡片显示“百度词典 · 缓存”等）。
      // auto 的前置缓存查找只针对首选 provider；后备缓存仅在首选失败后才会被使用。
      return { text: value, provider: id, requested, cached: true, key, to, from };
    }
    return null;
  };

  const attempts: string[] = [];
  let lastProviderError: ProviderError | undefined;

  const attempt = async (id: ProviderId): Promise<TranslateResult | null> => {
    if (req.signal?.aborted) throw new ProviderError('ABORTED', '翻译已取消');
    const provider = deps.providers[id];
    if (!provider) {
      attempts.push(`${id}: PROVIDER_UNAVAILABLE`);
      return null;
    }
    try {
      const key = translateCacheKey(raw, to, id);
      const text = await translateWithProvider(
        id,
        provider,
        raw,
        from,
        to,
        req.signal,
        cache,
        key,
        providerTimeoutMs,
      );
      return { text, provider: id, requested, cached: false, key, to, from };
    } catch (error) {
      if (req.signal?.aborted) throw new ProviderError('ABORTED', '翻译已取消');
      if (error instanceof ProviderError) lastProviderError = error;
      const message = error instanceof Error ? error.message : String(error);
      attempts.push(`${id}: ${message}`);
      return null;
    }
  };

  if (effectiveRequested === 'auto') {
    const [preferred, ...fallbacks] = autoProviderOrder(raw, to, mode);
    if (preferred) {
      const cached = cachedResult(preferred);
      if (cached) return cached;
      const result = await attempt(preferred);
      if (result) return result;
    }
    // 首选没有缓存或请求失败后，才使用后备 provider 的缓存/请求。
    for (const id of fallbacks) {
      const cached = cachedResult(id);
      if (cached) return cached;
      const result = await attempt(id);
      if (result) return result;
    }
  } else {
    const cached = cachedResult(effectiveRequested);
    if (cached) return cached;
    const result = await attempt(effectiveRequested);
    if (result) return result;
  }

  // 指定了具体翻译源时，保留该源的错误码（例如 Chrome 内置不可用 → PROVIDER_UNAVAILABLE）；
  // auto 模式全部失败时统一返回 ALL_PROVIDERS_FAILED，并在消息中列出每次尝试。
  if (effectiveRequested !== 'auto' && lastProviderError) {
    throw new ProviderError(
      lastProviderError.code,
      `翻译失败：${lastProviderError.message}`,
      { provider: lastProviderError.provider, attempts },
    );
  }
  throw new ProviderError(
    'ALL_PROVIDERS_FAILED',
    `所有翻译源均失败（${attempts.join('；') || '无可用翻译源'}）`,
    { attempts },
  );
}
