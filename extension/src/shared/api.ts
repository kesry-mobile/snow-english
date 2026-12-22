import { SERVER_REQUEST_TIMEOUT_MS, normalizeServerUrl } from './constants';
import type {
  AuthResponse,
  FetchLike,
  HealthResponse,
  QueueItem,
  SyncResponse,
  SyncResponseItem,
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

  constructor(code: string, message: string, status = 0) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.status = status;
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
    throw new ApiError(code, message, response.status);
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
): Promise<AuthResponse> {
  const data = await request<AuthResponse>(
    `${apiBase(serverUrl)}/auth/register`,
    jsonInit({ username, password }),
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
    jsonInit({ items }, token),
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
