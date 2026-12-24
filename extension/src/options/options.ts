import {
  DEFAULT_SETTINGS,
  LANG_LABELS,
  PROVIDER_LABELS,
  PROVIDER_SETTINGS,
  TARGET_LANGS,
  isValidServerUrl,
  normalizeServerUrl,
} from '../shared/constants';
import type {
  ApplyUpdateData,
  BilingualStyle,
  ChangePasswordResult,
  LastSync,
  LoginResult,
  Message,
  PageDisplay,
  PendingRegistrationResult,
  ProviderSetting,
  Result,
  Settings,
  StatusData,
  TargetLang,
  TestServerResult,
  UpdateCheckData,
} from '../shared/types';

/**
 * 设置页：服务器与账号（登录/注册/退出/测试连接）、翻译设置、同步状态。
 * 所有读写都通过 background 消息完成，保证设置修改后 alarm 等后台状态同步更新。
 */

function byId<T extends HTMLElement>(id: string): T {
  const element = document.getElementById(id);
  if (!element) throw new Error(`options 缺少元素 #${id}`);
  return element as T;
}

const els = {
  version: byId<HTMLSpanElement>('version'),
  accountPill: byId<HTMLSpanElement>('account-pill'),
  accountStatus: byId<HTMLParagraphElement>('account-status'),
  serverUrl: byId<HTMLInputElement>('server-url'),
  username: byId<HTMLInputElement>('username'),
  password: byId<HTMLInputElement>('password'),
  loginBtn: byId<HTMLButtonElement>('login-btn'),
  registerBtn: byId<HTMLButtonElement>('register-btn'),
  testServerBtn: byId<HTMLButtonElement>('test-server-btn'),
  logoutBtn: byId<HTMLButtonElement>('logout-btn'),
  changePasswordPanel: byId<HTMLDivElement>('change-password-panel'),
  currentPassword: byId<HTMLInputElement>('current-password'),
  newPassword: byId<HTMLInputElement>('new-password'),
  confirmPassword: byId<HTMLInputElement>('confirm-password'),
  changePasswordBtn: byId<HTMLButtonElement>('change-password-btn'),
  passwordMessage: byId<HTMLParagraphElement>('password-message'),
  authMessage: byId<HTMLParagraphElement>('auth-message'),
  connectionMessage: byId<HTMLParagraphElement>('connection-message'),
  pendingCount: byId<HTMLSpanElement>('pending-count'),
  pendingPassages: byId<HTMLSpanElement>('pending-passages'),
  lastSync: byId<HTMLSpanElement>('last-sync'),
  targetLang: byId<HTMLSelectElement>('target-lang'),
  provider: byId<HTMLSelectElement>('provider'),
  bilingualStyle: byId<HTMLSelectElement>('bilingual-style'),
  pageDisplay: byId<HTMLSelectElement>('page-display'),
  syncInterval: byId<HTMLInputElement>('sync-interval'),
  selectionButton: byId<HTMLInputElement>('selection-button'),
  saveSettingsBtn: byId<HTMLButtonElement>('save-settings-btn'),
  resetSettingsBtn: byId<HTMLButtonElement>('reset-settings-btn'),
  settingsMessage: byId<HTMLParagraphElement>('settings-message'),
  updatePill: byId<HTMLSpanElement>('update-pill'),
  currentVersion: byId<HTMLSpanElement>('current-version'),
  updateInfo: byId<HTMLParagraphElement>('update-info'),
  checkUpdateBtn: byId<HTMLButtonElement>('check-update-btn'),
  applyUpdateBtn: byId<HTMLButtonElement>('apply-update-btn'),
  updateVersion: byId<HTMLSpanElement>('update-version'),
  updateMessage: byId<HTMLParagraphElement>('update-message'),
};

let statusData: StatusData | null = null;
let authBusy = false;
let passwordBusy = false;
let savingSettings = false;
let updateBusy = false;

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

async function safeSend<T>(message: Message): Promise<Result<T>> {
  try {
    const response = (await chrome.runtime.sendMessage(message)) as Result<T> | undefined;
    if (response && typeof response === 'object' && typeof (response as { ok?: unknown }).ok === 'boolean') {
      return response as Result<T>;
    }
    return { ok: false, error: { code: 'NO_RESPONSE', message: '扩展后台没有响应' } };
  } catch (error) {
    return {
      ok: false,
      error: { code: 'NO_RESPONSE', message: `无法连接扩展后台：${errorMessage(error)}` },
    };
  }
}

