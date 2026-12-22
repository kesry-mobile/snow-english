import { describe, expect, it } from 'vitest';
import {
  GITHUB_RELEASES_URL,
  UpdateCheckError,
  buildUpdateCheckData,
  checkForUpdate,
  compareVersions,
  decideUpdateAction,
  fetchLatestExtensionRelease,
  isNewerVersion,
  normalizeVersion,
  parseExtensionTag,
  parseReleases,
  parseVersion,
  pickHighestVersion,
  pickLatestRelease,
  runStoreUpdateCheck,
} from '../src/shared/updates';
import type { ExtensionRelease } from '../src/shared/updates';
import type { FetchLike } from '../src/shared/types';

function jsonResponse(
  body: unknown,
  status = 200,
  headers: Record<string, string> = {},
): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json', ...headers },
  });
}

/** 构造一个 GitHub Release 条目；版本号同时用于 tag、资产名与下载地址。 */
function makeRelease(version: string, overrides: Record<string, unknown> = {}): Record<string, unknown> {
  const tag = `extension-v${version}`;
  return {
    tag_name: tag,
    name: `Extension v${version}`,
    html_url: `https://github.com/kesry-mobile/snow-english/releases/tag/${tag}`,
    draft: false,
    prerelease: false,
    published_at: '2026-12-22T00:00:00Z',
    body: `Notes for ${version}`,
    assets: [
      {
        name: `snow-english-extension-${version}.zip`,
        browser_download_url: `https://github.com/kesry-mobile/snow-english/releases/download/${tag}/snow-english-extension-${version}.zip`,
      },
    ],
    ...overrides,
  };
}

function makeFetch(handler: (url: string, init?: RequestInit) => Response): {
  fetchImpl: FetchLike;
  calls: { url: string; init?: RequestInit }[];
} {
  const calls: { url: string; init?: RequestInit }[] = [];
  const fetchImpl: FetchLike = async (url, init) => {
    calls.push({ url, init });
    return handler(url, init);
  };
  return { fetchImpl, calls };
}

function makeExtensionRelease(overrides: Partial<ExtensionRelease> = {}): ExtensionRelease {
  return {
    version: '0.1.1',
    tag: 'extension-v0.1.1',
    releaseUrl: 'https://github.com/kesry-mobile/snow-english/releases/tag/extension-v0.1.1',
    zipUrl:
      'https://github.com/kesry-mobile/snow-english/releases/download/extension-v0.1.1/snow-english-extension-0.1.1.zip',
    zipName: 'snow-english-extension-0.1.1.zip',
    releaseName: 'Extension v0.1.1',
    publishedAt: '2026-12-22T00:00:00Z',
    notes: 'Notes for 0.1.1',
    ...overrides,
  };
}

// ---------------------------------------------------------------------------
// SemVer
// ---------------------------------------------------------------------------

