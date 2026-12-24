import {
  DEFAULT_SETTINGS,
  MAX_PASSAGE_QUEUE_SIZE,
  MAX_QUEUE_SIZE,
  MAX_SYNC_INTERVAL_MIN,
  MIN_SYNC_INTERVAL_MIN,
  PAGE_DISPLAYS,
  PROVIDER_SETTINGS,
  STORAGE_KEYS,
  TARGET_LANGS,
  TRANSLATE_CACHE_VERSION,
  isValidServerUrl,
  normalizeServerUrl,
} from './constants';
import { createMemoryCache } from './translate';
import type {
  AuthState,
  LastSync,
  PassageKind,
  PassageQueueItem,
  PassageSegment,
  PendingUpdate,
  ProviderSetting,
  QueueItem,
  Settings,
  TargetLang,
  TranslateCache,
} from './types';

/**
 * chrome.storage.local 封装。
 *
 * 所有 chrome API 都只在函数内部调用，不在模块加载时访问，
 * 这样测试环境 import 本模块不会因为缺少 chrome 而崩溃。
 * 队列与缓存的读改写通过 Promise 链串行化，避免并发丢失更新。
 */

async function readKey<T>(key: string): Promise<T | undefined> {
  const stored = (await chrome.storage.local.get(key)) as Record<string, unknown>;
  return stored[key] as T | undefined;
}

async function writeKey(key: string, value: unknown): Promise<void> {
  await chrome.storage.local.set({ [key]: value });
}

// ---------------------------------------------------------------------------
// settings
// ---------------------------------------------------------------------------

/** 把任意输入整理成合法 Settings，非法字段回退默认值。 */
export function sanitizeSettings(raw: unknown): Settings {
  const input = (raw && typeof raw === 'object' ? raw : {}) as Partial<Settings>;
  const settings: Settings = { ...DEFAULT_SETTINGS };
  if (typeof input.serverUrl === 'string' && input.serverUrl.trim()) {
    const normalized = normalizeServerUrl(input.serverUrl);
    if (isValidServerUrl(normalized)) settings.serverUrl = normalized;
  }
  if (typeof input.targetLang === 'string' && (TARGET_LANGS as readonly string[]).includes(input.targetLang)) {
    settings.targetLang = input.targetLang as TargetLang;
  }
  if (typeof input.provider === 'string' && (PROVIDER_SETTINGS as readonly string[]).includes(input.provider)) {
    settings.provider = input.provider as ProviderSetting;
  }
  if (input.bilingualStyle === 'below' || input.bilingualStyle === 'inline') {
    settings.bilingualStyle = input.bilingualStyle;
  }
  if (
    typeof input.pageDisplay === 'string' &&
    (PAGE_DISPLAYS as readonly string[]).includes(input.pageDisplay)
  ) {
    settings.pageDisplay = input.pageDisplay as Settings['pageDisplay'];
  }
  if (typeof input.selectionButton === 'boolean') settings.selectionButton = input.selectionButton;
  if (typeof input.syncIntervalMin === 'number' && Number.isFinite(input.syncIntervalMin)) {
    settings.syncIntervalMin = Math.min(
      MAX_SYNC_INTERVAL_MIN,
      Math.max(MIN_SYNC_INTERVAL_MIN, Math.round(input.syncIntervalMin)),
    );
  }
  return settings;
}

export async function getSettings(): Promise<Settings> {
  const stored = await readKey<unknown>(STORAGE_KEYS.settings);
  return sanitizeSettings(stored);
}

export async function saveSettings(patch: Partial<Settings>): Promise<Settings> {
  const current = await getSettings();
  const next = sanitizeSettings({ ...current, ...patch });
  await writeKey(STORAGE_KEYS.settings, next);
  return next;
}

// ---------------------------------------------------------------------------
// auth
// ---------------------------------------------------------------------------

export async function getAuth(): Promise<AuthState | null> {
  const raw = await readKey<Partial<AuthState> | undefined>(STORAGE_KEYS.auth);
  if (!raw || typeof raw.token !== 'string' || !raw.token) return null;
  return {
    token: raw.token,
    username: typeof raw.username === 'string' ? raw.username : '',
    userId: typeof raw.userId === 'number' ? raw.userId : 0,
    loginAt: typeof raw.loginAt === 'string' ? raw.loginAt : '',
  };
}

export async function setAuth(auth: AuthState): Promise<void> {
  await writeKey(STORAGE_KEYS.auth, auth);
}

export async function clearAuth(): Promise<void> {
  await chrome.storage.local.remove(STORAGE_KEYS.auth);
}

// ---------------------------------------------------------------------------
// wordQueue
// ---------------------------------------------------------------------------