function setMessage(
  element: HTMLElement,
  text: string,
  kind: 'muted' | 'ok' | 'error' = 'muted',
): void {
  if (!text) {
    hideMessage(element);
    return;
  }
  element.textContent = text;
  element.hidden = false;
  element.classList.remove('message-error', 'message-ok');
  if (kind === 'error') element.classList.add('message-error');
  else if (kind === 'ok') element.classList.add('message-ok');
}

function setPill(element: HTMLElement, text: string, kind: 'muted' | 'ok' | 'error' | 'accent'): void {
  element.textContent = text;
  element.classList.remove('pill-muted', 'pill-ok', 'pill-error');
  if (kind === 'muted') element.classList.add('pill-muted');
  else if (kind === 'ok') element.classList.add('pill-ok');
  else if (kind === 'error') element.classList.add('pill-error');
}

function hideMessage(element: HTMLElement): void {
  element.hidden = true;
  element.textContent = '';
  element.classList.remove('message-error', 'message-ok');
}

function formatShortTime(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return '—';
  const now = new Date();
  const pad = (value: number): string => String(value).padStart(2, '0');
  const time = `${pad(date.getHours())}:${pad(date.getMinutes())}`;
  if (date.toDateString() === now.toDateString()) return `今天 ${time}`;
  return `${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${time}`;
}

function formatLastSync(lastSync: LastSync | null): string {
  if (!lastSync) return '—';
  const time = formatShortTime(lastSync.at);
  if (!lastSync.ok) return lastSync.error === 'NEED_LOGIN' ? `${time} · 需登录` : `${time} · 失败`;
  if (typeof lastSync.synced === 'number' && lastSync.synced > 0) return `${time} · ${lastSync.synced} 条`;
  return time;
}

function populateSelects(): void {
  for (const lang of TARGET_LANGS) {
    const option = document.createElement('option');
    option.value = lang;
    option.textContent = LANG_LABELS[lang];
    els.targetLang.append(option);
  }
  for (const provider of PROVIDER_SETTINGS) {
    const option = document.createElement('option');
    option.value = provider;
    option.textContent = PROVIDER_LABELS[provider];
    els.provider.append(option);
  }
}

function fillForm(settings: Settings): void {
  els.serverUrl.value = settings.serverUrl;
  els.targetLang.value = settings.targetLang;
  els.provider.value = settings.provider;
  els.bilingualStyle.value = settings.bilingualStyle;
  els.pageDisplay.value = settings.pageDisplay;
  els.syncInterval.value = String(settings.syncIntervalMin);
  els.selectionButton.checked = settings.selectionButton;
}

// ---------------------------------------------------------------------------
// 状态
// ---------------------------------------------------------------------------

async function refreshStatus(prefill = false): Promise<void> {
  const result = await safeSend<StatusData>({ type: 'getStatus' });
  if (!result.ok) {
    setMessage(els.authMessage, `无法读取状态：${result.error.message}`, 'error');
    return;
  }
  statusData = result.data;
  const {
    loggedIn,
    username,
    pending,
    pendingSentences,
    pendingArticles,
    lastSync,
    serverUrl,
    settings,
  } = result.data;

  els.accountStatus.textContent = loggedIn
    ? `已登录：${username || '未知用户'}（${serverUrl}）`
    : '未登录。登录后，收藏的单词会自动同步到你的雪英语账号。';
  els.accountPill.textContent = loggedIn ? '已登录' : '未登录';
  els.accountPill.classList.remove('pill-muted', 'pill-ok', 'pill-error');
  els.accountPill.classList.add(loggedIn ? 'pill-ok' : 'pill-muted');
  els.logoutBtn.hidden = !loggedIn;
  els.changePasswordPanel.hidden = !loggedIn;
  if (!loggedIn) hideMessage(els.passwordMessage);
  els.pendingCount.textContent = String(pending);
  els.pendingPassages.textContent = `${pendingSentences}/${pendingArticles}`;
  els.pendingPassages.title = `待同步句子 ${pendingSentences} 条、文章 ${pendingArticles} 篇`;
  els.lastSync.textContent = formatLastSync(lastSync);
  els.lastSync.title = lastSync ? new Date(lastSync.at).toLocaleString('zh-CN') : '';

  if (prefill) fillForm(settings);
}

// ---------------------------------------------------------------------------
// 登录 / 注册 / 退出 / 测试连接
// ---------------------------------------------------------------------------

interface Credentials {
  username: string;
  password: string;
  serverUrl: string;
}