describe('semver helpers', () => {
  it('parses valid versions and rejects invalid ones', () => {
    expect(parseVersion('0.1.1')).toEqual({ major: 0, minor: 1, patch: 1, prerelease: [] });
    expect(parseVersion('v1.2.3-beta.1+build.5')).toEqual({
      major: 1,
      minor: 2,
      patch: 3,
      prerelease: ['beta', '1'],
    });
    expect(parseVersion('1.2')).toBeNull();
    expect(parseVersion('1.2.3.4')).toBeNull();
    expect(parseVersion('not-a-version')).toBeNull();
    expect(parseVersion('1.2.3-')).toBeNull();
  });

  it('compares major/minor/patch numerically', () => {
    expect(compareVersions('0.1.0', '0.1.1')).toBe(-1);
    expect(compareVersions('0.1.1', '0.1.0')).toBe(1);
    expect(compareVersions('0.1.1', '0.1.1')).toBe(0);
    expect(compareVersions('0.2.0', '0.1.9')).toBe(1);
    expect(compareVersions('1.0.0', '0.9.9')).toBe(1);
    expect(compareVersions('10.0.0', '9.0.0')).toBe(1);
    expect(compareVersions('v0.1.1', '0.1.0')).toBe(1);
  });

  it('follows SemVer prerelease precedence', () => {
    expect(compareVersions('0.1.1-beta.1', '0.1.1')).toBe(-1);
    expect(compareVersions('0.1.1', '0.1.1-beta.1')).toBe(1);
    expect(compareVersions('0.1.1-alpha', '0.1.1-alpha.1')).toBe(-1);
    expect(compareVersions('0.1.1-alpha.1', '0.1.1-alpha.beta')).toBe(-1);
    expect(compareVersions('0.1.1-beta', '0.1.1-beta.2')).toBe(-1);
    expect(compareVersions('0.1.1-beta.2', '0.1.1-beta.11')).toBe(-1);
  });

  it('treats invalid versions as older', () => {
    expect(compareVersions('bad', '0.1.0')).toBe(-1);
    expect(compareVersions('0.1.0', 'bad')).toBe(1);
    expect(compareVersions('bad', 'worse')).toBe(0);
    expect(isNewerVersion('bad', '0.1.0')).toBe(false);
    expect(isNewerVersion('0.1.1', '0.1.0')).toBe(true);
  });

  it('normalizes versions and picks the highest', () => {
    expect(normalizeVersion('v0.1.1')).toBe('0.1.1');
    expect(normalizeVersion('0.1.1-beta.1+build.9')).toBe('0.1.1-beta.1');
    expect(pickHighestVersion(['0.1.0', null, '0.1.2', 'bad', undefined, '0.1.10'])).toBe('0.1.10');
    expect(pickHighestVersion([null, undefined, 'bad'])).toBeNull();
  });

  it('parses extension tags only with the extension-v prefix', () => {
    expect(parseExtensionTag('extension-v0.1.1')).toBe('0.1.1');
    expect(parseExtensionTag('extension-v0.1.1-beta.1')).toBe('0.1.1-beta.1');
    expect(parseExtensionTag('extension-v1.0.0+build')).toBe('1.0.0');
    expect(parseExtensionTag('v0.1.1')).toBeNull();
    expect(parseExtensionTag('extension-0.1.1')).toBeNull();
    expect(parseExtensionTag('extension-v0.1')).toBeNull();
    expect(parseExtensionTag('extension-vnot-semver')).toBeNull();
    expect(parseExtensionTag('server-v0.1.1')).toBeNull();
  });
});

// ---------------------------------------------------------------------------
// GitHub Releases 解析
// ---------------------------------------------------------------------------

describe('parseReleases', () => {
  const rawReleases = [
    makeRelease('0.1.0'),
    makeRelease('0.1.2', { draft: true }),
    makeRelease('0.1.3-beta.1', { prerelease: true }),
    makeRelease('0.1.1'),
    makeRelease('0.2.1', { tag_name: 'v0.2.1' }),
    makeRelease('0.2.2', { tag_name: 'extension-vbad' }),
    makeRelease('0.2.0', {
      name: 'v0.2.0',
      assets: [
        { name: 'notes.txt', browser_download_url: 'https://dl/notes.txt' },
        { name: 'other.zip', browser_download_url: 'https://dl/other.zip' },
        {
          name: 'snow-english-extension-0.2.0.zip',
          browser_download_url: 'https://dl/0.2.0.zip',
        },
      ],
    }),
    makeRelease('0.3.0', { name: 'v0.3.0', assets: [] }),
  ];

  it('filters draft/prerelease/non-extension/invalid tags and sorts by semver', () => {
    const parsed = parseReleases(rawReleases);
    expect(parsed.map((release) => release.version)).toEqual(['0.3.0', '0.2.0', '0.1.1', '0.1.0']);
  });

  it('prefers the expected zip asset and exposes release metadata', () => {
    const parsed = parseReleases(rawReleases);
    const release = parsed.find((entry) => entry.version === '0.2.0');
    expect(release).toBeDefined();
    expect(release?.zipUrl).toBe('https://dl/0.2.0.zip');
    expect(release?.zipName).toBe('snow-english-extension-0.2.0.zip');
    expect(release?.releaseUrl).toBe(
      'https://github.com/kesry-mobile/snow-english/releases/tag/extension-v0.2.0',
    );
    expect(release?.tag).toBe('extension-v0.2.0');
    expect(release?.releaseName).toBe('v0.2.0');
    expect(release?.publishedAt).toBe('2026-12-22T00:00:00Z');
    expect(release?.notes).toBe('Notes for 0.2.0');
  });

  it('keeps releases without a zip asset (zipUrl null)', () => {
    const parsed = parseReleases(rawReleases);
    const release = parsed.find((entry) => entry.version === '0.3.0');
    expect(release?.zipUrl).toBeNull();
    expect(release?.zipName).toBeNull();
  });

  it('picks the highest stable release regardless of asset presence', () => {
    expect(pickLatestRelease(parseReleases(rawReleases))?.version).toBe('0.3.0');
    expect(pickLatestRelease([])).toBeNull();
  });

  it('handles malformed input', () => {
    expect(parseReleases('not-an-array')).toEqual([]);
    expect(parseReleases([null, 1, {}, { tag_name: 123 }])).toEqual([]);
  });
});

