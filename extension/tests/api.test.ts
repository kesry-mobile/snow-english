import { describe, expect, it } from 'vitest';
import { ApiError, apiBase, changePassword, healthz, login, register, syncWordbook } from '../src/shared/api';
import type { FetchLike, QueueItem } from '../src/shared/types';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function makeItem(overrides: Partial<QueueItem> = {}): QueueItem {
  return {
    clientId: 'client-1',
    word: 'abandon',
    translation: '放弃',
    source: 'extension',
    capturedAt: '2026-12-22T08:00:00.000Z',
    ...overrides,
  };
}

describe('api client', () => {
  it('builds the api base from a normalized server url', () => {
    expect(apiBase('https://api.example.com/')).toBe('https://api.example.com/api/v1');
    expect(apiBase('https://api.example.com')).toBe('https://api.example.com/api/v1');
  });

  it('logs in via POST /auth/login and returns token/user', async () => {
    const calls: { url: string; init?: RequestInit }[] = [];
    const fetchImpl: FetchLike = async (url, init) => {
      calls.push({ url, init });
      return jsonResponse({ token: 'jwt-token', user: { id: 1, username: 'alice' } });
    };

    const result = await login('https://api.example.com/', 'alice', 'test-password-123', { fetchImpl });

    expect(result.token).toBe('jwt-token');
    expect(result.user).toEqual({ id: 1, username: 'alice' });
    expect(calls[0].url).toBe('https://api.example.com/api/v1/auth/login');
    expect(calls[0].init?.method).toBe('POST');
    expect(JSON.parse(String(calls[0].init?.body))).toEqual({
      username: 'alice',
      password: 'test-password-123',
    });
  });

  it('registers via POST /auth/register', async () => {
    const urls: string[] = [];
    const fetchImpl: FetchLike = async (url) => {
      urls.push(url);
      return jsonResponse({ token: 'jwt-token', user: { id: 2, username: 'bob' } }, 201);
    };

    const result = await register('https://api.example.com', 'bob', 'test-password-123', { fetchImpl });

    expect(result.user.id).toBe(2);
    expect(urls[0]).toBe('https://api.example.com/api/v1/auth/register');
  });

  it('returns a pending registration when the server requires admin approval', async () => {
    const fetchImpl: FetchLike = async () =>
      jsonResponse({ pending: true, user: { id: 3, username: 'carol' } }, 201);

    const result = await register('https://api.example.com', 'carol', 'test-password-123', { fetchImpl });

    expect(result).toEqual({ pending: true, user: { id: 3, username: 'carol' } });
  });

  it('still rejects a registration response without a token or pending flag', async () => {
    const fetchImpl: FetchLike = async () => jsonResponse({ user: { id: 3, username: 'carol' } }, 201);

    await expect(
      register('https://api.example.com', 'carol', 'test-password-123', { fetchImpl }),
    ).rejects.toMatchObject({ code: 'BAD_RESPONSE' });
  });

  it('maps a 401 error body to ApiError', async () => {
    const fetchImpl: FetchLike = async () =>
      jsonResponse({ error: { code: 'INVALID_CREDENTIALS', message: '用户名或密码错误' } }, 401);

    const error = await login('https://api.example.com', 'alice', 'wrong-password', { fetchImpl }).catch(
      (reason: unknown) => reason,
    );

    expect(error).toBeInstanceOf(ApiError);
    const apiError = error as ApiError;
    expect(apiError.code).toBe('INVALID_CREDENTIALS');
    expect(apiError.status).toBe(401);
    expect(apiError.message).toBe('用户名或密码错误');
  });

  it('falls back to a status-based code when the error body is missing', async () => {
    const fetchImpl: FetchLike = async () => new Response('', { status: 500 });
    const error = await healthz('https://api.example.com', { fetchImpl }).catch(
      (reason: unknown) => reason,
    );
    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).code).toBe('INTERNAL');
    expect((error as ApiError).status).toBe(500);
  });

  it('syncs wordbook items with the bearer token and parses the response', async () => {
    const item = makeItem();
    let captured: { url: string; init?: RequestInit } | undefined;
    const fetchImpl: FetchLike = async (url, init) => {
      captured = { url, init };
      return jsonResponse({
        accepted: 1,
        duplicates: 0,
        items: [{ clientId: item.clientId, id: 55, status: 'new' }],
      });
    };

    const result = await syncWordbook('https://api.example.com', 'jwt-token', [item], { fetchImpl });

    expect(result.accepted).toBe(1);
    expect(result.duplicates).toBe(0);
    expect(result.items).toEqual([{ clientId: 'client-1', id: 55, status: 'new' }]);
    expect(captured?.url).toBe('https://api.example.com/api/v1/wordbook/sync');
    expect(captured?.init?.method).toBe('POST');
    const headers = captured?.init?.headers as Record<string, string>;
    expect(headers.Authorization).toBe('Bearer jwt-token');
    expect(headers['Content-Type']).toBe('application/json');
    expect(JSON.parse(String(captured?.init?.body))).toEqual({ items: [item] });
  });

  it('returns an empty result without a network call when syncing an empty queue', async () => {
    let called = false;
    const fetchImpl: FetchLike = async () => {
      called = true;
      return jsonResponse({});
    };
    const result = await syncWordbook('https://api.example.com', 'jwt-token', [], { fetchImpl });
    expect(called).toBe(false);
    expect(result).toEqual({ accepted: 0, duplicates: 0, items: [] });
  });

  it('throws UNAUTHORIZED on a 401 sync response', async () => {
    const fetchImpl: FetchLike = async () =>
      jsonResponse({ error: { code: 'UNAUTHORIZED', message: '缺少或无效 token' } }, 401);

    const error = await syncWordbook('https://api.example.com', 'expired', [makeItem()], {
      fetchImpl,
    }).catch((reason: unknown) => reason);

    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).code).toBe('UNAUTHORIZED');
    expect((error as ApiError).status).toBe(401);
  });

  it('marks errors that carry the server error envelope and leaves proxy errors unmarked', async () => {
    const fromServer = await syncWordbook('https://api.example.com', 'jwt-token', [makeItem()], {
      fetchImpl: async () => jsonResponse({ error: { code: 'BAD_REQUEST', message: '第 1 条字段过长' } }, 400),
    }).catch((reason: unknown) => reason);
    expect((fromServer as ApiError).fromServer).toBe(true);
    expect((fromServer as ApiError).message).toBe('第 1 条字段过长');

    const fromProxy = await syncWordbook('https://api.example.com', 'jwt-token', [makeItem()], {
      fetchImpl: async () => new Response('<html>Bad Request</html>', { status: 400 }),
    }).catch((reason: unknown) => reason);
    expect((fromProxy as ApiError).status).toBe(400);
    expect((fromProxy as ApiError).fromServer).toBe(false);
  });

  it('rejects a malformed sync response', async () => {
    const fetchImpl: FetchLike = async () => jsonResponse({ accepted: 1 });
    await expect(
      syncWordbook('https://api.example.com', 'jwt-token', [makeItem()], { fetchImpl }),
    ).rejects.toMatchObject({ code: 'BAD_RESPONSE' });
  });

  it('calls GET /healthz (not under /api/v1) and parses the result', async () => {
    let capturedUrl = '';
    let capturedMethod = '';
    const fetchImpl: FetchLike = async (url, init) => {
      capturedUrl = url;
      capturedMethod = init?.method ?? '';
      return jsonResponse({ status: 'ok', version: '0.1.0', time: '2026-12-22T08:00:00Z' });
    };

    const result = await healthz('https://api.example.com/', { fetchImpl });
    expect(result).toEqual({ status: 'ok', version: '0.1.0', time: '2026-12-22T08:00:00Z' });
    expect(capturedUrl).toBe('https://api.example.com/healthz');
    expect(capturedMethod).toBe('GET');
  });

  it('wraps network failures in ApiError(NETWORK_ERROR)', async () => {
    const fetchImpl: FetchLike = async () => {
      throw new TypeError('fetch failed');
    };
    const error = await healthz('https://api.example.com', { fetchImpl }).catch(
      (reason: unknown) => reason,
    );
    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).code).toBe('NETWORK_ERROR');
  });

  it('rejects malformed auth responses', async () => {
    const fetchImpl: FetchLike = async () => jsonResponse({ token: '', user: null });
    await expect(
      login('https://api.example.com', 'alice', 'test-password-123', { fetchImpl }),
    ).rejects.toMatchObject({ code: 'BAD_RESPONSE' });
  });
});

