import * as api from './shared/api';
import { ApiError } from './shared/api';
import {
  EXTENSION_VERSION,
  MAX_CACHEABLE_TEXT_LENGTH,
  MAX_SYNC_INTERVAL_MIN,
  MENU_IDS,
  MIN_SYNC_INTERVAL_MIN,
  PASSAGE_SYNC_BATCH_SIZE,
  SYNC_ALARM_NAME,
  SYNC_BATCH_SIZE,
  isServerConfigured,
  isValidServerUrl,
  normalizeServerUrl,
  ownerKey,
} from './shared/constants';
import { shouldSyncAutoSave } from './shared/autoSave';
import { CircuitBreaker } from './shared/circuit';
import {
  createAutoPassageQueueItem,
  createPassageQueueItem,
  enqueuePassage,
  normalizePassageInput,
  passageQueueStats,
  passageSummaryFromSyncItem,
  removePassageByClientIds,
  takePassageBatch,
} from './shared/passages';
import { baiduDictProvider } from './shared/providers/baiduDict';
import { bingProvider } from './shared/providers/bing';
import { mymemoryProvider } from './shared/providers/mymemory';
import {
  createQueueItem,
  enqueueWord,
  isRejectedItemError,
  removeByClientIds,
  retryBatchItemByItem,
  selectOwnedItems,
  takeBatch,
} from './shared/queue';
import * as store from './shared/storage';
import { createMemoryCache, translateText } from './shared/translate';
import type { ProviderFn } from './shared/translate';
import {
  buildUpdateCheckData,
  compareVersions,
  decideUpdateAction,
  fetchLatestExtensionRelease,
  runStoreUpdateCheck,
  UpdateCheckError,
} from './shared/updates';
import type { ExtensionRelease } from './shared/updates';
import { ProviderError, isBackgroundMessage } from './shared/types';
import type {
  ApplyUpdateData,
  AuthResponse,
  AuthState,
  ChangePasswordResult,
  LoginResult,
  Message,
  PagePassagePayload,
  PageProgress,
  PageState,
  PassageQueueItem,
  PassageSyncResponse,
  PassageSummary,
  PendingUpdate,
  PendingRegistrationResult,
  ProviderId,
  ProviderSetting,
  QueueItem,
  Result,
  SavePassageInput,
  SavePassageResult,
  SaveWordInput,
  SaveWordResult,
  Settings,
  StatusData,
  StoreUpdateCheck,
  SyncResponse,
  SyncNowResult,
  TestServerResult,
  TranslatePagePayload,
  TranslateResponseData,
  TranslateSelectionPayload,
  TranslateWithChromePayload,
  UpdateCheckData,
} from './shared/types';

/**
 * 雪英语扩展 Service Worker。
 *
 * 职责：
 * - 翻译源调度（必应 → 有道 → MyMemory → Chrome 内置）与缓存；
 * - 单词队列入队、批量同步（≤100 条/批）、401 保留队列；
 * - 登录/注册/退出、服务器健康检查、设置读写；
 * - 右键菜单、chrome.alarms 定时同步；
 * - 把消息转发给 content script（必要时先注入 content.js）。
 *
 * 注意：Service Worker 中没有 DOM，不要使用 window/document。
 */

// ---------------------------------------------------------------------------
// 通用工具
// ---------------------------------------------------------------------------

function ok<T>(data: T): Result<T> {
  return { ok: true, data };
}

function fail(code: string, message: string): Result<never> {
  return { ok: false, error: { code, message } };
}