// ---------------------------------------------------------------------------
// GitHub API 调用与失败处理
// ---------------------------------------------------------------------------

describe('fetchLatestExtensionRelease', () => {
  it('requests the GitHub releases API and returns the latest stable release', async () => {
    const { fetchImpl, calls } = makeFetch(() =>
      jsonResponse([makeRelease('0.1.1'), makeRelease('0.1.2', { prerelease: true })]),
    );

    const release = await fetchLatestExtensionRelease({ fetchImpl });

    expect(release?.version).toBe('0.1.1');
    expect(release?.zipUrl).toContain('snow-english-extension-0.1.1.zip');
    expect(calls).toHaveLength(1);
    expect(calls[0].url).toBe(GITHUB_RELEASES_URL);
    expect(calls[0].url).toContain('per_page=30');
    expect(calls[0].init?.method).toBe('GET');
    const headers = calls[0].init?.headers as Record<string, string>;
    expect(headers.Accept).toBe('application/vnd.github+json');
  });

  it('returns null when there is no matching release', async () => {
    const noMatch = makeFetch(() =>
      jsonResponse([makeRelease('0.1.1', { tag_name: 'server-v0.1.1' })]),
    );
    await expect(fetchLatestExtensionRelease({ fetchImpl: noMatch.fetchImpl })).resolves.toBeNull();

    const empty = makeFetch(() => jsonResponse([]));
    await expect(fetchLatestExtensionRelease({ fetchImpl: empty.fetchImpl })).resolves.toBeNull();
  });

  it('reports HTTP failures with clear messages', async () => {
    const serverError = makeFetch(() => jsonResponse({ message: 'boom' }, 500));
    const error = await fetchLatestExtensionRelease({ fetchImpl: serverError.fetchImpl }).catch(
      (reason: unknown) => reason,
    );
    expect(error).toBeInstanceOf(UpdateCheckError);
    expect((error as UpdateCheckError).code).toBe('HTTP_ERROR');
    expect((error as UpdateCheckError).message).toContain('HTTP 500');

    const rateLimited = makeFetch(() =>
      jsonResponse({ message: 'rate limit' }, 403, { 'x-ratelimit-remaining': '0' }),
    );
    const rateError = await fetchLatestExtensionRelease({
      fetchImpl: rateLimited.fetchImpl,
    }).catch((reason: unknown) => reason);
    expect((rateError as UpdateCheckError).code).toBe('HTTP_ERROR');
    expect((rateError as UpdateCheckError).message).toContain('限流');

    const notFound = makeFetch(() => jsonResponse({ message: 'Not Found' }, 404));
    await expect(
      fetchLatestExtensionRelease({ fetchImpl: notFound.fetchImpl }),
    ).rejects.toMatchObject({ code: 'NOT_FOUND' });
  });

  it('reports network errors and invalid JSON', async () => {
    const network: FetchLike = async () => {
      throw new TypeError('fetch failed');
    };
    await expect(fetchLatestExtensionRelease({ fetchImpl: network })).rejects.toMatchObject({
      code: 'NETWORK_ERROR',
    });

    const invalid: FetchLike = async () => new Response('<html>not json</html>', { status: 200 });
    await expect(fetchLatestExtensionRelease({ fetchImpl: invalid })).rejects.toMatchObject({
      code: 'BAD_RESPONSE',
    });
  });

  it('times out hanging requests', async () => {
    const hanging: FetchLike = (_url, init) =>
      new Promise((_resolve, reject) => {
        init?.signal?.addEventListener('abort', () => reject(new Error('aborted')));
      });
    await expect(
      fetchLatestExtensionRelease({ fetchImpl: hanging, timeoutMs: 10 }),
    ).rejects.toMatchObject({ code: 'TIMEOUT' });
  });
});

