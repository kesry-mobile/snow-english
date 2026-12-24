/**
 * 雪英语扩展 —— 共享类型定义。
 *
 * 这里只放类型与少量无副作用的错误类，不引用 chrome / DOM API，
 * 以便 content script、service worker、popup、options 与单元测试共用。
 */

export type ProviderId = 'bing' | 'baiduDict' | 'mymemory' | 'chrome';

/** 设置里的翻译源：auto 表示按顺序回退。 */
export type ProviderSetting = 'auto' | ProviderId;

export type TargetLang = 'zh-Hans' | 'zh-Hant' | 'en' | 'ja' | 'ko';

export type BilingualStyle = 'below' | 'inline';

/** 整页译文显示方式：双语对照（原文+译文）或仅译文（替换原文，保留译文）。 */
export type PageDisplay = 'bilingual' | 'translationOnly';

/** 可注入的 fetch 签名（测试里用 mock 替换）。 */
export type FetchLike = (input: string, init?: RequestInit) => Promise<Response>;

export type PageTranslateState = 'idle' | 'translating' | 'translated' | 'stopped';

/** 自动保存状态：卡片与整页翻译共用（v0.3.0）。 */
export type AutoSaveStatus = 'none' | 'saving' | 'saved' | 'queued' | 'error';

export interface Settings {
  /** 服务端根地址，例如 https://api.snow-english.example（不含 /api/v1）。 */
  serverUrl: string;
  targetLang: TargetLang;
  provider: ProviderSetting;
  bilingualStyle: BilingualStyle;
  pageDisplay: PageDisplay;
  syncIntervalMin: number;
  selectionButton: boolean;
}

export interface AuthState {
  token: string;
  username: string;
  userId: number;
  loginAt: string;
}

export interface QueueItem {
  clientId: string;
  word: string;
  translation: string;
  phonetic?: string;
  context?: string;
  sourceUrl?: string;
  source: 'extension';
  capturedAt: string;
  /**
   * 归属账号：ownerKey(serverUrl, userId)。保存时已登录的条目会记录归属，
   * 切换账号/服务器后不再上传到其他账号；旧版本或离线保存的条目没有此字段，
   * 同步时由当前登录账号认领。仅用于本地队列，不会发送到服务端。
   */
  owner?: string;
}

export interface SaveWordInput {
  word: string;
  translation: string;
  context?: string;
  sourceUrl?: string;
  phonetic?: string;
}

export interface TranslateCacheEntry {
  t: string;
  ts: number;
}

export type TranslateCache = Record<string, TranslateCacheEntry>;

export interface LastSync {
  at: string;
  ok: boolean;
  error?: string;
  synced?: number;
  syncedWords?: number;
  syncedPassages?: number;
}

export interface ApiErrorShape {
  code: string;
  message: string;
}

/** 统一响应：{ ok: true, data } | { ok: false, error: { code, message } } */
export type Result<T> = { ok: true; data: T } | { ok: false; error: ApiErrorShape };

/** 翻译源返回的结构化错误（由 translate.ts 汇总为 ALL_PROVIDERS_FAILED）。 */
export class ProviderError extends Error {
  readonly code: string;
  readonly provider?: ProviderId;
  readonly attempts?: string[];

  constructor(code: string, message: string, options: { provider?: ProviderId; attempts?: string[] } = {}) {
    super(message);
    this.name = 'ProviderError';
    this.code = code;
    this.provider = options.provider;
    this.attempts = options.attempts;
  }
}

export function isProviderError(value: unknown): value is ProviderError {
  return value instanceof ProviderError;
}

// ---------------------------------------------------------------------------
// 服务端 API 数据结构
// ---------------------------------------------------------------------------

export interface UserInfo {
  id: number;
  username: string;
  displayName?: string;
  dailyGoal?: number;
  createdAt?: string;
}

export interface AuthResponse {
  token: string;
  user: UserInfo;
}

/** 服务端注册模式为 approval 时的注册响应：账号已创建、等待管理员审核，没有 token。 */
export interface PendingRegistration {
  pending: true;
  user: UserInfo;
}

export type RegisterResponse = AuthResponse | PendingRegistration;

export interface SyncResponseItem {
  clientId: string;
  id: number;
  status: string;
}

export interface SyncResponse {
  accepted: number;
  duplicates: number;
  items: SyncResponseItem[];
}

export interface HealthResponse {
  status: string;
  version?: string;
  time?: string;
}

// ---------------------------------------------------------------------------
// 扩展内部消息数据
// ---------------------------------------------------------------------------

export interface TranslateResponseData {
  text: string;
  /** 实际使用的翻译源；命中缓存时为 null。 */
  provider: ProviderId | null;
  /** 请求指定的翻译源（auto 或具体 id）。 */
  requested: ProviderSetting;
  cached: boolean;
  to: string;
  from: string;
}