describe('changePassword', () => {
  it('posts the passwords with the bearer token and returns the new auth', async () => {
    let captured: { url: string; init?: RequestInit } | undefined;
    const fetchImpl: FetchLike = async (url, init) => {
      captured = { url, init };
      return jsonResponse({ token: 'new-token', user: { id: 1, username: 'alice' } });
    };

    const result = await changePassword(
      'https://api.example.com',
      'old-token',
      'current-pass-123',
      'new-pass-1234',
      { fetchImpl },
    );

    expect(result.token).toBe('new-token');
    expect(result.user.username).toBe('alice');
    expect(captured?.url).toBe('https://api.example.com/api/v1/auth/change-password');
    expect((captured?.init?.headers as Record<string, string>).Authorization).toBe('Bearer old-token');
    expect(JSON.parse(String(captured?.init?.body))).toEqual({
      currentPassword: 'current-pass-123',
      newPassword: 'new-pass-1234',
    });
  });

  it('maps a wrong current password to ApiError(INVALID_CURRENT_PASSWORD) with status 400', async () => {
    const fetchImpl: FetchLike = async () =>
      jsonResponse({ error: { code: 'INVALID_CURRENT_PASSWORD', message: '当前密码不正确' } }, 400);

    await expect(
      changePassword('https://api.example.com', 'old-token', 'wrong-password', 'new-password-123', { fetchImpl }),
    ).rejects.toMatchObject({ code: 'INVALID_CURRENT_PASSWORD', status: 400, message: '当前密码不正确' });
  });
});