// ---------------------------------------------------------------------------
// 合并 GitHub + 商店更新检查 + 待更新版本
// ---------------------------------------------------------------------------

describe('buildUpdateCheckData', () => {
  const checkedAt = '2026-12-22T08:00:00.000Z';

  it('reports a newer GitHub release', () => {
    const data = buildUpdateCheckData({
      currentVersion: '0.1.0',
      release: makeExtensionRelease(),
      store: { status: 'no_update' },
      checkedAt,
    });
    expect(data.currentVersion).toBe('0.1.0');
    expect(data.latestVersion).toBe('0.1.1');
    expect(data.latestIsNewer).toBe(true);
    expect(data.hasUpdate).toBe(true);
    expect(data.downloadUrl).toBe(makeExtensionRelease().zipUrl);
    expect(data.releaseUrl).toBe(makeExtensionRelease().releaseUrl);
    expect(data.releaseName).toBe('Extension v0.1.1');
    expect(data.storeUpdateAvailable).toBe(false);
    expect(data.githubError).toBeNull();
    expect(data.checkedAt).toBe(checkedAt);
  });

  it('reports no update when the release is not newer', () => {
    const same = buildUpdateCheckData({
      currentVersion: '0.1.1',
      release: makeExtensionRelease(),
      store: { status: 'no_update' },
    });
    expect(same.hasUpdate).toBe(false);
    expect(same.latestVersion).toBe('0.1.1');
    expect(same.latestIsNewer).toBe(false);
    expect(same.downloadUrl).toBeNull();
    expect(same.releaseUrl).toBeNull();
    expect(same.releaseName).toBeNull();

    const older = buildUpdateCheckData({
      currentVersion: '0.1.2',
      release: makeExtensionRelease(),
      store: { status: 'no_update' },
    });
    expect(older.hasUpdate).toBe(false);
    expect(older.downloadUrl).toBeNull();
  });

  it('falls back to a store update when GitHub fails', () => {
    const data = buildUpdateCheckData({
      currentVersion: '0.1.1',
      release: null,
      githubError: 'GitHub Releases 请求失败（HTTP 403）',
      store: { status: 'update_available', version: '0.1.2' },
    });
    expect(data.hasUpdate).toBe(true);
    expect(data.latestVersion).toBe('0.1.2');
    expect(data.latestIsNewer).toBe(true);
    expect(data.storeUpdateAvailable).toBe(true);
    expect(data.downloadUrl).toBeNull();
    expect(data.githubError).toContain('HTTP 403');
  });

  it('falls back to a pending onUpdateAvailable version', () => {
    const data = buildUpdateCheckData({
      currentVersion: '0.1.1',
      release: null,
      store: { status: 'no_update' },
      pendingUpdateVersion: '0.1.3',
    });
    expect(data.hasUpdate).toBe(true);
    expect(data.latestVersion).toBe('0.1.3');
    expect(data.storeUpdateAvailable).toBe(true);
    expect(data.pendingUpdateVersion).toBe('0.1.3');
  });

  it('treats a store update_available without version as an update', () => {
    const data = buildUpdateCheckData({
      currentVersion: '0.1.1',
      release: null,
      store: { status: 'update_available' },
    });
    expect(data.hasUpdate).toBe(true);
    expect(data.storeUpdateAvailable).toBe(true);
    expect(data.latestVersion).toBeNull();
    expect(data.latestIsNewer).toBe(false);
  });

  it('keeps the latest known version even when it is not newer than current', () => {
    const data = buildUpdateCheckData({
      currentVersion: '0.1.2',
      release: makeExtensionRelease({ version: '0.1.0' }),
      store: { status: 'no_update' },
    });
    expect(data.hasUpdate).toBe(false);
    expect(data.latestVersion).toBe('0.1.0');
    expect(data.latestIsNewer).toBe(false);
    expect(data.downloadUrl).toBeNull();
  });

  it('picks the highest version across release, store and pending sources', () => {
    const data = buildUpdateCheckData({
      currentVersion: '0.1.0',
      release: makeExtensionRelease(),
      store: { status: 'update_available', version: '0.1.2' },
      pendingUpdateVersion: '0.1.3',
    });
    expect(data.latestVersion).toBe('0.1.3');
    expect(data.hasUpdate).toBe(true);
    expect(data.storeUpdateAvailable).toBe(true);
    expect(data.downloadUrl).toBe(makeExtensionRelease().zipUrl);
  });

  it('ignores stale store versions and records store errors', () => {
    const stale = buildUpdateCheckData({
      currentVersion: '0.1.1',
      release: null,
      store: { status: 'update_available', version: '0.1.1' },
    });
    expect(stale.hasUpdate).toBe(false);
    expect(stale.latestVersion).toBe('0.1.1');
    expect(stale.latestIsNewer).toBe(false);
    expect(stale.storeUpdateAvailable).toBe(false);

    const errored = buildUpdateCheckData({
      currentVersion: '0.1.1',
      release: null,
      githubError: 'offline',
      store: { status: 'error', error: 'requestUpdateCheck 不可用' },
    });
    expect(errored.hasUpdate).toBe(false);
    expect(errored.store).toEqual({ status: 'error', error: 'requestUpdateCheck 不可用' });
    expect(errored.githubError).toBe('offline');
  });
});