export interface StatusData {
  loggedIn: boolean;
  username: string | null;
  serverUrl: string;
  pending: number;
  /** 待同步的句子/文章数量（passageQueue）。 */
  pendingPassages: number;
  pendingSentences: number;
  pendingArticles: number;
  lastSync: LastSync | null;
  settings: Settings;
}

export interface SaveWordResult {
  /** 是否新增到队列（重复时为 false）。 */
  added: boolean;
  duplicate: boolean;
  pending: number;
  synced: boolean;
  loginRequired: boolean;
  /** 队列超过上限时被丢弃的最旧条目数。 */
  dropped: number;
}

export interface SyncNowResult {
  synced: number;
  pending: number;
  loginRequired?: boolean;
  syncedWords?: number;
  syncedPassages?: number;
  pendingWords?: number;
  pendingPassages?: number;
  /** 本次同步中服务端返回的句子/文章分析摘要。 */
  passageSummaries?: PassageSummary[];
}

// ---------------------------------------------------------------------------
// 句子 / 整篇文章保存与同步（v0.2.0）
// ---------------------------------------------------------------------------

export type PassageKind = 'sentence' | 'article';

export interface PassageSegment {
  text: string;
  translation: string;
}

export interface SavePassageInput {
  kind: PassageKind;
  title?: string;
  sourceUrl?: string;
  segments?: PassageSegment[];
  /** 单段简写：segments 为空时使用 text + translation。 */
  text?: string;
  translation?: string;
  collectWords?: boolean;
  /** 自动保存（v0.3.0）：使用确定性 clientId，避免重复翻译重复入库。 */
  auto?: boolean;
}

export interface PassageQueueItem {
  clientId: string;
  kind: PassageKind;
  title: string;
  sourceUrl: string;
  segments: PassageSegment[];
  collectWords: boolean;
  capturedAt: string;
  /** 归属账号（同 QueueItem.owner）：仅本地使用，不上传。 */
  owner?: string;
}

export interface PassageGrammarHit {
  code: string;
  label: string;
  explanation: string;
  evidence: string;
}

export interface PassageAnalysisSentence {
  id: number;
  text: string;
  translation: string;
  grammar: PassageGrammarHit[];
  words: string[];
  matchedWordIds: number[];
}

export interface PassageSyncResponseItem {
  clientId: string;
  id: number;
  status: string;
  kind?: PassageKind;
  sentenceCount: number;
  wordCount: number;
  grammarCount: number;
  collectedWords: number;
  sentences: PassageAnalysisSentence[];
}

export interface PassageSyncResponse {
  accepted: number;
  duplicates: number;
  items: PassageSyncResponseItem[];
}

export interface PassageSummary {
  clientId: string;
  id: number | null;
  status: string;
  kind: PassageKind;
  sentenceCount: number;
  wordCount: number;
  grammarCount: number;
  collectedWords: number;
}

export interface SavePassageResult {
  added: boolean;
  duplicate: boolean;
  pending: number;
  synced: boolean;
  loginRequired: boolean;
  dropped: number;
  /** 是否已配置服务端（serverUrl 非空且不是默认占位地址）。 */
  serverConfigured?: boolean;
  /** 本次保存的分析摘要（服务端返回；离线/未登录时为 null）。 */
  analysis: PassageSummary | null;
}

export interface PassageQueueStats {
  total: number;
  sentences: number;
  articles: number;
}

/** content script 收集到的整页已翻译块。 */
export interface PagePassagePayload {
  title: string;
  sourceUrl: string;
  segments: PassageSegment[];
}

export interface LoginResult {
  loggedIn: true;
  username: string;
  userId: number;
  serverUrl: string;
  warning?: string;
}

/** 修改密码成功：服务端已返回新 token（旧 token 立即失效），后台已保存新登录态。 */
export interface ChangePasswordResult {
  username: string;
}

/** 注册成功但账号等待管理员审核（服务端注册模式为 approval）：尚未登录。 */
export interface PendingRegistrationResult {
  loggedIn: false;
  pending: true;
  username: string;
  userId: number;
  serverUrl: string;
  message: string;
}

export interface TestServerResult {
  status: string;
  version?: string;
  time?: string;
}

// ---------------------------------------------------------------------------
// 扩展更新（GitHub Releases / chrome.runtime.requestUpdateCheck）
// ---------------------------------------------------------------------------

export type StoreUpdateStatus = 'update_available' | 'no_update' | 'throttled' | 'error';

/** chrome.runtime.requestUpdateCheck 的统一结果（unpacked 扩展可能为 error/throttled）。 */
export interface StoreUpdateCheck {
  status: StoreUpdateStatus;
  version?: string;
  error?: string;
}

