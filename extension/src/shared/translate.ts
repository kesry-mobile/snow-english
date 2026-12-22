import {
  AUTO_PROVIDER_ORDER,
  AUTO_WORD_PROVIDER_ORDER,
  DEFAULT_SETTINGS,
  MAX_CACHEABLE_TEXT_LENGTH,
  MAX_TEXT_LENGTH,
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
 * - 相同 (text, to, provider) 命中缓存（TTL 7 天，最多 500 条）。
 * - 长文本（>2000 字符）按段落/句子切分后逐段翻译再拼接。
 */

export interface ProviderRequest {
  text: string;
  from: string;
  to: string;
  signal?: AbortSignal;
}

export type ProviderFn = (req: ProviderRequest) => Promise<string>;

export interface TranslateRequest {
  text: string;
  from?: string;
  to?: string;
  provider?: ProviderSetting;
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
}

export interface TranslateResult {
  text: string;
  /** 实际使用的翻译源；命中缓存时为 null（缓存不记录来源）。 */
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

/** 缓存键：(版本, provider, to, text)，文本做空白归一化；版本递增可使旧错误缓存失效。 */
export function translateCacheKey(text: string, to: string, provider: ProviderSetting): string {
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
export function autoProviderOrder(text: string, to: string): ProviderId[] {
  if (isEnglishWord(text) && isChineseTarget(to)) return [...AUTO_WORD_PROVIDER_ORDER];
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

/**
 * 翻译入口：按顺序尝试翻译源。
 * - auto：依次回退，全部失败抛出 ALL_PROVIDERS_FAILED（消息中列出每次尝试）；
 * - 指定具体源：失败时保留该源的错误码（例如 Chrome 内置不可用 → PROVIDER_UNAVAILABLE）。
 * 调用方取消（signal.aborted）时不再回退，直接抛出 ABORTED。
 */
export async function translateText(req: TranslateRequest, deps: TranslateDeps): Promise<TranslateResult> {
  const raw = typeof req.text === 'string' ? req.text.trim() : '';
  if (!raw) throw new ProviderError('EMPTY_TEXT', '没有可翻译的文本');

  const requested: ProviderSetting = req.provider ?? 'auto';
  const to = req.to ?? DEFAULT_SETTINGS.targetLang;
  const from = req.from ?? 'auto';
  const key = translateCacheKey(raw, to, requested);

  const cached = deps.cache?.get(key);
  if (typeof cached === 'string' && cached.length > 0) {
    return { text: cached, provider: null, requested, cached: true, key, to, from };
  }

  const order: ProviderId[] = requested === 'auto' ? autoProviderOrder(raw, to) : [requested];
  const attempts: string[] = [];
  let lastProviderError: ProviderError | undefined;

  for (const id of order) {
    if (req.signal?.aborted) throw new ProviderError('ABORTED', '翻译已取消');
    const provider = deps.providers[id];
    if (!provider) {
      attempts.push(`${id}: PROVIDER_UNAVAILABLE`);
      continue;
    }
    try {
      const chunks = splitLongText(raw, MAX_TEXT_LENGTH);
      const parts: string[] = [];
      for (const chunk of chunks) {
        if (req.signal?.aborted) throw new ProviderError('ABORTED', '翻译已取消');
        const translated = await provider({ text: chunk, from, to, signal: req.signal });
        const trimmed = (translated ?? '').trim();
        if (!trimmed) {
          throw new ProviderError('EMPTY_RESULT', `${id} 返回了空译文`, { provider: id });
        }
        parts.push(trimmed);
      }
      const text = parts.join('\n');
      // 长文本不写入缓存，避免长段落译文占满 chrome.storage.local 配额。
      if (raw.length <= MAX_CACHEABLE_TEXT_LENGTH && text.length <= MAX_CACHEABLE_TEXT_LENGTH) {
        deps.cache?.set(key, text);
      }
      return { text, provider: id, requested, cached: false, key, to, from };
    } catch (error) {
      if (req.signal?.aborted) throw new ProviderError('ABORTED', '翻译已取消');
      if (error instanceof ProviderError) lastProviderError = error;
      const message = error instanceof Error ? error.message : String(error);
      attempts.push(`${id}: ${message}`);
    }
  }

  // 指定了具体翻译源时，保留该源的错误码（例如 Chrome 内置不可用 → PROVIDER_UNAVAILABLE）；
  // auto 模式全部失败时统一返回 ALL_PROVIDERS_FAILED，并在消息中列出每次尝试。
  if (requested !== 'auto' && lastProviderError) {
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