// ---------------------------------------------------------------------------
// chrome.runtime.requestUpdateCheck 封装
// ---------------------------------------------------------------------------

describe('runStoreUpdateCheck', () => {
  it('maps update_available / no_update / throttled', async () => {
    await expect(
      runStoreUpdateCheck(async () => ({ status: 'update_available', version: '0.1.2' })),
    ).resolves.toEqual({ status: 'update_available', version: '0.1.2' });
    await expect(runStoreUpdateCheck(async () => ({ status: 'no_update' }))).resolves.toEqual({
      status: 'no_update',
    });
    await expect(runStoreUpdateCheck(async () => ({ status: 'throttled' }))).resolves.toEqual({
      status: 'throttled',
    });
  });

  it('turns synchronous throws, rejections and unknown statuses into error results', async () => {
    const thrown = await runStoreUpdateCheck(() => {
      throw new Error('requestUpdateCheck is not available');
    });
    expect(thrown).toEqual({ status: 'error', error: 'requestUpdateCheck is not available' });

    const rejected = await runStoreUpdateCheck(async () => {
      throw new Error('unpacked extension');
    });
    expect(rejected.status).toBe('error');
    expect(rejected.error).toContain('unpacked extension');

    const unknown = await runStoreUpdateCheck(async () => ({ status: 'something-else' }));
    expect(unknown.status).toBe('error');
    expect(unknown.error).toContain('未知');
  });

  it('times out when the store check never resolves', async () => {
    const result = await runStoreUpdateCheck(() => new Promise(() => undefined), 10);
    expect(result.status).toBe('error');
    expect(result.error).toContain('超时');
  });
});

// ---------------------------------------------------------------------------
// checkForUpdate 组合
// ---------------------------------------------------------------------------

