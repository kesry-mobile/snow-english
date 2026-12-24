import {
  PASSAGE_SYNC_BATCH_SIZE,
  SERVER_REQUEST_TIMEOUT_MS,
  normalizeServerUrl,
} from './constants';
import type {
  AuthResponse,
  FetchLike,
  HealthResponse,
  PassageAnalysisSentence,
  PassageGrammarHit,
  PassageKind,
  PassageQueueItem,
  PassageSyncResponse,
  PassageSyncResponseItem,
  QueueItem,
  RegisterResponse,
  SyncResponse,
  SyncResponseItem,
  UserInfo,
} from './types';

/**
 * 雪英语服务端 API 客户端（v1）。
 *
 * - 请求仅发往用户配置的 serverUrl；
 * - 统一把 HTTP 错误 / 网络错误转成 ApiError，401 由调用方处理为“需要重新登录”；
 * - 支持注入 fetch 与超时，便于单元测试，不依赖真实网络。
 */

export class ApiError extends Error {
  readonly code: string;
  readonly status: number;
  /** 响应体是否为服务端统一的错误结构 {"error":{"code","message"}}（代理 / WAF 返回的错误页没有）。 */
  readonly fromServer: boolean;

  constructor(code: string, message: string, status = 0, fromServer = false) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.status = status;
    this.fromServer = fromServer;
  }
}

export interface RequestOptions {
  fetchImpl?: FetchLike;
  timeoutMs?: number;
  signal?: AbortSignal;
}

const STATUS_CODES: Record<number, string> = {
  400: 'BAD_REQUEST',
  401: 'UNAUTHORIZED',
  403: 'FORBIDDEN',
  404: 'NOT_FOUND',
  409: 'CONFLICT',
  429: 'RATE_LIMITED',
  500: 'INTERNAL',
};

const STATUS_MESSAGES: Record<number, string> = {
  400: '请求参数有误',
  401: '需要登录或登录已失效',
  403: '没有权限',
  404: '资源不存在',
  409: '资源冲突',
  429: '请求过于频繁，请稍后再试',
  500: '服务器内部错误',
};

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

/** 服务端根地址 + /api/v1。 */
export function apiBase(serverUrl: string): string {
  return `${normalizeServerUrl(serverUrl)}/api/v1`;
}

function jsonInit(body: unknown, token?: string): RequestInit {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' };
  if (token) headers.Authorization = `Bearer ${token}`;
  return { method: 'POST', headers, body: JSON.stringify(body) };
}

/**
 * 同步请求只携带服务端协议中的字段：队列项上用于区分账号归属的 owner 只保存在本地，不上传。
 */
function withoutOwner<T extends { owner?: string }>(items: readonly T[]): Array<Omit<T, 'owner'>> {
  return items.map(({ owner: _owner, ...rest }) => rest);
}

async function request<T>(url: string, init: RequestInit, options: RequestOptions = {}): Promise<T> {
  const fetchImpl: FetchLike = options.fetchImpl ?? ((input, initArg) => fetch(input, initArg));
  const timeoutMs = options.timeoutMs ?? SERVER_REQUEST_TIMEOUT_MS;
  const controller = new AbortController();
  let timedOut = false;
  const timer = setTimeout(() => {
    timedOut = true;
    controller.abort();
  }, timeoutMs);
  const external = options.signal;
  const onExternalAbort = (): void => controller.abort();
  if (external) {
    if (external.aborted) controller.abort();
    else external.addEventListener('abort', onExternalAbort, { once: true });
  }

  let response: Response | undefined;
  let text = '';
  try {
    response = await fetchImpl(url, { ...init, signal: controller.signal });
    text = await response.text();
  } catch (error) {
    if (external?.aborted) throw new ApiError('ABORTED', '请求已取消');
    if (timedOut) throw new ApiError('TIMEOUT', '请求超时，请检查网络或服务器地址');
    if (response) throw new ApiError('BAD_RESPONSE', `响应读取失败：${errorMessage(error)}`, response.status);
    throw new ApiError('NETWORK_ERROR', `网络请求失败：${errorMessage(error)}`);
  } finally {
    clearTimeout(timer);
    external?.removeEventListener('abort', onExternalAbort);
  }
  if (!response) throw new ApiError('NETWORK_ERROR', '网络请求失败：没有响应');

  let body: unknown = null;
  if (text) {
    try {
      body = JSON.parse(text);
    } catch {
      body = null;
    }
  }

  if (!response.ok) {
    const detail = (body as { error?: { code?: unknown; message?: unknown } } | null)?.error;
    const code =
      typeof detail?.code === 'string' && detail.code
        ? detail.code
        : (STATUS_CODES[response.status] ?? `HTTP_${response.status}`);
    const message =
      typeof detail?.message === 'string' && detail.message
        ? detail.message
        : (STATUS_MESSAGES[response.status] ?? `请求失败（HTTP ${response.status}）`);
    throw new ApiError(code, message, response.status, typeof detail?.code === 'string' && Boolean(detail.code));
  }

  return body as T;
}