function isQueueItemLike(value: unknown): value is Partial<QueueItem> {
  if (!value || typeof value !== 'object') return false;
  const item = value as Partial<QueueItem>;
  return typeof item.clientId === 'string' && typeof item.word === 'string';
}

export async function getQueue(): Promise<QueueItem[]> {
  const raw = await readKey<unknown>(STORAGE_KEYS.wordQueue);
  if (!Array.isArray(raw)) return [];
  const items: QueueItem[] = [];
  for (const entry of raw) {
    if (!isQueueItemLike(entry)) continue;
    items.push({
      clientId: entry.clientId as string,
      word: entry.word as string,
      translation: typeof entry.translation === 'string' ? entry.translation : '',
      source: 'extension',
      capturedAt: typeof entry.capturedAt === 'string' ? entry.capturedAt : new Date(0).toISOString(),
      ...(typeof entry.phonetic === 'string' && entry.phonetic ? { phonetic: entry.phonetic } : {}),
      ...(typeof entry.context === 'string' && entry.context ? { context: entry.context } : {}),
      ...(typeof entry.sourceUrl === 'string' && entry.sourceUrl ? { sourceUrl: entry.sourceUrl } : {}),
      ...(typeof entry.owner === 'string' && entry.owner ? { owner: entry.owner } : {}),
    });
  }
  return items;
}

export async function setQueue(queue: readonly QueueItem[]): Promise<void> {
  await writeKey(STORAGE_KEYS.wordQueue, queue.slice(-MAX_QUEUE_SIZE));
}

let queueLock: Promise<unknown> = Promise.resolve();

/**
 * 串行化的队列读改写。mutator 返回新队列与任意元信息。
 * 队列超过上限时只保留最新的 MAX_QUEUE_SIZE 条。
 */
export async function updateQueue<T>(
  mutator: (queue: QueueItem[]) => { queue: QueueItem[]; meta: T },
): Promise<T> {
  const run = queueLock.then(async () => {
    const current = await getQueue();
    const { queue, meta } = mutator(current);
    await setQueue(queue);
    return meta;
  });
  queueLock = run.catch(() => undefined);
  return run;
}

// ---------------------------------------------------------------------------
// passageQueue（句子/整篇文章离线队列）
// ---------------------------------------------------------------------------

function isPassageKind(value: unknown): value is PassageKind {
  return value === 'sentence' || value === 'article';
}

function normalizeStoredPassage(value: unknown): PassageQueueItem | null {
  if (!value || typeof value !== 'object') return null;
  const raw = value as Partial<PassageQueueItem>;
  if (typeof raw.clientId !== 'string' || !raw.clientId) return null;
  if (!isPassageKind(raw.kind)) return null;

  const rawSegments = Array.isArray(raw.segments) ? raw.segments : [];
  const segments: PassageSegment[] = [];
  for (const entry of rawSegments) {
    if (!entry || typeof entry !== 'object') continue;
    const text = (entry as { text?: unknown }).text;
    const translation = (entry as { translation?: unknown }).translation;
    if (typeof text !== 'string' || !text.trim()) continue;
    segments.push({
      text: text.trim(),
      translation: typeof translation === 'string' ? translation.trim() : '',
    });
  }
  if (segments.length === 0) return null;

  return {
    clientId: raw.clientId,
    kind: raw.kind,
    title: typeof raw.title === 'string' ? raw.title : '',
    sourceUrl: typeof raw.sourceUrl === 'string' ? raw.sourceUrl : '',
    segments,
    collectWords: raw.collectWords !== false,
    capturedAt: typeof raw.capturedAt === 'string' ? raw.capturedAt : new Date(0).toISOString(),
    // 归属账号只保存在本地；读取时必须保留，否则保存时记录的 owner 会在下一次读取后丢失。
    ...(typeof raw.owner === 'string' && raw.owner ? { owner: raw.owner } : {}),
  };
}

export async function getPassageQueue(): Promise<PassageQueueItem[]> {
  const raw = await readKey<unknown>(STORAGE_KEYS.passageQueue);
  if (!Array.isArray(raw)) return [];
  const items: PassageQueueItem[] = [];
  for (const entry of raw) {
    const normalized = normalizeStoredPassage(entry);
    if (normalized) items.push(normalized);
  }
  return items;
}

export async function setPassageQueue(queue: readonly PassageQueueItem[]): Promise<void> {
  await writeKey(STORAGE_KEYS.passageQueue, queue.slice(-MAX_PASSAGE_QUEUE_SIZE));
}

let passageQueueLock: Promise<unknown> = Promise.resolve();