function nowIso(): string {
  return new Date().toISOString();
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

function isResult<T>(value: unknown): value is Result<T> {
  return Boolean(value && typeof value === 'object' && typeof (value as { ok?: unknown }).ok === 'boolean');
}

/** 向扩展页面（popup/options）广播消息；没有接收方时静默忽略。 */
function broadcast(message: Message): void {
  try {
    const result = chrome.runtime.sendMessage(message) as unknown;
    if (result && typeof (result as Promise<unknown>).catch === 'function') {
      void (result as Promise<unknown>).catch(() => undefined);
    }
  } catch {
    // popup 未打开时没有接收方，忽略即可。
  }
}

// ---------------------------------------------------------------------------
// content script 桥接
// ---------------------------------------------------------------------------

function isNoReceiverError(error: unknown): boolean {
  return /Receiving end does not exist|Could not establish connection/i.test(errorMessage(error));
}

async function resolveTabId(tabId?: number): Promise<number | null> {
  if (typeof tabId === 'number' && Number.isFinite(tabId)) return tabId;
  try {
    const tabs = await chrome.tabs.query({ active: true, lastFocusedWindow: true });
    return tabs[0]?.id ?? null;
  } catch {
    return null;
  }
}

/**
 * 向指定 tab 的 content script 发消息；若 content script 尚未注入（例如扩展安装前
 * 已打开的页面），自动注入 content.js 后重试一次。
 */
async function sendToContent<T>(tabId: number, message: Message): Promise<Result<T>> {
  try {
    const response = (await chrome.tabs.sendMessage(tabId, message)) as Result<T> | undefined;
    if (isResult<T>(response)) return response;
    return fail('NO_RESPONSE', '页面没有响应');
  } catch (error) {
    if (!isNoReceiverError(error)) {
      return fail('PAGE_UNAVAILABLE', `当前页面无法使用扩展：${errorMessage(error)}`);
    }
    try {
      await chrome.scripting.executeScript({ target: { tabId }, files: ['content.js'] });
    } catch (injectError) {
      return fail('PAGE_UNAVAILABLE', `当前页面不支持扩展：${errorMessage(injectError)}`);
    }
    try {
      // 样式用于整页译文节点；注入失败不影响 content.js 已提供的 Shadow DOM UI。
      await chrome.scripting.insertCSS({ target: { tabId }, files: ['content.css'] });
    } catch {
      // 忽略样式注入失败
    }
    try {
      const retry = (await chrome.tabs.sendMessage(tabId, message)) as Result<T> | undefined;
      if (isResult<T>(retry)) return retry;
      return fail('NO_RESPONSE', '页面没有响应');
    } catch (retryError) {
      return fail('PAGE_UNAVAILABLE', `当前页面无法使用扩展：${errorMessage(retryError)}`);
    }
  }
}

// ---------------------------------------------------------------------------
// 翻译
// ---------------------------------------------------------------------------

/**
 * 必应熔断器：service worker 存活期间由所有翻译请求共享。
 * 必应限流/宕机时每个段落不再重复请求并重拉翻译页，连续失败后快速失败并回退到后续翻译源。
 */
const bingBreaker = new CircuitBreaker({ label: '必应翻译', providerId: 'bing' });

function createProviders(tabId: number | null): Partial<Record<ProviderId, ProviderFn>> {
  return {
    bing: bingBreaker.guard(bingProvider()),
    baiduDict: baiduDictProvider(),
    mymemory: mymemoryProvider(),
    chrome: async (req) => {
      if (tabId === null) {
        throw new ProviderError('PROVIDER_UNAVAILABLE', '没有可用的网页上下文，无法使用 Chrome 内置翻译', {
          provider: 'chrome',
        });
      }
      const result = await sendToContent<TranslateWithChromePayload>(tabId, {
        type: 'translateWithChrome',
        text: req.text,
        from: req.from,
        to: req.to,
      });
      if (!result.ok) {
        throw new ProviderError(result.error.code || 'PROVIDER_UNAVAILABLE', result.error.message, {
          provider: 'chrome',
        });
      }
      return result.data.text;
    },
  };
}

async function handleTranslate(
  input: {
    text: string;
    from?: string;
    to?: string;
    provider?: ProviderSetting;
    mode?: 'word' | 'text';
  },
  tabId: number | null,
): Promise<Result<TranslateResponseData>> {
  const settings = await store.getSettings();
  const text = typeof input.text === 'string' ? input.text : '';
  if (!text.trim()) return fail('EMPTY_TEXT', '没有可翻译的文本');

  const to = input.to ?? settings.targetLang;
  const requested: ProviderSetting = input.provider ?? settings.provider;
  const from = input.from ?? 'auto';

  const accessor = createMemoryCache(await store.getTranslateCache());
  try {
    const result = await translateText(
      { text, from, to, provider: requested, mode: input.mode },
      { providers: createProviders(tabId), cache: accessor },
    );
    // 与 translate.ts 的缓存策略保持一致：过长文本/译文不写入缓存，避免挤占存储配额。
    if (
      !result.cached &&
      text.trim().length <= MAX_CACHEABLE_TEXT_LENGTH &&
      result.text.length <= MAX_CACHEABLE_TEXT_LENGTH
    ) {
      try {
        await store.mergeTranslateCacheEntry(result.key, result.text);
      } catch (cacheError) {
        // 缓存写入失败（例如存储配额不足）不应影响翻译结果返回。
        console.warn('[雪英语] 写入翻译缓存失败', cacheError);
      }
    }
    return ok({
      text: result.text,
      provider: result.provider,
      requested: result.requested,
      cached: result.cached,
      to: result.to,
      from: result.from,
    });
  } catch (error) {
    if (error instanceof ProviderError) return fail(error.code, error.message);
    return fail('TRANSLATE_FAILED', `翻译失败：${errorMessage(error)}`);
  }
}

// ---------------------------------------------------------------------------
// 单词队列与同步
// ---------------------------------------------------------------------------

async function handleSaveWord(input: SaveWordInput, fallbackSourceUrl?: string): Promise<Result<SaveWordResult>> {
  const word = (input.word ?? '').trim().slice(0, 200);
  if (!word) return fail('INVALID_WORD', '单词不能为空');

  // 保存时已登录：记录归属账号。切换账号/服务器后，属于其他账号的待同步条目不再上传。
  const [auth, settings] = await Promise.all([store.getAuth(), store.getSettings()]);
  const item = createQueueItem(
    {
      word,
      translation: (input.translation ?? '').trim().slice(0, 2000),
      context: input.context?.trim().slice(0, 1000),
      sourceUrl: (input.sourceUrl ?? fallbackSourceUrl ?? '').trim() || undefined,
      phonetic: input.phonetic?.trim().slice(0, 100),
    },
    { owner: queueOwner(settings.serverUrl, auth) },
  );

  const meta = await store.updateQueue((queue) => {
    const result = enqueueWord(queue, item);
    return {
      queue: result.queue,
      meta: { added: result.added, duplicate: result.duplicate, dropped: result.dropped },
    };
  });

  let synced = false;
  let loginRequired = false;
  if (auth?.token) {
    const sync = await syncNowInternal();
    const remaining = await store.getQueue();
    synced = !remaining.some((entry) => entry.clientId === item.clientId && entry.owner === item.owner);
    if (!synced && !sync.ok && sync.error.code === 'NEED_LOGIN') {
      loginRequired = true;
    }
  } else {
    loginRequired = true;
  }

  const pending = (await store.getQueue()).length;
  return ok({
    added: meta.added,
    duplicate: meta.duplicate,
    pending,
    synced,
    loginRequired,
    dropped: meta.dropped,
  });
}

function isAuthError(error: unknown): boolean {
  return (
    error instanceof ApiError &&
    (error.status === 401 || error.code === 'UNAUTHORIZED' || error.code === 'INVALID_CREDENTIALS')
  );
}

/**
 * 当前登录账号的队列归属键。未登录时不标记（条目保留在本地，由之后登录的账号认领）；
 * 用户 id 未知（旧版本保存的登录态）时同样不标记，避免之后重新登录被误判为其他账号。
 */
function queueOwner(serverUrl: string, auth: AuthState | null): string | undefined {
  if (!auth?.token || auth.userId <= 0) return undefined;
  return ownerKey(serverUrl, auth.userId);
}

/** 一批单词同步后的处理结果：需出队的 clientId、其中已同步的条数，以及是否有条目未被确认。 */
interface BatchOutcome {
  removeIds: string[];
  synced: number;
  partial: boolean;
}

function warnDroppedItem(label: string, value: string, error: unknown): void {
  console.warn(`[雪英语] 丢弃服务端拒绝的${label}（无法同步，以免堵住队列）：`, value, errorMessage(error));
}

/**
 * 同步一批单词。整批被服务端拒绝（HTTP 400，例如某条数据不合法）时改为逐条提交：
 * 仍被拒绝的条目永远不会被接受，直接丢弃，避免它堵住后面的所有单词。
 */
async function syncWordBatch(serverUrl: string, token: string, batch: readonly QueueItem[]): Promise<BatchOutcome> {
  const isConfirmed = (item: QueueItem, response: SyncResponse): boolean =>
    response.items.some((result) => result.clientId === item.clientId);
  try {
    const response = await api.syncWordbook(serverUrl, token, batch);
    const doneIds = batch.filter((item) => isConfirmed(item, response)).map((item) => item.clientId);
    if (doneIds.length === 0) {
      throw new ApiError('BAD_RESPONSE', '服务端没有确认任何单词，已保留本地队列', 200);
    }
    return { removeIds: doneIds, synced: doneIds.length, partial: doneIds.length < batch.length };
  } catch (error) {
    if (!isRejectedItemError(error)) throw error;
    if (batch.length === 1) {
      // 这一条刚才就是单独提交的，仍然被拒绝。
      warnDroppedItem('单词', batch[0].word, error);
      return { removeIds: [batch[0].clientId], synced: 0, partial: false };
    }
    const retry = await retryBatchItemByItem(
      batch,
      (item) => api.syncWordbook(serverUrl, token, [item]),
      isConfirmed,
      (item, reason) => warnDroppedItem('单词', item.word, reason),
    );
    if (retry.error) throw retry.error;
    return {
      removeIds: [
        ...retry.accepted.map(({ item }) => item.clientId),
        ...retry.rejected.map((item) => item.clientId),
      ],
      synced: retry.accepted.length,
      partial: false,
    };
  }
}

/**
 * 同步单词队列：每次取队首 ≤100 条 POST /wordbook/sync，200 按 items 出队。
 * 只发送属于当前账号（owner）或没有归属的条目；其他账号的条目保留在队列中，不会被上传。
 */
async function syncWordQueue(
  serverUrl: string,
  token: string,
  owner: string,
): Promise<{ synced: number; error: unknown }> {
  let synced = 0;
  try {
    // 上限保护：队列最多 2000 条，100 条/批 → 最多 20 轮；这里留足余量。
    for (let round = 0; round < 50; round += 1) {
      // 先过滤出当前账号的条目再取批次：其他账号的条目排在前面时不会堵住同步。
      const owned = selectOwnedItems(await store.getQueue(), owner);
      if (owned.length === 0) break;
      const batch = takeBatch(owned, SYNC_BATCH_SIZE);
      const outcome = await syncWordBatch(serverUrl, token, batch);
      await store.updateQueue((current) => ({
        queue: removeByClientIds(current, outcome.removeIds),
        meta: null,
      }));
      synced += outcome.synced;
      if (outcome.partial) break; // 部分条目未被确认：保留它们，等待下次同步
    }
    return { synced, error: null };
  } catch (error) {
    return { synced, error };
  }
}

interface PassageBatchOutcome extends BatchOutcome {
  summaries: PassageSummary[];
}

/**
 * 同步一批句子/文章（规则同 syncWordBatch：整批被拒时逐条提交，丢弃仍被拒绝的条目）。
 * 20 篇长文章合在一起可能超过服务端 1 MiB 的请求体上限，逐条提交后即可正常同步。
 */
async function syncPassageBatch(
  serverUrl: string,
  token: string,
  batch: readonly PassageQueueItem[],
): Promise<PassageBatchOutcome> {
  const collect = (items: readonly PassageQueueItem[], response: PassageSyncResponse) => {
    const byId = new Map<string, PassageQueueItem>(items.map((item) => [item.clientId, item]));
    const done: PassageQueueItem[] = [];
    const summaries: PassageSummary[] = [];
    for (const result of response.items) {
      const queued = byId.get(result.clientId);
      if (!queued) continue;
      done.push(queued);
      summaries.push(passageSummaryFromSyncItem(result, queued.kind));
    }
    return { done, summaries };
  };
  const isConfirmed = (item: PassageQueueItem, response: PassageSyncResponse): boolean =>
    response.items.some((result) => result.clientId === item.clientId);
  try {
    const response = await api.syncPassages(serverUrl, token, batch);
    const { done, summaries } = collect(batch, response);
    if (done.length === 0) {
      throw new ApiError('BAD_RESPONSE', '服务端没有确认任何句子/文章，已保留本地队列', 200);
    }
    return {
      removeIds: done.map((item) => item.clientId),
      synced: done.length,
      partial: done.length < batch.length,
      summaries,
    };
  } catch (error) {
    if (!isRejectedItemError(error)) throw error;
    if (batch.length === 1) {
      warnDroppedItem('句子/文章', (batch[0].title || batch[0].segments[0]?.text) ?? '', error);
      return { removeIds: [batch[0].clientId], synced: 0, partial: false, summaries: [] };
    }
    const retry = await retryBatchItemByItem(
      batch,
      (item) => api.syncPassages(serverUrl, token, [item]),
      isConfirmed,
      (item, reason) => warnDroppedItem('句子/文章', (item.title || item.segments[0]?.text) ?? '', reason),
    );
    if (retry.error) throw retry.error;
    const accepted = retry.accepted.map(({ item }) => item);
    const { summaries } = collect(accepted, {
      accepted: accepted.length,
      duplicates: 0,
      items: retry.accepted.flatMap(({ response }) => response.items),
    });
    return {
      removeIds: [
        ...accepted.map((item) => item.clientId),
        ...retry.rejected.map((item) => item.clientId),
      ],
      synced: accepted.length,
      partial: false,
      summaries,
    };
  }
}

/**
 * 同步句子/整篇文章队列：每次取队首 ≤20 条 POST /passages/sync，并收集分析摘要。
 * 与单词队列一样，只发送当前账号（owner）或没有归属的条目。
 */
async function syncPassageQueue(
  serverUrl: string,
  token: string,
  owner: string,
): Promise<{ synced: number; summaries: PassageSummary[]; error: unknown }> {
  let synced = 0;
  const summaries: PassageSummary[] = [];
  try {
    for (let round = 0; round < 50; round += 1) {
      const owned = selectOwnedItems(await store.getPassageQueue(), owner);
      if (owned.length === 0) break;
      const batch = takePassageBatch(owned, PASSAGE_SYNC_BATCH_SIZE);
      const outcome = await syncPassageBatch(serverUrl, token, batch);
      await store.updatePassageQueue((current) => ({
        queue: removePassageByClientIds(current, outcome.removeIds),
        meta: null,
      }));
      synced += outcome.synced;
      summaries.push(...outcome.summaries);
      if (outcome.partial) break; // 部分条目未被确认：保留它们，等待下次同步
    }
    return { synced, summaries, error: null };
  } catch (error) {
    return { synced, summaries, error };
  }
}

/**
 * 立即同步两个队列（wordQueue 与 passageQueue）：
 * 1. 无 token → NEED_LOGIN（保留队列）；
 * 2. 单词：每次 ≤100 条 POST /wordbook/sync；句子/文章：每次 ≤20 条 POST /passages/sync；
 * 3. 200 按返回 items 的 clientId 出队，循环直到队列清空或服务端未全部确认；
 * 4. 401 → NEED_LOGIN 并保留队列；其他错误保留队列并记录 lastSync。
 * 单词同步失败（非 401）时仍会尝试句子/文章队列，避免一个队列阻塞另一个。
 */
async function syncNowInternal(): Promise<Result<SyncNowResult>> {
  const startedAt = nowIso();
  const settings = await store.getSettings();
  if (!isServerConfigured(settings.serverUrl)) {
    // 未配置真实服务端：保留本地队列，不发起网络请求。
    return fail('SERVER_NOT_CONFIGURED', '尚未配置服务器，内容已暂存在本地队列');
  }
  const auth = await store.getAuth();
  if (!auth?.token) {
    await store.setLastSync({ at: startedAt, ok: false, error: 'NEED_LOGIN' });
    return fail('NEED_LOGIN', '尚未登录，内容已保存在本地队列');
  }

  // 当前账号的归属键：队列中属于其他账号的条目不会被上传。
  const owner = ownerKey(settings.serverUrl, auth.userId);
  const wordResult = await syncWordQueue(settings.serverUrl, auth.token, owner);
  // 401 时句子/文章同步也必然失败，不再重复请求。
  const passageResult = isAuthError(wordResult.error)
    ? { synced: 0, summaries: [] as PassageSummary[], error: null }
    : await syncPassageQueue(settings.serverUrl, auth.token, owner);

  const error = wordResult.error ?? passageResult.error;
  if (error) {
    if (isAuthError(error)) {
      await store.setLastSync({ at: startedAt, ok: false, error: 'NEED_LOGIN' });
      return fail('NEED_LOGIN', '登录已失效，请重新登录');
    }
    if (error instanceof ApiError) {
      await store.setLastSync({ at: startedAt, ok: false, error: error.code });
      return fail(error.code, error.message);
    }
    await store.setLastSync({ at: startedAt, ok: false, error: 'NETWORK_ERROR' });
    return fail('NETWORK_ERROR', `同步失败：${errorMessage(error)}`);
  }

  const pendingWords = (await store.getQueue()).length;
  const pendingPassages = (await store.getPassageQueue()).length;
  await store.setLastSync({
    at: nowIso(),
    ok: true,
    synced: wordResult.synced + passageResult.synced,
    syncedWords: wordResult.synced,
    syncedPassages: passageResult.synced,
  });
  return ok({
    synced: wordResult.synced + passageResult.synced,
    pending: pendingWords + pendingPassages,
    syncedWords: wordResult.synced,
    syncedPassages: passageResult.synced,
    pendingWords,
    pendingPassages,
    passageSummaries: passageResult.summaries,
  });
}

/**
 * 保存整句/整篇文章（v0.3.0 起主要由自动保存触发）：
 * 1. 规范化 payload；auto=true 时使用确定性 clientId（auto- + sha256 前 40 位）；
 * 2. 写入 passageQueue（幂等 clientId + 内容去重）；
 * 3. 未配置服务端（空/默认占位）或未登录：只入队，不发起网络请求；
 * 4. 已配置且已登录：立即同步；200 时取回分析摘要；失败保留队列。
 */
async function handleSavePassage(
  input: SavePassageInput,
  fallbackSourceUrl?: string,
): Promise<Result<SavePassageResult>> {
  const normalized = normalizePassageInput(input, fallbackSourceUrl);
  if (!normalized.ok) return fail(normalized.error.code, normalized.error.message);

  // 保存时已登录：记录归属账号，切换账号/服务器后不再上传到其他账号。
  const [settings, auth] = await Promise.all([store.getSettings(), store.getAuth()]);
  const owner = queueOwner(settings.serverUrl, auth);
  let item: PassageQueueItem;
  if (input.auto) {
    try {
      item = await createAutoPassageQueueItem(normalized.value, { owner });
    } catch {
      // 极端情况下（无 crypto.subtle）退回随机 clientId，至少不丢内容。
      item = createPassageQueueItem(normalized.value, { owner });
    }
  } else {
    item = createPassageQueueItem(normalized.value, { owner });
  }
  const meta = await store.updatePassageQueue((queue) => {
    const result = enqueuePassage(queue, item);
    return {
      queue: result.queue,
      meta: { added: result.added, duplicate: result.duplicate, dropped: result.dropped },
    };
  });

  const configured = isServerConfigured(settings.serverUrl);
  let synced = false;
  let loginRequired = false;
  let analysis: PassageSummary | null = null;
  if (shouldSyncAutoSave(settings.serverUrl, Boolean(auth?.token))) {
    const sync = await syncNowInternal();
    if (sync.ok) {
      analysis =
        (sync.data.passageSummaries ?? []).find((summary) => summary.clientId === item.clientId) ??
        null;
    } else if (sync.error.code === 'NEED_LOGIN') {
      loginRequired = true;
    }
    const remaining = await store.getPassageQueue();
  synced = !remaining.some((entry) => entry.clientId === item.clientId && entry.owner === item.owner);
  } else if (configured && !auth?.token) {
    loginRequired = true;
  }

  const pending = (await store.getPassageQueue()).length;
  return ok({
    added: meta.added,
    duplicate: meta.duplicate,
    pending,
    synced,
    loginRequired,
    dropped: meta.dropped,
    serverConfigured: configured,
    analysis,
  });
}

/** 让 content script 收集当前页面已翻译的块（v0.3.0 起自动保存由 content 直接触发；此消息保留兼容/调试）。 */
async function handleCollectPassages(tabIdInput?: number): Promise<Result<PagePassagePayload>> {
  const tabId = await resolveTabId(tabIdInput);
  if (tabId === null) return fail('NO_TAB', '找不到当前标签页');
  return sendToContent<PagePassagePayload>(tabId, { type: 'collectPassages' });
}

// ---------------------------------------------------------------------------
// 登录 / 设置 / 状态
// ---------------------------------------------------------------------------

async function handleAuth(
  kind: 'login' | 'register',
  message: { username: string; password: string; serverUrl: string },
): Promise<Result<LoginResult | PendingRegistrationResult>> {
  const username = (message.username ?? '').trim();
  const password = message.password ?? '';
  const rawServerUrl = (message.serverUrl ?? '').trim();
  if (!isValidServerUrl(rawServerUrl)) {
    return fail('INVALID_SERVER_URL', '服务器地址无效，请以 http:// 或 https:// 开头');
  }
  const serverUrl = normalizeServerUrl(rawServerUrl);
  if (!/^[A-Za-z0-9_]{3,32}$/.test(username)) {
    return fail('INVALID_USERNAME', '用户名需为 3–32 位字母、数字或下划线');
  }
  if (password.length < 8 || password.length > 128) {
    return fail('INVALID_PASSWORD', '密码长度需为 8–128 位');
  }

  const previous = await store.getAuth();
  try {
    let response: AuthResponse;
    if (kind === 'login') {
      response = await api.login(serverUrl, username, password);
    } else {
      const registered = await api.register(serverUrl, username, password);
      if ('pending' in registered) {
        // 服务端注册模式为 approval：账号已创建，等待管理员审核，审核通过后才能登录。
        await store.saveSettings({ serverUrl });
        const pendingResult: PendingRegistrationResult = {
          loggedIn: false,
          pending: true,
          username: registered.user.username || username,
          userId: registered.user.id,
          serverUrl,
          message: '账号已创建，等待管理员审核，审核通过后即可登录',
        };
        return ok(pendingResult);
      }
      response = registered;
    }
    const effectiveUsername = response.user.username || username;
    await store.setAuth({
      token: response.token,
      username: effectiveUsername,
      userId: response.user.id,
      loginAt: nowIso(),
    });
    await store.saveSettings({ serverUrl });
    await ensureAlarm();

    const pendingWords = await store.getQueue();
    const pendingBefore = pendingWords.length;
    let warning: string | undefined;
    if (previous?.username && previous.username !== effectiveUsername && pendingBefore > 0) {
      // 待同步条目记录了归属账号：属于其他账号的条目保留在本地，不会同步到新账号。
      const foreign = pendingBefore - selectOwnedItems(pendingWords, ownerKey(serverUrl, response.user.id)).length;
      warning =
        foreign > 0
          ? `检测到账号切换，本地仍有 ${pendingBefore} 条待同步单词，其中 ${foreign} 条属于其他账号、已保留在本地（切回原账号后才会同步），其余将同步到新账号`
          : `检测到账号切换，本地仍有 ${pendingBefore} 条待同步单词，它们将同步到新账号`;
    }

    // 登录成功后立即尝试同步（不阻塞登录响应）。
    void syncNowInternal().catch(() => undefined);
    return ok({
      loggedIn: true,
      username: effectiveUsername,
      userId: response.user.id,
      serverUrl,
      ...(warning ? { warning } : {}),
    });
  } catch (error) {
    if (error instanceof ApiError) return fail(error.code, error.message);
    return fail('AUTH_FAILED', `请求失败：${errorMessage(error)}`);
  }
}

/**
 * 修改密码（v0.4.2）：POST /auth/change-password，需要当前 token。
 * 成功后服务端返回新 token（旧 token 立即失效），必须立即保存新的登录态；
 * 当前密码错误时服务端返回 400 INVALID_CURRENT_PASSWORD，这里原样返回 code 与 message。
 */
async function handleChangePassword(
  currentPasswordInput: string,
  newPasswordInput: string,
): Promise<Result<ChangePasswordResult>> {
  // 消息来自页面，运行时仍需校验类型。
  const currentPassword = typeof currentPasswordInput === 'string' ? currentPasswordInput : '';
  const newPassword = typeof newPasswordInput === 'string' ? newPasswordInput : '';
  if (newPassword.length < 8 || newPassword.length > 128) {
    return fail('INVALID_PASSWORD', '新密码长度需为 8–128 位');
  }
  const auth = await store.getAuth();
  if (!auth?.token) return fail('NEED_LOGIN', '请先登录后再修改密码');
  const settings = await store.getSettings();
  try {
    const response = await api.changePassword(settings.serverUrl, auth.token, currentPassword, newPassword);
    const username = response.user.username || auth.username;
    await store.setAuth({
      token: response.token,
      username,
      userId: response.user.id,
      loginAt: nowIso(),
    });
    return ok({ username });
  } catch (error) {
    if (error instanceof ApiError) return fail(error.code, error.message);
    return fail('AUTH_FAILED', `请求失败：${errorMessage(error)}`);
  }
}

async function handleSaveSettings(patch: Partial<Settings>): Promise<Result<Settings>> {
  if (typeof patch.serverUrl === 'string' && !isValidServerUrl(patch.serverUrl.trim())) {
    return fail('INVALID_SERVER_URL', '服务器地址无效，请以 http:// 或 https:// 开头');
  }
  if (
    typeof patch.syncIntervalMin === 'number' &&
    (!Number.isFinite(patch.syncIntervalMin) ||
      patch.syncIntervalMin < MIN_SYNC_INTERVAL_MIN ||
      patch.syncIntervalMin > MAX_SYNC_INTERVAL_MIN)
  ) {
    return fail(
      'INVALID_SYNC_INTERVAL',
      `同步间隔需在 ${MIN_SYNC_INTERVAL_MIN}–${MAX_SYNC_INTERVAL_MIN} 分钟之间`,
    );
  }
  const before = await store.getSettings();
  const next = await store.saveSettings(patch);
  // 服务器地址变更后，旧服务器的 token 不再有效：清除登录态（保留本地队列）。
  if (next.serverUrl !== before.serverUrl && (await store.getAuth())) {
    await store.clearAuth();
  }
  await ensureAlarm();
  return ok(next);
}

async function handleTestServer(serverUrlInput?: string): Promise<Result<TestServerResult>> {
  const settings = await store.getSettings();
  const raw = (serverUrlInput ?? settings.serverUrl).trim();
  if (!isValidServerUrl(raw)) {
    return fail('INVALID_SERVER_URL', '服务器地址无效，请以 http:// 或 https:// 开头');
  }
  try {
    const health = await api.healthz(normalizeServerUrl(raw), { timeoutMs: 8000 });
    return ok({
      status: health.status,
      ...(health.version ? { version: health.version } : {}),
      ...(health.time ? { time: health.time } : {}),
    });
  } catch (error) {
    if (error instanceof ApiError) return fail(error.code, error.message);
    return fail('NETWORK_ERROR', `无法连接服务器：${errorMessage(error)}`);
  }
}

async function handleGetStatus(): Promise<Result<StatusData>> {
  const [auth, settings, queue, passageQueue, lastSync] = await Promise.all([
    store.getAuth(),
    store.getSettings(),
    store.getQueue(),
    store.getPassageQueue(),
    store.getLastSync(),
  ]);
  const passageStats = passageQueueStats(passageQueue);
  return ok({
    loggedIn: Boolean(auth?.token),
    username: auth?.username ?? null,
    serverUrl: settings.serverUrl,
    pending: queue.length,
    pendingPassages: passageStats.total,
    pendingSentences: passageStats.sentences,
    pendingArticles: passageStats.articles,
    lastSync,
    settings,
  });
}

// ---------------------------------------------------------------------------
// 扩展更新（GitHub Releases + chrome.runtime.requestUpdateCheck）
// ---------------------------------------------------------------------------

let lastStoreUpdateCheck: StoreUpdateCheck | null = null;
let cachedRelease: ExtensionRelease | null = null;

/** 当前扩展版本：以 manifest 为唯一来源（manifest.json / package.json 由 CI 校验一致）。 */
function currentExtensionVersion(): string {
  try {
    return chrome.runtime.getManifest().version;
  } catch {
    return EXTENSION_VERSION;
  }
}

/**
 * 调用 chrome.runtime.requestUpdateCheck 并兜底所有异常。
 * 仅商店/CRX 安装有效；unpacked 扩展可能返回 no_update/throttled 或直接报错，
 * 失败不会抛出，调用方始终回退到 GitHub Releases 检查。
 */
async function requestStoreUpdateCheck(): Promise<StoreUpdateCheck> {
  try {
    return await runStoreUpdateCheck(() => chrome.runtime.requestUpdateCheck());
  } catch (error) {
    return { status: 'error', error: errorMessage(error) };
  }
}

/** 读取 onUpdateAvailable 记录的待更新版本；若已不高于当前版本则清理。 */
async function loadPendingUpdate(currentVersion: string): Promise<PendingUpdate | null> {
  const pending = await store.getPendingUpdate();
  if (!pending) return null;
  if (compareVersions(pending.version, currentVersion) <= 0) {
    await store.clearPendingUpdate();
    return null;
  }
  return pending;
}

async function handleCheckUpdate(): Promise<Result<UpdateCheckData>> {
  const currentVersion = currentExtensionVersion();
  const [storeCheck, pending] = await Promise.all([
    requestStoreUpdateCheck(),
    loadPendingUpdate(currentVersion),
  ]);
  lastStoreUpdateCheck = storeCheck;

  let release: ExtensionRelease | null = null;
  let githubError: string | null = null;
  try {
    release = await fetchLatestExtensionRelease();
    cachedRelease = release;
  } catch (error) {
    githubError = error instanceof UpdateCheckError ? error.message : errorMessage(error);
  }

  const data = buildUpdateCheckData({
    currentVersion,
    release,
    githubError,
    store: storeCheck,
    pendingUpdateVersion: pending?.version ?? null,
  });

  // GitHub 检查失败且商店/待更新也没有可用更新时，返回明确错误；
  // 否则返回已获得的信息（例如 GitHub 被限流但商店更新可用）。
  if (data.githubError && !data.hasUpdate) {
    return fail('UPDATE_CHECK_FAILED', `检查更新失败：${data.githubError}`);
  }
  return ok(data);
}

/** 先让消息响应返回，再重新加载扩展以应用商店更新。 */
function scheduleExtensionReload(): void {
  setTimeout(() => {
    try {
      chrome.runtime.reload();
    } catch (error) {
      console.warn('[雪英语] 重新加载扩展失败', error);
    }
  }, 80);
}

async function handleApplyUpdate(): Promise<Result<ApplyUpdateData>> {
  const currentVersion = currentExtensionVersion();
  const [storeCheck, pending] = await Promise.all([
    lastStoreUpdateCheck?.status === 'update_available'
      ? Promise.resolve(lastStoreUpdateCheck)
      : requestStoreUpdateCheck(),
    loadPendingUpdate(currentVersion),
  ]);
  lastStoreUpdateCheck = storeCheck;

  let release: ExtensionRelease | null = cachedRelease;
  let fetchError: string | null = null;
  if (!release || compareVersions(release.version, currentVersion) <= 0) {
    try {
      release = await fetchLatestExtensionRelease();
      cachedRelease = release;
    } catch (error) {
      fetchError = error instanceof UpdateCheckError ? error.message : errorMessage(error);
    }
  }

  const decision = decideUpdateAction({
    currentVersion,
    store: storeCheck,
    pendingUpdateVersion: pending?.version ?? null,
    release,
  });

  if (decision.action === 'reload') {
    scheduleExtensionReload();
    return ok({ action: 'reload', version: decision.version });
  }

  if (decision.action === 'open_url') {
    try {
      await chrome.tabs.create({ url: decision.url });
    } catch (error) {
      return fail('OPEN_URL_FAILED', `无法打开更新页面：${errorMessage(error)}`);
    }
    return ok({ action: 'open_url', url: decision.url, version: decision.version });
  }

  return fail(
    'NO_UPDATE',
    fetchError ? `无法获取更新地址：${fetchError}` : '当前没有可用的更新（可能已是最新版本）',
  );
}

// ---------------------------------------------------------------------------
// 消息路由
// ---------------------------------------------------------------------------

async function handleBackgroundMessage(
  message: Message,
  sender: chrome.runtime.MessageSender,
): Promise<Result<unknown>> {
  switch (message.type) {
    case 'translate': {
      const tabId = sender.tab?.id ?? (await resolveTabId());
      return handleTranslate(message, tabId);
    }
    case 'translatePage': {
      const tabId = await resolveTabId(message.tabId);
      if (tabId === null) return fail('NO_TAB', '找不到当前标签页');
      return sendToContent<TranslatePagePayload>(tabId, {
        type: 'translatePage',
        force: Boolean(message.force),
        display: message.display,
      });
    }
    case 'pageState': {
      const tabId = await resolveTabId(message.tabId);
      if (tabId === null) return fail('NO_TAB', '找不到当前标签页');
      return sendToContent<PageState>(tabId, { type: 'pageState' });
    }
    case 'stopPage': {
      const tabId = await resolveTabId(message.tabId);
      if (tabId === null) return fail('NO_TAB', '找不到当前标签页');
      return sendToContent<{ stopped: boolean }>(tabId, { type: 'stopPage' });
    }
    case 'restorePage': {
      const tabId = await resolveTabId(message.tabId);
      if (tabId === null) return fail('NO_TAB', '找不到当前标签页');
      return sendToContent<{ restored: boolean }>(tabId, { type: 'restorePage' });
    }
    case 'saveWord':
      return handleSaveWord(message, sender.tab?.url);
    case 'syncNow':
      return syncNowInternal();
    case 'getStatus':
      return handleGetStatus();
    case 'login':
      return handleAuth('login', message);
    case 'register':
      return handleAuth('register', message);
    case 'changePassword':
      return handleChangePassword(message.currentPassword, message.newPassword);
    case 'logout': {
      await store.clearAuth();
      return ok({ loggedIn: false });
    }
    case 'testServer':
      return handleTestServer(message.serverUrl);
    case 'getSettings':
      return ok(await store.getSettings());
    case 'saveSettings':
      return handleSaveSettings(message.settings ?? {});
    case 'checkUpdate':
      return handleCheckUpdate();
    case 'applyUpdate':
      return handleApplyUpdate();
    case 'savePassage':
      return handleSavePassage(message, sender.tab?.url);
    case 'collectPassages':
      return handleCollectPassages(message.tabId);
    default:
      return fail('UNKNOWN_MESSAGE', `未知消息类型：${String((message as { type?: unknown }).type ?? '')}`);
  }
}

chrome.runtime.onMessage.addListener((rawMessage: unknown, sender, sendResponse) => {
  const message = rawMessage as Message;
  if (!message || typeof message !== 'object') return false;

  // content script 广播的整页翻译进度：补充 tabId 后转发给 popup/options。
  if (message.type === 'pageProgress') {
    const tabId = sender.tab?.id;
    if (typeof tabId === 'number') {
      const progress: PageProgress = { ...message, tabId };
      broadcast(progress);
    }
    return false;
  }

  if (!isBackgroundMessage(message)) return false;

  handleBackgroundMessage(message, sender)
    .then((response) => sendResponse(response))
    .catch((error) => sendResponse(fail('INTERNAL', `后台处理失败：${errorMessage(error)}`)));
  return true;
});

// ---------------------------------------------------------------------------
// 右键菜单
// ---------------------------------------------------------------------------

function removeAllMenus(): Promise<void> {
  return new Promise((resolve) => {
    try {
      chrome.contextMenus.removeAll(() => resolve());
    } catch {
      resolve();
    }
  });
}

let menuSetup: Promise<void> = Promise.resolve();

function setupMenus(): Promise<void> {
  const run = menuSetup.then(async () => {
    await removeAllMenus();
    chrome.contextMenus.create({
      id: MENU_IDS.translateSelection,
      title: '雪英语：翻译选中文本',
      contexts: ['selection'],
    });
    chrome.contextMenus.create({
      id: MENU_IDS.saveSelection,
      title: '雪英语：添加到单词本',
      contexts: ['selection'],
    });
    chrome.contextMenus.create({
      id: MENU_IDS.translatePage,
      title: '雪英语：翻译整页',
      contexts: ['page'],
    });
  }).catch((error) => {
    console.warn('[雪英语] 创建右键菜单失败', error);
  });
  menuSetup = run.catch(() => undefined);
  return run;
}

async function handleMenuClick(
  info: chrome.contextMenus.OnClickData,
  tab?: chrome.tabs.Tab,
): Promise<void> {
  const tabId = typeof tab?.id === 'number' ? tab.id : null;
  if (tabId === null) return;
  const menuId = String(info.menuItemId);

  if (menuId === MENU_IDS.translateSelection) {
    const text = (info.selectionText ?? '').replace(/\s+/g, ' ').trim();
    if (!text) return;
    await sendToContent<TranslateSelectionPayload>(tabId, {
      type: 'translateSelection',
      text,
      fromMenu: true,
    });
    return;
  }

  if (menuId === MENU_IDS.saveSelection) {
    const text = (info.selectionText ?? '').replace(/\s+/g, ' ').trim().slice(0, 200);
    if (!text) return;
    const settings = await store.getSettings();
    const translation = await handleTranslate(
      { text, from: 'auto', to: settings.targetLang, provider: settings.provider },
      tabId,
    );
    const translationText = translation.ok ? translation.data.text : '';
    const saved = await handleSaveWord(
      {
        word: text,
        translation: translationText,
        context: text,
        sourceUrl: info.pageUrl ?? tab?.url,
      },
      tab?.url,
    );
    let toast: string;
    if (!saved.ok) {
      toast = `添加失败：${saved.error.message}`;
    } else if (saved.data.synced) {
      toast = '已添加到单词本并同步';
    } else if (saved.data.loginRequired) {
      toast = translationText
        ? '已暂存到本地队列，登录后自动同步'
        : '已暂存到本地队列（未获取到译文），登录后自动同步';
    } else {
      toast = translationText ? '已添加到单词本，等待同步' : '已添加到单词本（未获取到译文）';
    }
    await sendToContent<{ shown: boolean }>(tabId, { type: 'showToast', message: toast });
    return;
  }

  if (menuId === MENU_IDS.translatePage) {
    await sendToContent<TranslatePagePayload>(tabId, { type: 'translatePage', force: false });
  }
}

chrome.contextMenus.onClicked.addListener((info, tab) => {
  void handleMenuClick(info, tab).catch((error) => {
    console.warn('[雪英语] 处理右键菜单失败', error);
  });
});

// ---------------------------------------------------------------------------
// 定时同步
// ---------------------------------------------------------------------------

async function ensureAlarm(): Promise<void> {
  const settings = await store.getSettings();
  const period = Math.max(
    MIN_SYNC_INTERVAL_MIN,
    Math.min(MAX_SYNC_INTERVAL_MIN, Math.round(settings.syncIntervalMin)),
  );
  const existing = await chrome.alarms.get(SYNC_ALARM_NAME);
  if (existing && existing.periodInMinutes === period) return;
  await chrome.alarms.create(SYNC_ALARM_NAME, { periodInMinutes: period });
}

chrome.alarms.onAlarm.addListener((alarm) => {
  if (alarm.name === SYNC_ALARM_NAME) {
    void syncNowInternal().catch(() => undefined);
  }
});

// ---------------------------------------------------------------------------
// 生命周期
// ---------------------------------------------------------------------------

chrome.runtime.onInstalled.addListener(() => {
  void setupMenus();
  void ensureAlarm();
  void store.cleanupLegacyTranslateCache().catch(() => undefined);
  void loadPendingUpdate(currentExtensionVersion()).catch(() => undefined);
});

chrome.runtime.onStartup.addListener(() => {
  void setupMenus();
  void ensureAlarm();
  void syncNowInternal().catch(() => undefined);
  void store.cleanupLegacyTranslateCache().catch(() => undefined);
  void loadPendingUpdate(currentExtensionVersion()).catch(() => undefined);
});

// 商店安装的扩展在后台下载好更新后触发：记录待更新版本，供 popup/options 的“更新”按钮使用。
chrome.runtime.onUpdateAvailable.addListener((details) => {
  const version = typeof details?.version === 'string' ? details.version.trim() : '';
  if (!version) return;
  lastStoreUpdateCheck = { status: 'update_available', version };
  void store
    .setPendingUpdate({ version, at: nowIso() })
    .catch((error) => console.warn('[雪英语] 记录待更新版本失败', error));
});