function ensureAuthResponse(data: unknown): AuthResponse {
  const parsed = data as Partial<AuthResponse> | null;
  if (
    !parsed ||
    typeof parsed !== 'object' ||
    typeof parsed.token !== 'string' ||
    !parsed.token ||
    !parsed.user ||
    typeof parsed.user.id !== 'number' ||
    typeof parsed.user.username !== 'string'
  ) {
    throw new ApiError('BAD_RESPONSE', '服务端响应格式异常', 200);
  }
  return parsed as AuthResponse;
}

function parseUser(value: unknown): UserInfo | null {
  const user = value as Partial<UserInfo> | null | undefined;
  if (!user || typeof user !== 'object' || typeof user.id !== 'number' || typeof user.username !== 'string') {
    return null;
  }
  return user as UserInfo;
}

/**
 * 注册响应：注册模式为 approval 时服务端返回 { pending: true, user }（账号待审核、
 * 没有 token），这不是错误；其余情况必须带 token。
 */
function parseRegisterResponse(data: unknown): RegisterResponse {
  const parsed = data as Partial<AuthResponse> & { pending?: unknown } | null;
  const user = parsed && typeof parsed === 'object' ? parseUser(parsed.user) : null;
  if (parsed && typeof parsed === 'object' && parsed.pending === true && user) {
    return { pending: true, user };
  }
  return ensureAuthResponse(data);
}

export async function login(
  serverUrl: string,
  username: string,
  password: string,
  options: RequestOptions = {},
): Promise<AuthResponse> {
  const data = await request<AuthResponse>(
    `${apiBase(serverUrl)}/auth/login`,
    jsonInit({ username, password }),
    options,
  );
  return ensureAuthResponse(data);
}

export async function register(
  serverUrl: string,
  username: string,
  password: string,
  options: RequestOptions = {},
): Promise<RegisterResponse> {
  const data = await request<AuthResponse>(
    `${apiBase(serverUrl)}/auth/register`,
    jsonInit({ username, password }),
    options,
  );
  return parseRegisterResponse(data);
}

/**
 * 修改密码：POST /auth/change-password（需要当前 token）。
 * 成功时服务端返回新 token（旧 token 立即失效），调用方必须保存新 token；
 * 当前密码不正确时服务端返回 400 + INVALID_CURRENT_PASSWORD（不是 401），
 * 这里统一转成带该 code/message 的 ApiError。
 */
export async function changePassword(
  serverUrl: string,
  token: string,
  currentPassword: string,
  newPassword: string,
  options: RequestOptions = {},
): Promise<AuthResponse> {
  const data = await request<AuthResponse>(
    `${apiBase(serverUrl)}/auth/change-password`,
    jsonInit({ currentPassword, newPassword }, token),
    options,
  );
  return ensureAuthResponse(data);
}

/** 同步单词本（单次最多 100 条由调用方保证；服务端返回 items 用于出队）。 */
export async function syncWordbook(
  serverUrl: string,
  token: string,
  items: readonly QueueItem[],
  options: RequestOptions = {},
): Promise<SyncResponse> {
  if (items.length === 0) return { accepted: 0, duplicates: 0, items: [] };
  const data = await request<SyncResponse>(
    `${apiBase(serverUrl)}/wordbook/sync`,
    jsonInit({ items: withoutOwner(items) }, token),
    options,
  );
  const parsed = data as Partial<SyncResponse> | null;
  if (!parsed || typeof parsed !== 'object' || !Array.isArray(parsed.items)) {
    throw new ApiError('BAD_RESPONSE', '服务端同步响应格式异常', 200);
  }
  const responseItems: SyncResponseItem[] = [];
  for (const item of parsed.items) {
    if (item && typeof item.clientId === 'string') {
      responseItems.push({
        clientId: item.clientId,
        id: typeof item.id === 'number' ? item.id : 0,
        status: typeof item.status === 'string' ? item.status : '',
      });
    }
  }
  return {
    accepted: typeof parsed.accepted === 'number' ? parsed.accepted : 0,
    duplicates: typeof parsed.duplicates === 'number' ? parsed.duplicates : 0,
    items: responseItems,
  };
}

// ---------------------------------------------------------------------------
// 句子 / 整篇文章同步（v0.2.0）
// ---------------------------------------------------------------------------