/** 串行化的 passageQueue 读改写（避免并发保存/同步丢失更新）。 */
export async function updatePassageQueue<T>(
  mutator: (queue: PassageQueueItem[]) => { queue: PassageQueueItem[]; meta: T },
): Promise<T> {
  const run = passageQueueLock.then(async () => {
    const current = await getPassageQueue();
    const { queue, meta } = mutator(current);
    await setPassageQueue(queue);
    return meta;
  });
  passageQueueLock = run.catch(() => undefined);
  return run;
}

// ---------------------------------------------------------------------------
// translateCache
// ---------------------------------------------------------------------------

export async function getTranslateCache(): Promise<TranslateCache> {
  const raw = await readKey<unknown>(STORAGE_KEYS.translateCache);
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return {};
  const cache: TranslateCache = {};
  const prefix = `${TRANSLATE_CACHE_VERSION}\u0000`;
  for (const [key, entry] of Object.entries(raw as Record<string, unknown>)) {
    // 旧版本缓存键（v1-v4）不再命中，等待 cleanupLegacyTranslateCache / 下次写入时清理。
    if (!key.startsWith(prefix)) continue;
    if (!entry || typeof entry !== 'object') continue;
    const { t, ts } = entry as { t?: unknown; ts?: unknown };
    if (typeof t === 'string' && typeof ts === 'number' && Number.isFinite(ts)) {
      cache[key] = { t, ts };
    }
  }
  return cache;
}

export async function setTranslateCache(cache: TranslateCache): Promise<void> {
  await writeKey(STORAGE_KEYS.translateCache, cache);
}

let cacheLock: Promise<unknown> = Promise.resolve();

/** 把单条译文合并进缓存（重新读取 + 裁剪，避免并发覆盖）。 */
export async function mergeTranslateCacheEntry(key: string, value: string): Promise<void> {
  const run = cacheLock.then(async () => {
    const cache = await getTranslateCache();
    const accessor = createMemoryCache(cache);
    accessor.set(key, value);
    await setTranslateCache(accessor.snapshot());
  });
  cacheLock = run.catch(() => undefined);
  await run;
}

/** 清理旧版本（v1-v4）的翻译缓存条目；扩展升级/启动时调用。 */
export async function cleanupLegacyTranslateCache(): Promise<void> {
  const run = cacheLock.then(async () => {
    const raw = await readKey<unknown>(STORAGE_KEYS.translateCache);
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return;
    const cleaned: TranslateCache = {};
    const prefix = `${TRANSLATE_CACHE_VERSION}\u0000`;
    for (const [key, entry] of Object.entries(raw as Record<string, unknown>)) {
      if (!key.startsWith(prefix)) continue;
      if (!entry || typeof entry !== 'object') continue;
      const { t, ts } = entry as { t?: unknown; ts?: unknown };
      if (typeof t === 'string' && typeof ts === 'number' && Number.isFinite(ts)) {
        cleaned[key] = { t, ts };
      }
    }
    if (Object.keys(cleaned).length !== Object.keys(raw).length) {
      await setTranslateCache(cleaned);
    }
  });
  cacheLock = run.catch(() => undefined);
  await run;
}

// ---------------------------------------------------------------------------
// lastSync
// ---------------------------------------------------------------------------

export async function getLastSync(): Promise<LastSync | null> {
  const raw = await readKey<Partial<LastSync> | undefined>(STORAGE_KEYS.lastSync);
  if (!raw || typeof raw.at !== 'string') return null;
  return {
    at: raw.at,
    ok: Boolean(raw.ok),
    ...(typeof raw.error === 'string' ? { error: raw.error } : {}),
    ...(typeof raw.synced === 'number' ? { synced: raw.synced } : {}),
    ...(typeof raw.syncedWords === 'number' ? { syncedWords: raw.syncedWords } : {}),
    ...(typeof raw.syncedPassages === 'number' ? { syncedPassages: raw.syncedPassages } : {}),
  };
}

export async function setLastSync(lastSync: LastSync): Promise<void> {
  await writeKey(STORAGE_KEYS.lastSync, lastSync);
}

// ---------------------------------------------------------------------------
// pendingUpdate（chrome.runtime.onUpdateAvailable 记录的待更新版本）
// ---------------------------------------------------------------------------

export async function getPendingUpdate(): Promise<PendingUpdate | null> {
  const raw = await readKey<Partial<PendingUpdate> | undefined>(STORAGE_KEYS.pendingUpdate);
  if (!raw || typeof raw.version !== 'string' || !raw.version.trim()) return null;
  return {
    version: raw.version.trim(),
    at: typeof raw.at === 'string' ? raw.at : '',
  };
}

export async function setPendingUpdate(pending: PendingUpdate): Promise<void> {
  await writeKey(STORAGE_KEYS.pendingUpdate, pending);
}

export async function clearPendingUpdate(): Promise<void> {
  await chrome.storage.local.remove(STORAGE_KEYS.pendingUpdate);
}