function validateCredentials(): Credentials | null {
  const rawServerUrl = els.serverUrl.value.trim();
  if (!isValidServerUrl(rawServerUrl)) {
    setMessage(els.authMessage, '服务器地址无效，请以 http:// 或 https:// 开头', 'error');
    els.serverUrl.focus();
    return null;
  }
  const username = els.username.value.trim();
  if (!/^[A-Za-z0-9_]{3,32}$/.test(username)) {
    setMessage(els.authMessage, '用户名需为 3–32 位字母、数字或下划线', 'error');
    els.username.focus();
    return null;
  }
  const password = els.password.value;
  if (password.length < 8 || password.length > 128) {
    setMessage(els.authMessage, '密码长度需为 8–128 位', 'error');
    els.password.focus();
    return null;
  }
  return { username, password, serverUrl: normalizeServerUrl(rawServerUrl) };
}

function setAuthBusy(busy: boolean): void {
  authBusy = busy;
  els.loginBtn.disabled = busy;
  els.registerBtn.disabled = busy;
  els.logoutBtn.disabled = busy;
  els.testServerBtn.disabled = busy;
}

async function handleAuth(kind: 'login' | 'register'): Promise<void> {
  if (authBusy) return;
  const credentials = validateCredentials();
  if (!credentials) return;

  setAuthBusy(true);
  hideMessage(els.authMessage);
  hideMessage(els.connectionMessage);

  const result =
    kind === 'login'
      ? await safeSend<LoginResult>({ type: 'login', ...credentials })
      : await safeSend<LoginResult | PendingRegistrationResult>({ type: 'register', ...credentials });

  setAuthBusy(false);
  if (!result.ok) {
    setMessage(els.authMessage, `${kind === 'login' ? '登录' : '注册'}失败：${result.error.message}`, 'error');
    return;
  }

  els.password.value = '';
  els.serverUrl.value = result.data.serverUrl;
  if (!result.data.loggedIn) {
    // 注册模式为 approval：账号已创建，等待管理员审核。
    setMessage(els.authMessage, `注册成功：${result.data.username}。${result.data.message}`, 'ok');
    await refreshStatus();
    return;
  }
  const base = kind === 'login' ? '登录成功' : '注册成功并已登录';
  const warning = result.data.warning ? `。${result.data.warning}` : '';
  setMessage(els.authMessage, `${base}：${result.data.username}${warning}`, 'ok');
  await refreshStatus();
  // 登录后后台会异步触发同步，稍后再刷新一次待同步数量与最近同步时间。
  window.setTimeout(() => {
    void refreshStatus();
  }, 1500);
}

async function handleLogout(): Promise<void> {
  if (authBusy) return;
  setAuthBusy(true);
  const result = await safeSend<{ loggedIn: boolean }>({ type: 'logout' });
  setAuthBusy(false);
  if (!result.ok) {
    setMessage(els.authMessage, `退出登录失败：${result.error.message}`, 'error');
    return;
  }
  hideMessage(els.connectionMessage);
  setMessage(els.authMessage, '已退出登录；本地待同步队列仍保留，重新登录后会自动同步。', 'ok');
  await refreshStatus();
}

async function handleTestServer(): Promise<void> {
  const raw = els.serverUrl.value.trim();
  if (!isValidServerUrl(raw)) {
    setMessage(els.connectionMessage, '服务器地址无效，请以 http:// 或 https:// 开头', 'error');
    els.serverUrl.focus();
    return;
  }
  const original = els.testServerBtn.textContent ?? '测试连接';
  els.testServerBtn.disabled = true;
  els.testServerBtn.textContent = '测试中…';
  setMessage(els.connectionMessage, '正在连接服务器…', 'muted');

  const result = await safeSend<TestServerResult>({ type: 'testServer', serverUrl: raw });
  els.testServerBtn.disabled = false;
  els.testServerBtn.textContent = original;
  if (result.ok) {
    const version = result.data.version ? `，版本 v${result.data.version}` : '';
    setMessage(els.connectionMessage, `连接成功：服务端状态 ${result.data.status}${version}`, 'ok');
  } else {
    setMessage(els.connectionMessage, `连接失败：${result.error.message}`, 'error');
  }
}

// ---------------------------------------------------------------------------
// 设置
// ---------------------------------------------------------------------------

