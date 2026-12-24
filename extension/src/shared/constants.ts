import type {
  BilingualStyle,
  PageDisplay,
  ProviderId,
  ProviderSetting,
  Settings,
  TargetLang,
} from './types';

/** 扩展版本号需与 manifest.json / package.json 保持一致（CI 会校验后两者）。 */
export const EXTENSION_VERSION = '0.4.2';

export const STORAGE_KEYS = {
  settings: 'settings',
  auth: 'auth',
  wordQueue: 'wordQueue',
  translateCache: 'translateCache',
  lastSync: 'lastSync',
  pendingUpdate: 'pendingUpdate',
  passageQueue: 'passageQueue',
} as const;

export const DEFAULT_SETTINGS: Settings = {
  serverUrl: 'https://api.snow-english.example',
  targetLang: 'zh-Hans',
  provider: 'auto',
  bilingualStyle: 'below',
  pageDisplay: 'bilingual',
  syncIntervalMin: 5,
  selectionButton: true,
};

export const PROVIDER_IDS: readonly ProviderId[] = ['bing', 'baiduDict', 'mymemory', 'chrome'];

/** 句子/短语的 auto 顺序：必应 → Chrome → MyMemory（MyMemory 仅最后兜底）。 */
export const AUTO_PROVIDER_ORDER: readonly ProviderId[] = ['bing', 'chrome', 'mymemory'];

/** 单个英文单词 → 中文时的 auto 顺序：百度词典优先，跳过 MyMemory。 */
export const AUTO_WORD_PROVIDER_ORDER: readonly ProviderId[] = ['baiduDict', 'bing', 'chrome'];

export const PROVIDER_SETTINGS: readonly ProviderSetting[] = ['auto', ...PROVIDER_IDS];

export const TARGET_LANGS: readonly TargetLang[] = ['zh-Hans', 'zh-Hant', 'en', 'ja', 'ko'];

export const BILINGUAL_STYLES: readonly BilingualStyle[] = ['below', 'inline'];

export const PAGE_DISPLAYS: readonly PageDisplay[] = ['bilingual', 'translationOnly'];

export const PAGE_DISPLAY_LABELS: Record<PageDisplay, string> = {
  bilingual: '双语对照',
  translationOnly: '仅译文',
};

export const PROVIDER_LABELS: Record<ProviderSetting, string> = {
  auto: '自动（单词：百度词典优先；句子：必应优先）',
  bing: '必应翻译',
  baiduDict: '百度词典',
  mymemory: 'MyMemory',
  chrome: 'Chrome 内置翻译',
};

export const PROVIDER_SHORT_LABELS: Record<ProviderSetting, string> = {
  auto: '自动',
  bing: '必应',
  baiduDict: '百度词典',
  mymemory: 'MyMemory',
  chrome: 'Chrome 内置',
};

export const LANG_LABELS: Record<TargetLang, string> = {
  'zh-Hans': '简体中文',
  'zh-Hant': '繁体中文',
  en: '英文',
  ja: '日文',
  ko: '韩文',
};

/** 划词与整页翻译允许的最大文本长度（字符）。 */
export const MAX_TEXT_LENGTH = 2000;

export const PAGE_TRANSLATE_CONCURRENCY = 3;

export const MAX_QUEUE_SIZE = 2000;

export const SYNC_BATCH_SIZE = 100;

/** 句子/整篇文章队列：单次同步 ≤20 条，队列上限 100 条（单条最大 20000 字符）。 */
export const PASSAGE_SYNC_BATCH_SIZE = 20;

export const MAX_PASSAGE_QUEUE_SIZE = 100;

export const MAX_PASSAGE_SEGMENTS = 200;

export const MAX_PASSAGE_TEXT_LENGTH = 20_000;

export const MAX_PASSAGE_TITLE_LENGTH = 200;

export const MAX_PASSAGE_SOURCE_URL_LENGTH = 2000;

/** 单词队列 sourceUrl 的最大 UTF-8 字节数（服务端限制 2048 字节，超出会整批拒绝）。 */
export const MAX_SOURCE_URL_BYTES = 2048;

export const TRANSLATE_CACHE_MAX_ENTRIES = 500;

export const TRANSLATE_CACHE_TTL_MS = 7 * 24 * 60 * 60 * 1000;

/** 翻译缓存键版本前缀：升级缓存结构/修正错误译文时递增，旧键不再命中。 */
export const TRANSLATE_CACHE_VERSION = 'v5';

/** 超过该长度的文本/译文不写入缓存，避免长段落挤占 chrome.storage.local 配额。 */
export const MAX_CACHEABLE_TEXT_LENGTH = 2000;

export const MIN_SYNC_INTERVAL_MIN = 1;

export const MAX_SYNC_INTERVAL_MIN = 1440;

export const SYNC_ALARM_NAME = 'snow-sync';

export const MENU_IDS = {
  translateSelection: 'snow-translate-selection',
  saveSelection: 'snow-save-selection',
  translatePage: 'snow-translate-page',
} as const;

export const SERVER_REQUEST_TIMEOUT_MS = 15000;

/** 翻译源单次请求的超时（毫秒）：连接挂起时中止该翻译源并回退到下一个。 */
export const PROVIDER_TIMEOUT_MS = 15000;

/** 翻译源熔断：连续失败达到该次数即熔断（失败次数只在下面的统计窗口内累计）。 */
export const PROVIDER_BREAKER_FAILURES = 3;

/** 失败次数的统计窗口（毫秒）：间隔超过窗口的失败不算“连续”，从窗口外重新计数。 */
export const PROVIDER_BREAKER_WINDOW_MS = 30_000;

/** 熔断后的冷却时间（毫秒）：过后放行一次探测请求，成功则恢复，失败则继续熔断。 */
export const PROVIDER_BREAKER_COOLDOWN_MS = 60_000;

/** 默认服务器地址是占位地址，扩展会把它展示给用户，但不会偷偷替换。 */
export const DEFAULT_SERVER_URL = DEFAULT_SETTINGS.serverUrl;

/**
 * 规范化服务器地址：去掉首尾空白与末尾斜杠。
 * 空值或非字符串返回默认地址（保留用户显式填写的非法值由调用方校验）。
 */
export function normalizeServerUrl(value: unknown): string {
  if (typeof value !== 'string') return DEFAULT_SETTINGS.serverUrl;
  const trimmed = value.trim().replace(/\/+$/, '');
  return trimmed || DEFAULT_SETTINGS.serverUrl;
}

/**
 * 队列项的归属键：规范化服务器地址 + 用户 id。
 * 退出登录或切换账号/服务器后，属于其他账号的待同步条目仍保留在本地队列，但不会再上传。
 */
export function ownerKey(serverUrl: string, userId: number): string {
  return `${normalizeServerUrl(serverUrl)}|${userId}`;
}

/**
 * 是否已配置真实服务端：空值或默认占位地址（https://api.snow-english.example）视为未配置。
 * 未配置时自动保存只写入本地 passageQueue，不发起网络同步。
 */
export function isServerConfigured(value: unknown): boolean {
  if (typeof value !== 'string') return false;
  const trimmed = value.trim().replace(/\/+$/, '');
  return trimmed !== '' && trimmed !== DEFAULT_SERVER_URL;
}

/** 校验服务器地址是否为合法的 http(s) URL。 */
export function isValidServerUrl(value: string): boolean {
  try {
    const url = new URL(value);
    return url.protocol === 'http:' || url.protocol === 'https:';
  } catch {
    return false;
  }
}
