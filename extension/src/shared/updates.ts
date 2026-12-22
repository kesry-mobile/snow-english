import type {
  FetchLike,
  StoreUpdateCheck,
  StoreUpdateStatus,
  UpdateCheckData,
} from './types';

/**
 * 扩展更新检查（v0.1.1）。
 *
 * 数据源：GitHub Releases API
 *   GET https://api.github.com/repos/kesry-mobile/snow-english/releases?per_page=30
 * 规则：
 * - 只考虑 tag 以 `extension-v` 开头的 release；
 * - 跳过 draft / prerelease；
 * - 按 SemVer 取最高版本；
 * - 优先取名为 `snow-english-extension-<version>.zip` 的资产，否则取第一个 .zip 资产；
 * - html_url 作为发布页地址。
 *
 * 本模块只依赖 fetch（可注入），不依赖 chrome / DOM，便于单元测试。
 */

export const GITHUB_RELEASES_URL =
  'https://api.github.com/repos/kesry-mobile/snow-english/releases?per_page=30';

export const EXTENSION_TAG_PREFIX = 'extension-v';

export const DEFAULT_UPDATE_CHECK_TIMEOUT_MS = 10_000;

export const STORE_UPDATE_CHECK_TIMEOUT_MS = 5_000;

export class UpdateCheckError extends Error {
  readonly code: string;

  constructor(code: string, message: string) {
    super(message);
    this.name = 'UpdateCheckError';
    this.code = code;
  }
}

export interface ParsedVersion {
  major: number;
  minor: number;
  patch: number;
  /** 预发布标识（不含开头的 -），如 0.1.1-beta.1 → ['beta', '1']。 */
  prerelease: string[];
}

export interface ExtensionRelease {
  /** 规范化后的版本号（不含 v / extension-v 前缀，如 0.1.1）。 */
  version: string;
  tag: string;
  releaseUrl: string;
  zipUrl: string | null;
  zipName: string | null;
  releaseName: string | null;
  publishedAt: string | null;
  notes: string | null;
}