function readForm(): { settings?: Partial<Settings>; error?: string } {
  const rawServerUrl = els.serverUrl.value.trim();
  if (!isValidServerUrl(rawServerUrl)) {
    return { error: '服务器地址无效，请以 http:// 或 https:// 开头' };
  }
  const intervalText = els.syncInterval.value.trim();
  const interval = Number(intervalText);
  if (!Number.isInteger(interval) || interval < 1 || interval > 1440) {
    return { error: '同步间隔需为 1–1440 之间的整数' };
  }
  const settings: Partial<Settings> = {
    serverUrl: normalizeServerUrl(rawServerUrl),
    targetLang: els.targetLang.value as TargetLang,
    provider: els.provider.value as ProviderSetting,
    bilingualStyle: els.bilingualStyle.value as BilingualStyle,
    pageDisplay: els.pageDisplay.value as PageDisplay,
    syncIntervalMin: interval,
    selectionButton: els.selectionButton.checked,
  };
  return { settings };
}

async function saveForm(source: 'save' | 'reset'): Promise<void> {
  if (savingSettings) return;
  const { settings, error } = readForm();
  if (error || !settings) {
    setMessage(els.settingsMessage, error ?? '设置无效', 'error');
    return;
  }

  const wasLoggedIn = Boolean(statusData?.loggedIn);
  const previousServerUrl = statusData?.serverUrl;
  savingSettings = true;
  els.saveSettingsBtn.disabled = true;
  const result = await safeSend<Settings>({ type: 'saveSettings', settings });
  savingSettings = false;
  els.saveSettingsBtn.disabled = false;

  if (!result.ok) {
    setMessage(els.settingsMessage, `保存失败：${result.error.message}`, 'error');
    return;
  }

  fillForm(result.data);
  await refreshStatus();
  const serverChanged =
    typeof previousServerUrl === 'string' && previousServerUrl !== result.data.serverUrl;
  const base = source === 'reset' ? '已恢复默认设置' : '设置已保存';
  const suffix = serverChanged && wasLoggedIn ? '；服务器地址已更改，已退出登录，请重新登录' : '';
  setMessage(els.settingsMessage, `${base}${suffix}`, 'ok');
}

async function handleReset(): Promise<void> {
  fillForm(DEFAULT_SETTINGS);
  await saveForm('reset');
}

// ---------------------------------------------------------------------------
// 版本与更新
// ---------------------------------------------------------------------------

function renderUpdateCheck(data: UpdateCheckData): void {
  els.currentVersion.textContent = data.currentVersion;
  els.version.textContent = data.currentVersion;
  const latest = data.latestVersion;

  if (data.hasUpdate) {
    setPill(els.updatePill, '有新版本', 'accent');
    const storeHint = data.storeUpdateAvailable ? ' · 商店更新已就绪' : '';
    if (data.latestIsNewer && latest !== null) {
      els.updateInfo.textContent = `发现新版本 v${latest}（当前 v${data.currentVersion}）${storeHint}`;
      els.updateVersion.textContent = `v${latest}`;
    } else {
      els.updateInfo.textContent = `发现新版本（当前 v${data.currentVersion}）${storeHint}`;
      els.updateVersion.textContent = '新版本';
    }
    els.applyUpdateBtn.hidden = false;
    if (data.githubError) {
      setMessage(
        els.updateMessage,
        `GitHub 检查失败：${data.githubError}（将使用商店更新）`,
        'muted',
      );
    } else if (data.storeUpdateAvailable) {
      setMessage(els.updateMessage, '点击“更新”将重新加载扩展以完成商店更新。', 'ok');
    } else if (data.releaseName) {
      setMessage(els.updateMessage, `最新发布：${data.releaseName}`, 'ok');
    } else {
      setMessage(els.updateMessage, '点击“更新”下载新版本。', 'ok');
    }
    return;
  }

  els.applyUpdateBtn.hidden = true;
  if (latest === null) {
    setPill(els.updatePill, '无发布版本', 'muted');
    els.updateInfo.textContent = '未找到已发布的扩展版本（extension-v*）。';
    hideMessage(els.updateMessage);
    return;
  }
  setPill(els.updatePill, '已是最新', 'ok');
  els.updateInfo.textContent = `当前已是最新版本（v${data.currentVersion}）。`;
  hideMessage(els.updateMessage);
}

async function handleCheckUpdate(): Promise<void> {
  if (updateBusy) return;
  updateBusy = true;
  els.checkUpdateBtn.disabled = true;
  els.checkUpdateBtn.textContent = '检查中…';
  els.applyUpdateBtn.hidden = true;
  hideMessage(els.updateMessage);
  setPill(els.updatePill, '检查中…', 'muted');

  const result = await safeSend<UpdateCheckData>({ type: 'checkUpdate' });
  els.checkUpdateBtn.disabled = false;
  els.checkUpdateBtn.textContent = '检查更新';
  if (!result.ok) {
    setPill(els.updatePill, '检查失败', 'error');
    els.updateInfo.textContent = '无法检查更新。';
    setMessage(els.updateMessage, result.error.message, 'error');
    updateBusy = false;
    return;
  }
  renderUpdateCheck(result.data);
  updateBusy = false;
}