export interface UpdateCheckData {
  currentVersion: string;
  latestVersion: string | null;
  /** latestVersion 是否确实高于 currentVersion（商店更新可能没有版本号）。 */
  latestIsNewer: boolean;
  hasUpdate: boolean;
  /** GitHub release 的 .zip 资产地址（仅当 GitHub 版本更新时提供）。 */
  downloadUrl: string | null;
  /** GitHub release 页面（html_url）。 */
  releaseUrl: string | null;
  releaseName: string | null;
  publishedAt: string | null;
  checkedAt: string;
  store: StoreUpdateCheck;
  pendingUpdateVersion: string | null;
  /** 商店更新（requestUpdateCheck）或 onUpdateAvailable 记录了比当前更新的版本。 */
  storeUpdateAvailable: boolean;
  /** GitHub 检查失败时的错误信息（此时可能仍能通过商店更新）。 */
  githubError: string | null;
}

export interface ApplyUpdateData {
  action: 'reload' | 'open_url';
  url?: string;
  version?: string | null;
}

/** chrome.runtime.onUpdateAvailable 记录的待更新版本。 */
export interface PendingUpdate {
  version: string;
  at: string;
}

export interface PageState {
  state: PageTranslateState;
  done: number;
  total: number;
  failed: number;
  style: BilingualStyle;
  display: PageDisplay;
  translatedCount: number;
  /** 整页翻译完成/停止后的自动保存状态（v0.3.0）。 */
  autoSaveStatus?: AutoSaveStatus;
}

export interface PageProgress {
  type: 'pageProgress';
  /** 由 background 根据 sender.tab 补充；content 直接广播时没有该字段。 */
  tabId?: number;
  state: PageTranslateState;
  done: number;
  total: number;
  failed: number;
  style?: BilingualStyle;
  display?: PageDisplay;
  translatedCount?: number;
  autoSaveStatus?: AutoSaveStatus;
}

export interface TranslateSelectionPayload {
  started: boolean;
}

export interface TranslateWithChromePayload {
  text: string;
}

export interface TranslatePagePayload {
  started: boolean;
  reason?: string;
  state: PageState;
}

// ---------------------------------------------------------------------------
// 消息协议（content / popup / options ↔ background）
// ---------------------------------------------------------------------------

export type Message =
  | {
      type: 'translate';
      text: string;
      from?: string;
      to?: string;
      provider?: ProviderSetting;
      /** word：词典模式（默认）；text：整页/整段句子翻译，不返回词典词条。 */
      mode?: 'word' | 'text';
    }
  | { type: 'translatePage'; tabId?: number; force?: boolean; display?: PageDisplay }
  | { type: 'pageState'; tabId?: number }
  | { type: 'stopPage'; tabId?: number }
  | { type: 'restorePage'; tabId?: number }
  | {
      type: 'saveWord';
      word: string;
      translation: string;
      context?: string;
      sourceUrl?: string;
      phonetic?: string;
    }
  | { type: 'syncNow' }
  | { type: 'getStatus' }
  | { type: 'login'; username: string; password: string; serverUrl: string }
  | { type: 'register'; username: string; password: string; serverUrl: string }
  | { type: 'changePassword'; currentPassword: string; newPassword: string }
  | { type: 'logout' }
  | { type: 'testServer'; serverUrl?: string }
  | { type: 'getSettings' }
  | { type: 'saveSettings'; settings: Partial<Settings> }
  | { type: 'checkUpdate' }
  | { type: 'applyUpdate' }
  | {
      type: 'savePassage';
      kind: PassageKind;
      title?: string;
      sourceUrl?: string;
      segments?: PassageSegment[];
      text?: string;
      translation?: string;
      collectWords?: boolean;
      auto?: boolean;
    }
  | { type: 'collectPassages'; tabId?: number }
  // background → content script
  | { type: 'translateWithChrome'; text: string; from?: string; to?: string }
  | { type: 'translateSelection'; text: string; fromMenu?: boolean }
  | { type: 'showToast'; message: string }
  // content script → background（由 background 补充 tabId 后再广播给 popup）
  | PageProgress;

/** 由 background 处理的消息类型。 */
const BACKGROUND_MESSAGE_TYPES: ReadonlySet<string> = new Set([
  'translate',
  'translatePage',
  'pageState',
  'stopPage',
  'restorePage',
  'saveWord',
  'syncNow',
  'getStatus',
  'login',
  'register',
  'changePassword',
  'logout',
  'testServer',
  'getSettings',
  'saveSettings',
  'checkUpdate',
  'applyUpdate',
  'savePassage',
  'collectPassages',
]);

export function isBackgroundMessage(message: unknown): message is Message {
  if (!message || typeof message !== 'object') return false;
  const type = (message as { type?: unknown }).type;
  return typeof type === 'string' && BACKGROUND_MESSAGE_TYPES.has(type);
}