export interface FetchOptions {
  fetchImpl?: FetchLike;
  timeoutMs?: number;
  signal?: AbortSignal;
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

// ---------------------------------------------------------------------------
// SemVer
// ---------------------------------------------------------------------------

/** 解析 SemVer（允许可选的 v 前缀与 build metadata）；非法返回 null。 */
export function parseVersion(version: string): ParsedVersion | null {
  if (typeof version !== 'string') return null;
  const match = /^v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$/.exec(
    version.trim(),
  );
  if (!match) return null;
  const prerelease = match[4] ? match[4].split('.') : [];
  if (prerelease.some((part) => part.length === 0)) return null;
  return {
    major: Number(match[1]),
    minor: Number(match[2]),
    patch: Number(match[3]),
    prerelease,
  };
}

function comparePrerelease(left: string[], right: string[]): number {
  if (left.length === 0 && right.length === 0) return 0;
  // 正式版优先级高于预发布版
  if (left.length === 0) return 1;
  if (right.length === 0) return -1;

  const length = Math.max(left.length, right.length);
  for (let i = 0; i < length; i += 1) {
    const a = left[i];
    const b = right[i];
    if (a === undefined) return -1; // 标识符较少者优先级低
    if (b === undefined) return 1;
    const aNumeric = /^\d+$/.test(a);
    const bNumeric = /^\d+$/.test(b);
    if (aNumeric && bNumeric) {
      const an = Number(a);
      const bn = Number(b);
      if (an !== bn) return an < bn ? -1 : 1;
    } else if (aNumeric !== bNumeric) {
      // 数字标识符优先级低于字母数字标识符
      return aNumeric ? -1 : 1;
    } else if (a !== b) {
      return a < b ? -1 : 1;
    }
  }
  return 0;
}

/**
 * 比较两个版本号：a > b 返回 1，a < b 返回 -1，相等返回 0。
 * 非法版本号排在合法版本号之前（即不会被判定为更新）。
 */
export function compareVersions(a: string, b: string): number {
  const left = parseVersion(a);
  const right = parseVersion(b);
  if (!left || !right) {
    if (!left && !right) return 0;
    return left ? 1 : -1;
  }
  if (left.major !== right.major) return left.major < right.major ? -1 : 1;
  if (left.minor !== right.minor) return left.minor < right.minor ? -1 : 1;
  if (left.patch !== right.patch) return left.patch < right.patch ? -1 : 1;
  return comparePrerelease(left.prerelease, right.prerelease);
}

/** candidate 是否比 current 新。 */
export function isNewerVersion(candidate: string, current: string): boolean {
  return compareVersions(candidate, current) > 0;
}

/** 规范化版本号：去掉 v 前缀与 build metadata，保留预发布标识。 */
export function normalizeVersion(version: string): string {
  const parsed = parseVersion(version);
  if (!parsed) return version.trim().replace(/^v/i, '');
  const core = `${parsed.major}.${parsed.minor}.${parsed.patch}`;
  return parsed.prerelease.length > 0 ? `${core}-${parsed.prerelease.join('.')}` : core;
}

/** 从若干版本号中选出最高版本；忽略空值与非法版本。 */
export function pickHighestVersion(versions: readonly (string | null | undefined)[]): string | null {
  let highest: string | null = null;
  for (const candidate of versions) {
    if (typeof candidate !== 'string') continue;
    const normalized = normalizeVersion(candidate);
    if (!parseVersion(normalized)) continue;
    if (highest === null || compareVersions(normalized, highest) > 0) highest = normalized;
  }
  return highest;
}

/**
 * 解析扩展标签：必须是 `extension-v<semver>`。
 * 返回规范化版本号（如 extension-v0.1.1 → 0.1.1）；不匹配返回 null。
 */
export function parseExtensionTag(tag: string): string | null {
  if (typeof tag !== 'string') return null;
  const trimmed = tag.trim();
  if (!trimmed.startsWith(EXTENSION_TAG_PREFIX)) return null;
  const rawVersion = trimmed.slice(EXTENSION_TAG_PREFIX.length);
  if (!parseVersion(rawVersion)) return null;
  return normalizeVersion(rawVersion);
}

// ---------------------------------------------------------------------------
// GitHub Releases 解析
// ---------------------------------------------------------------------------

/**
 * 解析 GitHub Releases API 返回的数组：
 * 过滤 draft / prerelease / 非 extension-v* / 非法 semver，按版本从高到低排序。
 */
export function parseReleases(data: unknown): ExtensionRelease[] {
  if (!Array.isArray(data)) return [];
  const releases: ExtensionRelease[] = [];

  for (const entry of data) {
    if (!entry || typeof entry !== 'object') continue;
    const raw = entry as Record<string, unknown>;
    if (raw.draft === true || raw.prerelease === true) continue;
    if (typeof raw.tag_name !== 'string') continue;
    const version = parseExtensionTag(raw.tag_name);
    if (!version) continue;

    const assetsRaw = Array.isArray(raw.assets) ? raw.assets : [];
    const zipAssets: { name: string; url: string }[] = [];
    for (const asset of assetsRaw) {
      if (!asset || typeof asset !== 'object') continue;
      const a = asset as Record<string, unknown>;
      if (typeof a.name !== 'string' || typeof a.browser_download_url !== 'string') continue;
      if (!a.name.toLowerCase().endsWith('.zip')) continue;
      zipAssets.push({ name: a.name, url: a.browser_download_url });
    }
    const expectedName = `snow-english-extension-${version}.zip`.toLowerCase();
    const preferred = zipAssets.find((a) => a.name.toLowerCase() === expectedName) ?? zipAssets[0] ?? null;

    releases.push({
      version,
      tag: raw.tag_name,
      releaseUrl: typeof raw.html_url === 'string' ? raw.html_url : '',
      zipUrl: preferred ? preferred.url : null,
      zipName: preferred ? preferred.name : null,
      releaseName: typeof raw.name === 'string' && raw.name ? raw.name : null,
      publishedAt: typeof raw.published_at === 'string' ? raw.published_at : null,
      notes: typeof raw.body === 'string' ? raw.body : null,
    });
  }

  releases.sort((a, b) => compareVersions(b.version, a.version));
  return releases;
}

/** 从已解析的 release 中取 SemVer 最高者。 */
export function pickLatestRelease(releases: readonly ExtensionRelease[]): ExtensionRelease | null {
  let latest: ExtensionRelease | null = null;
  for (const release of releases) {
    if (!latest || compareVersions(release.version, latest.version) > 0) latest = release;
  }
  return latest;
}

/**
 * 调用 GitHub Releases API 并返回最新稳定扩展版本。
 * 失败抛出 UpdateCheckError（NETWORK_ERROR / TIMEOUT / HTTP_ERROR / NOT_FOUND / BAD_RESPONSE）；
 * 没有任何匹配的发布时返回 null。
 */
export async function fetchLatestExtensionRelease(
  options: FetchOptions = {},
): Promise<ExtensionRelease | null> {
  const fetchImpl: FetchLike = options.fetchImpl ?? ((input, init) => fetch(input, init));
  const timeoutMs = options.timeoutMs ?? DEFAULT_UPDATE_CHECK_TIMEOUT_MS;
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

  let response: Response;
  try {
    response = await fetchImpl(GITHUB_RELEASES_URL, {
      method: 'GET',
      headers: { Accept: 'application/vnd.github+json' },
      signal: controller.signal,
    });
  } catch (error) {
    if (external?.aborted) throw new UpdateCheckError('ABORTED', '检查更新已取消');
    if (timedOut) throw new UpdateCheckError('TIMEOUT', '检查更新超时，请稍后重试');
    throw new UpdateCheckError('NETWORK_ERROR', `无法连接 GitHub Releases：${errorMessage(error)}`);
  } finally {
    clearTimeout(timer);
    external?.removeEventListener('abort', onExternalAbort);
  }

  if (!response.ok) {
    if (response.status === 403 || response.status === 429) {
      const remaining = response.headers?.get?.('x-ratelimit-remaining');
      const hint = remaining === '0' ? '（GitHub API 匿名请求已触发限流）' : '';
      throw new UpdateCheckError(
        'HTTP_ERROR',
        `GitHub Releases 请求被拒绝（HTTP ${response.status}）${hint}，请稍后重试`,
      );
    }
    if (response.status === 404) {
      throw new UpdateCheckError('NOT_FOUND', '未找到 GitHub 仓库或 Releases');
    }
    throw new UpdateCheckError('HTTP_ERROR', `GitHub Releases 请求失败（HTTP ${response.status}）`);
  }

  let data: unknown;
  try {
    data = await response.json();
  } catch {
    throw new UpdateCheckError('BAD_RESPONSE', 'GitHub Releases 响应解析失败');
  }
  return pickLatestRelease(parseReleases(data));
}

// ---------------------------------------------------------------------------
// 合并 GitHub 结果、商店更新检查与待更新版本
// ---------------------------------------------------------------------------

export interface BuildUpdateCheckInput {
  currentVersion: string;
  release: ExtensionRelease | null;
  githubError?: string | null;
  store?: StoreUpdateCheck;
  pendingUpdateVersion?: string | null;
  checkedAt?: string;
}

/**
 * 合并三种更新来源：
 * - GitHub Releases（downloadUrl / releaseUrl / releaseName）；
 * - chrome.runtime.requestUpdateCheck 的结果（store）；
 * - chrome.runtime.onUpdateAvailable 记录的待更新版本（pendingUpdateVersion）。
 *
 * GitHub 不可用但商店/待更新版本可用时，仍返回 hasUpdate=true（回退）。
 */
export function buildUpdateCheckData(input: BuildUpdateCheckInput): UpdateCheckData {
  const currentVersion = normalizeVersion(input.currentVersion);
  const store: StoreUpdateCheck = input.store ?? { status: 'no_update' };
  const pending =
    typeof input.pendingUpdateVersion === 'string' && input.pendingUpdateVersion.trim()
      ? normalizeVersion(input.pendingUpdateVersion)
      : null;
  const release = input.release;
  const releaseVersion = release ? normalizeVersion(release.version) : null;

  const storeVersion =
    store.status === 'update_available' && typeof store.version === 'string' && store.version.trim()
      ? normalizeVersion(store.version)
      : null;
  const storeUpdateAvailable =
    store.status === 'update_available' &&
    (storeVersion === null || compareVersions(storeVersion, currentVersion) > 0);
  const pendingUpdateAvailable = pending !== null && compareVersions(pending, currentVersion) > 0;
  const releaseUpdateAvailable =
    releaseVersion !== null && compareVersions(releaseVersion, currentVersion) > 0;

  const latestVersion = pickHighestVersion([releaseVersion, pending, storeVersion]);
  const latestIsNewer =
    latestVersion !== null && compareVersions(latestVersion, currentVersion) > 0;
  // 商店返回 update_available 但没有版本号时也视为有更新。
  const hasUpdate = releaseUpdateAvailable || pendingUpdateAvailable || storeUpdateAvailable;

  return {
    currentVersion,
    latestVersion,
    latestIsNewer,
    hasUpdate,
    downloadUrl: releaseUpdateAvailable && release ? release.zipUrl : null,
    releaseUrl: releaseUpdateAvailable && release ? release.releaseUrl : null,
    releaseName: releaseUpdateAvailable && release ? release.releaseName : null,
    publishedAt: releaseUpdateAvailable && release ? release.publishedAt : null,
    checkedAt: input.checkedAt ?? new Date().toISOString(),
    store,
    pendingUpdateVersion: pending,
    storeUpdateAvailable: storeUpdateAvailable || pendingUpdateAvailable,
    githubError: input.githubError ?? null,
  };
}

export interface CheckForUpdateOptions extends FetchOptions {
  store?: StoreUpdateCheck;
  pendingUpdateVersion?: string | null;
  now?: () => Date;
}

/**
 * 检查更新：GitHub 失败不抛出，而是记录在 githubError 中，由调用方结合商店更新结果决定
 * 是返回错误还是继续展示商店更新。
 */
export async function checkForUpdate(
  currentVersion: string,
  options: CheckForUpdateOptions = {},
): Promise<UpdateCheckData> {
  const checkedAt = (options.now?.() ?? new Date()).toISOString();
  let release: ExtensionRelease | null = null;
  let githubError: string | null = null;
  try {
    release = await fetchLatestExtensionRelease(options);
  } catch (error) {
    githubError = error instanceof UpdateCheckError ? error.message : errorMessage(error);
  }
  return buildUpdateCheckData({
    currentVersion,
    release,
    githubError,
    store: options.store,
    pendingUpdateVersion: options.pendingUpdateVersion ?? null,
    checkedAt,
  });
}

// ---------------------------------------------------------------------------
// chrome.runtime.requestUpdateCheck 封装（可注入，便于测试）
// ---------------------------------------------------------------------------

export type StoreUpdateRequest = () => Promise<{ status?: string; version?: string }>;

/**
 * 调用 chrome.runtime.requestUpdateCheck（由调用方注入）并统一结果。
 * 商店安装之外的场景（unpacked）可能返回 no_update/throttled 或抛错，这里全部兜底为
 * StoreUpdateCheck，绝不抛出。
 */
export async function runStoreUpdateCheck(
  requestUpdateCheck: StoreUpdateRequest,
  timeoutMs: number = STORE_UPDATE_CHECK_TIMEOUT_MS,
): Promise<StoreUpdateCheck> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    const timeout = new Promise<never>((_, reject) => {
      timer = setTimeout(() => reject(new Error('requestUpdateCheck 超时')), timeoutMs);
    });
    const result = await Promise.race([requestUpdateCheck(), timeout]);
    const status = result?.status;
    if (status === 'update_available' || status === 'no_update' || status === 'throttled') {
      const version =
        typeof result.version === 'string' && result.version.trim() ? result.version.trim() : undefined;
      return { status: status as StoreUpdateStatus, ...(version ? { version } : {}) };
    }
    return { status: 'error', error: `未知的更新检查结果：${String(status)}` };
  } catch (error) {
    return { status: 'error', error: errorMessage(error) };
  } finally {
    if (timer !== undefined) clearTimeout(timer);
  }
}