async function handleApplyUpdate(): Promise<void> {
  if (updateBusy) return;
  updateBusy = true;
  els.applyUpdateBtn.disabled = true;
  hideMessage(els.updateMessage);
  setMessage(els.updateMessage, '正在准备更新…', 'muted');

  const result = await safeSend<ApplyUpdateData>({ type: 'applyUpdate' });
  if (!result.ok) {
    els.applyUpdateBtn.disabled = false;
    setMessage(els.updateMessage, result.error.message, 'error');
    updateBusy = false;
    return;
  }

  if (result.data.action === 'reload') {
    setMessage(els.updateMessage, '正在重新加载扩展以完成更新…', 'ok');
    // 扩展通常会立即重新加载并关闭当前页面；若没有发生，稍后恢复按钮。
    window.setTimeout(() => {
      els.applyUpdateBtn.disabled = false;
      updateBusy = false;
    }, 2000);
    return;
  }

  setMessage(
    els.updateMessage,
    '已打开下载/发布页。请下载新版本 zip 并解压覆盖当前扩展目录，然后在 chrome://extensions 点击“重新加载”（不要删除扩展）。',
    'ok',
  );
  els.applyUpdateBtn.disabled = false;
  updateBusy = false;
}

// ---------------------------------------------------------------------------
// 初始化
// ---------------------------------------------------------------------------

/** 修改密码：需要已登录；成功后后台已保存服务端返回的新 token（旧 token 立即失效）。 */
async function handleChangePassword(): Promise<void> {
  if (passwordBusy || authBusy) return;
  const currentPassword = els.currentPassword.value;
  const newPassword = els.newPassword.value;
  const confirmPassword = els.confirmPassword.value;
  if (!currentPassword) {
    setMessage(els.passwordMessage, '请输入当前密码', 'error');
    els.currentPassword.focus();
    return;
  }
  if (newPassword.length < 8 || newPassword.length > 128) {
    setMessage(els.passwordMessage, '新密码长度需为 8–128 位', 'error');
    els.newPassword.focus();
    return;
  }
  if (newPassword !== confirmPassword) {
    setMessage(els.passwordMessage, '两次输入的新密码不一致', 'error');
    els.confirmPassword.focus();
    return;
  }

  passwordBusy = true;
  els.changePasswordBtn.disabled = true;
  hideMessage(els.passwordMessage);
  const result = await safeSend<ChangePasswordResult>({
    type: 'changePassword',
    currentPassword,
    newPassword,
  });
  passwordBusy = false;
  els.changePasswordBtn.disabled = false;
  if (!result.ok) {
    setMessage(els.passwordMessage, `修改密码失败：${result.error.message}`, 'error');
    return;
  }
  els.currentPassword.value = '';
  els.newPassword.value = '';
  els.confirmPassword.value = '';
  setMessage(els.passwordMessage, '密码已修改', 'ok');
}

function bindEvents(): void {
  els.loginBtn.addEventListener('click', () => {
    void handleAuth('login');
  });
  els.registerBtn.addEventListener('click', () => {
    void handleAuth('register');
  });
  els.logoutBtn.addEventListener('click', () => {
    void handleLogout();
  });
  els.testServerBtn.addEventListener('click', () => {
    void handleTestServer();
  });
  els.changePasswordBtn.addEventListener('click', () => {
    void handleChangePassword();
  });
  els.saveSettingsBtn.addEventListener('click', () => {
    void saveForm('save');
  });
  els.resetSettingsBtn.addEventListener('click', () => {
    void handleReset();
  });
  els.password.addEventListener('keydown', (event) => {
    if (event.key === 'Enter') {
      event.preventDefault();
      void handleAuth('login');
    }
  });
  els.checkUpdateBtn.addEventListener('click', () => {
    void handleCheckUpdate();
  });
  els.applyUpdateBtn.addEventListener('click', () => {
    void handleApplyUpdate();
  });
}

async function init(): Promise<void> {
  try {
    const version = chrome.runtime.getManifest().version;
    els.version.textContent = version;
    els.currentVersion.textContent = version;
    els.updatePill.textContent = `v${version}`;
  } catch {
    // 忽略版本读取失败
  }
  populateSelects();
  bindEvents();
  await refreshStatus(true);
  if (location.hash === '#account') {
    document.getElementById('account')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    if (!els.username.value) els.username.focus();
    else els.serverUrl.focus();
  }
}

void init();