describe('checkForUpdate', () => {
  it('checks GitHub and reports an available update', async () => {
    const { fetchImpl } = makeFetch(() => jsonResponse([makeRelease('0.1.2')]));
    const data = await checkForUpdate('0.1.1', {
      fetchImpl,
      store: { status: 'no_update' },
      now: () => new Date('2026-12-22T08:00:00Z'),
    });
    expect(data.currentVersion).toBe('0.1.1');
    expect(data.latestVersion).toBe('0.1.2');
    expect(data.hasUpdate).toBe(true);
    expect(data.checkedAt).toBe('2026-12-22T08:00:00.000Z');
    expect(data.githubError).toBeNull();
    expect(data.downloadUrl).toContain('snow-english-extension-0.1.2.zip');
  });

  it('reports no update when GitHub is not newer', async () => {
    const { fetchImpl } = makeFetch(() => jsonResponse([makeRelease('0.1.1')]));
    const data = await checkForUpdate('0.1.1', { fetchImpl, store: { status: 'no_update' } });
    expect(data.hasUpdate).toBe(false);
    expect(data.latestVersion).toBe('0.1.1');
    expect(data.downloadUrl).toBeNull();
  });

  it('falls back to store/pending updates when GitHub fails', async () => {
    const failing: FetchLike = async () => {
      throw new TypeError('offline');
    };
    const data = await checkForUpdate('0.1.1', {
      fetchImpl: failing,
      store: { status: 'update_available', version: '0.1.2' },
    });
    expect(data.hasUpdate).toBe(true);
    expect(data.storeUpdateAvailable).toBe(true);
    expect(data.latestVersion).toBe('0.1.2');
    expect(data.githubError).toContain('无法连接 GitHub');
  });

  it('records GitHub errors when nothing else provides an update', async () => {
    const failing: FetchLike = async () => new Response('', { status: 500 });
    const data = await checkForUpdate('0.1.1', { fetchImpl: failing, store: { status: 'no_update' } });
    expect(data.hasUpdate).toBe(false);
    expect(data.githubError).toContain('HTTP 500');
  });
});

// ---------------------------------------------------------------------------
// applyUpdate 决策
// ---------------------------------------------------------------------------

describe('decideUpdateAction', () => {
  const release = (
    version: string,
    zipUrl: string | null = `https://dl/${version}.zip`,
    releaseUrl = `https://gh/${version}`,
  ) => ({ version, zipUrl, releaseUrl });

  it('reloads when the store reports an available update', () => {
    expect(
      decideUpdateAction({
        currentVersion: '0.1.1',
        store: { status: 'update_available', version: '0.1.2' },
        release: release('0.1.2'),
      }),
    ).toEqual({ action: 'reload', reason: 'store', version: '0.1.2' });

    expect(
      decideUpdateAction({
        currentVersion: '0.1.1',
        store: { status: 'update_available' },
        release: null,
      }),
    ).toEqual({ action: 'reload', reason: 'store', version: null });
  });

  it('reloads when onUpdateAvailable recorded a newer pending version', () => {
    expect(
      decideUpdateAction({
        currentVersion: '0.1.1',
        store: { status: 'no_update' },
        pendingUpdateVersion: '0.1.3',
        release: release('0.1.2'),
      }),
    ).toEqual({ action: 'reload', reason: 'pending', version: '0.1.3' });
  });

  it('opens the zip download when only GitHub has a newer release', () => {
    expect(
      decideUpdateAction({
        currentVersion: '0.1.1',
        store: { status: 'no_update' },
        release: release('0.1.2'),
      }),
    ).toEqual({ action: 'open_url', url: 'https://dl/0.1.2.zip', version: '0.1.2' });
  });

  it('falls back to the release page when there is no zip asset', () => {
    expect(
      decideUpdateAction({
        currentVersion: '0.1.1',
        store: { status: 'throttled' },
        release: release('0.1.2', null, 'https://gh/0.1.2'),
      }),
    ).toEqual({ action: 'open_url', url: 'https://gh/0.1.2', version: '0.1.2' });
  });

  it('opens GitHub when the store check errored or is throttled', () => {
    expect(
      decideUpdateAction({
        currentVersion: '0.1.1',
        store: { status: 'error', error: 'unpacked' },
        release: release('0.1.2'),
      }).action,
    ).toBe('open_url');
    expect(
      decideUpdateAction({
        currentVersion: '0.1.1',
        store: { status: 'throttled' },
        release: release('0.1.2'),
      }).action,
    ).toBe('open_url');
  });

  it('ignores stale store/pending versions and older releases', () => {
    expect(
      decideUpdateAction({
        currentVersion: '0.1.2',
        store: { status: 'update_available', version: '0.1.2' },
        pendingUpdateVersion: '0.1.1',
        release: release('0.1.1'),
      }),
    ).toEqual({ action: 'none', reason: 'no_release' });

    expect(
      decideUpdateAction({
        currentVersion: '0.1.1',
        store: { status: 'no_update' },
        release: null,
      }),
    ).toEqual({ action: 'none', reason: 'no_release' });
  });
});