// ---------------------------------------------------------------------------
// applyUpdate 决策（纯函数）
// ---------------------------------------------------------------------------

export interface UpdateActionInput {
  currentVersion: string;
  store?: StoreUpdateCheck | null;
  pendingUpdateVersion?: string | null;
  release?: Pick<ExtensionRelease, 'version' | 'zipUrl' | 'releaseUrl'> | null;
}

export type UpdateActionDecision =
  | { action: 'reload'; reason: 'store' | 'pending'; version: string | null }
  | { action: 'open_url'; url: string; version: string | null }
  | { action: 'none'; reason: 'no_release' };

/**
 * 决定点击“更新”后的动作：
 * - 商店更新可用（requestUpdateCheck 为 update_available 且版本更新）或已有待更新版本（onUpdateAvailable）
 *   → reload（chrome.runtime.reload()）；
 * - 否则若 GitHub 有更新版本 → open_url（优先 zip 下载地址，否则发布页）；
 * - 否则 none。
 */
export function decideUpdateAction(input: UpdateActionInput): UpdateActionDecision {
  const currentVersion = normalizeVersion(input.currentVersion);
  const store = input.store ?? null;
  const storeVersion =
    store?.status === 'update_available' && typeof store.version === 'string' && store.version.trim()
      ? normalizeVersion(store.version)
      : null;
  const storeAvailable =
    store?.status === 'update_available' &&
    (storeVersion === null || compareVersions(storeVersion, currentVersion) > 0);

  const pending =
    typeof input.pendingUpdateVersion === 'string' && input.pendingUpdateVersion.trim()
      ? normalizeVersion(input.pendingUpdateVersion)
      : null;
  const pendingAvailable = pending !== null && compareVersions(pending, currentVersion) > 0;

  if (pendingAvailable) return { action: 'reload', reason: 'pending', version: pending };
  if (storeAvailable) return { action: 'reload', reason: 'store', version: storeVersion };

  const release = input.release;
  if (release && compareVersions(release.version, currentVersion) > 0) {
    const url = release.zipUrl ?? (release.releaseUrl || null);
    if (url) return { action: 'open_url', url, version: normalizeVersion(release.version) };
  }
  return { action: 'none', reason: 'no_release' };
}