function asString(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

function asNumber(value: unknown): number {
  return typeof value === 'number' && Number.isFinite(value) ? value : 0;
}

function asPassageKind(value: unknown): PassageKind | undefined {
  return value === 'sentence' || value === 'article' ? value : undefined;
}

/** 解析 POST /passages/sync 响应；格式非法时抛 ApiError(BAD_RESPONSE)。 */
export function parsePassageSyncResponse(data: unknown): PassageSyncResponse {
  const parsed = data as { items?: unknown; accepted?: unknown; duplicates?: unknown } | null;
  if (!parsed || typeof parsed !== 'object' || !Array.isArray(parsed.items)) {
    throw new ApiError('BAD_RESPONSE', '服务端句子分析响应格式异常', 200);
  }

  const items: PassageSyncResponseItem[] = [];
  for (const raw of parsed.items as unknown[]) {
    if (!raw || typeof raw !== 'object') continue;
    const item = raw as Record<string, unknown>;
    if (typeof item.clientId !== 'string' || !item.clientId) continue;

    const sentencesRaw = Array.isArray(item.sentences) ? item.sentences : [];
    const sentences: PassageAnalysisSentence[] = [];
    for (const sentenceRaw of sentencesRaw) {
      if (!sentenceRaw || typeof sentenceRaw !== 'object') continue;
      const sentence = sentenceRaw as Record<string, unknown>;
      const grammarRaw = Array.isArray(sentence.grammar) ? sentence.grammar : [];
      const grammar: PassageGrammarHit[] = [];
      for (const hitRaw of grammarRaw) {
        if (!hitRaw || typeof hitRaw !== 'object') continue;
        const hit = hitRaw as Record<string, unknown>;
        grammar.push({
          code: asString(hit.code),
          label: asString(hit.label),
          explanation: asString(hit.explanation),
          evidence: asString(hit.evidence),
        });
      }
      const words = Array.isArray(sentence.words)
        ? sentence.words.filter((word): word is string => typeof word === 'string')
        : [];
      const matchedWordIds = Array.isArray(sentence.matchedWordIds)
        ? sentence.matchedWordIds.filter((id): id is number => typeof id === 'number')
        : [];
      sentences.push({
        id: asNumber(sentence.id),
        text: asString(sentence.text),
        translation: asString(sentence.translation),
        grammar,
        words,
        matchedWordIds,
      });
    }

    const kind = asPassageKind(item.kind);
    items.push({
      clientId: item.clientId,
      id: asNumber(item.id),
      status: asString(item.status),
      ...(kind ? { kind } : {}),
      sentenceCount: asNumber(item.sentenceCount),
      wordCount: asNumber(item.wordCount),
      grammarCount: asNumber(item.grammarCount),
      collectedWords: asNumber(item.collectedWords),
      sentences,
    });
  }

  return {
    accepted: asNumber(parsed.accepted),
    duplicates: asNumber(parsed.duplicates),
    items,
  };
}

/**
 * 同步句子/整篇文章（单次最多 20 条，由调用方分批；这里再做一次上限保护）。
 * 200 响应按 items 的 clientId 出队，并返回分析摘要（句子数/单词数/语法点数）。
 */
export async function syncPassages(
  serverUrl: string,
  token: string,
  items: readonly PassageQueueItem[],
  options: RequestOptions = {},
): Promise<PassageSyncResponse> {
  if (items.length === 0) return { accepted: 0, duplicates: 0, items: [] };
  if (items.length > PASSAGE_SYNC_BATCH_SIZE) {
    throw new ApiError(
      'BAD_REQUEST',
      `单次最多同步 ${PASSAGE_SYNC_BATCH_SIZE} 条句子/文章`,
      400,
    );
  }
  const data = await request<unknown>(
    `${apiBase(serverUrl)}/passages/sync`,
    jsonInit({ items: withoutOwner(items) }, token),
    options,
  );
  return parsePassageSyncResponse(data);
}

/** 健康检查：GET {serverUrl}/healthz（不在 /api/v1 下，无需鉴权）。 */
export async function healthz(serverUrl: string, options: RequestOptions = {}): Promise<HealthResponse> {
  const data = await request<HealthResponse>(
    `${normalizeServerUrl(serverUrl)}/healthz`,
    { method: 'GET' },
    options,
  );
  const parsed = data as Partial<HealthResponse> | null;
  if (!parsed || typeof parsed !== 'object' || typeof parsed.status !== 'string') {
    throw new ApiError('BAD_RESPONSE', '服务端健康检查响应异常', 200);
  }
  return {
    status: parsed.status,
    ...(typeof parsed.version === 'string' ? { version: parsed.version } : {}),
    ...(typeof parsed.time === 'string' ? { time: parsed.time } : {}),
  };
}
