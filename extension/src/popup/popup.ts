import {
  DEFAULT_SERVER_URL,
  PROVIDER_SHORT_LABELS,
  isServerConfigured,
} from '../shared/constants';
import {
  autoSaveStatusFromResult,
  autoSaveStatusText,
  buildAutoQuickPassage,
} from '../shared/autoSave';
import type {
  ApplyUpdateData,
  AutoSaveStatus,
  BilingualStyle,
  LastSync,
  Message,
  PageDisplay,
  PageState,
  Settings,
  Result,
  SavePassageResult,
  StatusData,
  SyncNowResult,
  TestServerResult,
  TranslatePagePayload,
  TranslateResponseData,
  UpdateCheckData,
} from '../shared/types';

/**
 * Popup：账号/同步状态、快速翻译、整页翻译（双语对照/仅译文）控制。
 * 通过 chrome.runtime.sendMessage 与 background 通信；整页翻译进度由 background 转发。
 */

function byId<T extends HTMLElement>(id: string): T {
  const element = document.getElementById(id);
  if (!element) throw new Error(`popup 缺少元素 #${id}`);
  return element as T;
}

const els = {
  version: byId<HTMLSpanElement>('version'),
  openOptions: byId<HTMLButtonElement>('open-options'),
  connectionPill: byId<HTMLSpanElement>('connection-pill'),
  loginStatus: byId<HTMLParagraphElement>('login-status'),
  serverUrl: byId<HTMLSpanElement>('server-url'),
  pendingCount: byId<HTMLSpanElement>('pending-count'),
  pendingPassages: byId<HTMLSpanElement>('pending-passages'),
  lastSync: byId<HTMLSpanElement>('last-sync'),
  syncNow: byId<HTMLButtonElement>('sync-now'),
  goLogin: byId<HTMLButtonElement>('go-login'),
  syncMessage: byId<HTMLParagraphElement>('sync-message'),
  quickInput: byId<HTMLTextAreaElement>('quick-input'),
  quickTranslate: byId<HTMLButtonElement>('quick-translate'),
  quickResult: byId<HTMLDivElement>('quick-result'),
  quickMeta: byId<HTMLParagraphElement>('quick-meta'),
  quickMessage: byId<HTMLParagraphElement>('quick-message'),
  quickAutoStatus: byId<HTMLParagraphElement>('quick-auto-status'),
  pagePill: byId<HTMLSpanElement>('page-pill'),
  pageDetail: byId<HTMLParagraphElement>('page-detail'),
  pageDisplayBilingual: byId<HTMLButtonElement>('page-display-bilingual'),
  pageDisplayOnly: byId<HTMLButtonElement>('page-display-only'),
  pageToggle: byId<HTMLInputElement>('page-toggle'),
  pageProgress: byId<HTMLDivElement>('page-progress'),
  pageProgressBar: byId<HTMLDivElement>('page-progress-bar'),
  pageTranslate: byId<HTMLButtonElement>('page-translate'),
  pageStop: byId<HTMLButtonElement>('page-stop'),
  pageRestore: byId<HTMLButtonElement>('page-restore'),
  pageAutoStatus: byId<HTMLParagraphElement>('page-auto-status'),
  pageMessage: byId<HTMLParagraphElement>('page-message'),
  updatePill: byId<HTMLSpanElement>('update-pill'),
  currentVersion: byId<HTMLSpanElement>('current-version'),
  updateInfo: byId<HTMLParagraphElement>('update-info'),
  checkUpdate: byId<HTMLButtonElement>('check-update'),
  applyUpdate: byId<HTMLButtonElement>('apply-update'),
  updateVersion: byId<HTMLSpanElement>('update-version'),
  updateMessage: byId<HTMLParagraphElement>('update-message'),
};

let activeTabId: number | null = null;
let statusData: StatusData | null = null;
let lastStatusAt = 0;
let pageState: PageState | null = null;
let pageUnavailable = false;
let pageAutoSaveObservedAt = 0;
let quickBusy = false;
let quickRequestSeq = 0;
let quickAutoSaveStatus: AutoSaveStatus = 'none';
let quickAutoSaveObservedAt = 0;
let syncing = false;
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

function setPill(element: HTMLElement, text: string, kind: 'muted' | 'ok' | 'error' | 'accent'): void {
  element.textContent = text;
  element.classList.remove('pill-muted', 'pill-ok', 'pill-error');
  if (kind === 'muted') element.classList.add('pill-muted');
  else if (kind === 'ok') element.classList.add('pill-ok');
  else if (kind === 'error') element.classList.add('pill-error');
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

function providerSummary(data: TranslateResponseData): string {
  const base = data.provider
    ? PROVIDER_SHORT_LABELS[data.provider]
    : PROVIDER_SHORT_LABELS[data.requested];
  return data.cached ? `翻译源：${base} · 来自缓存` : `翻译源：${base}`;
}

async function getActiveTabId(): Promise<number | null> {
  try {
    const tabs = await chrome.tabs.query({ active: true, currentWindow: true });
    return tabs[0]?.id ?? null;
  } catch {
    return null;
  }
}

// ---------------------------------------------------------------------------
// 账号与同步
// ---------------------------------------------------------------------------

async function refreshStatus(): Promise<void> {
  const result = await safeSend<StatusData>({ type: 'getStatus' });
  if (!result.ok) {
    els.loginStatus.textContent = '无法读取状态';
    return;
  }
  statusData = result.data;
  lastStatusAt = Date.now();
  const {
    loggedIn,
    username,
    serverUrl,
    pending,
    pendingSentences,
    pendingArticles,
    lastSync,
  } = result.data;
  els.loginStatus.textContent = loggedIn ? `已登录：${username || '未知用户'}` : '未登录';
  els.serverUrl.textContent = serverUrl;
  els.serverUrl.title = serverUrl;
  els.pendingCount.textContent = String(pending);
  els.pendingPassages.textContent = `${pendingSentences}/${pendingArticles}`;
  els.pendingPassages.title = `待同步句子 ${pendingSentences} 条、文章 ${pendingArticles} 篇`;
  els.lastSync.textContent = formatLastSync(lastSync);
  els.lastSync.title = lastSync ? new Date(lastSync.at).toLocaleString('zh-CN') : '';
  els.goLogin.textContent = loggedIn ? '账号设置' : '登录 / 注册';
  if (pageState) renderPageState();
  renderQuickAutoSaveStatus();
}

async function refreshConnection(): Promise<void> {
  if (statusData?.serverUrl === DEFAULT_SERVER_URL) {
    setPill(els.connectionPill, '未配置', 'muted');
    els.connectionPill.title = '请点击右上角设置，填写你的雪英语服务器地址';
    return;
  }
  setPill(els.connectionPill, '检测中…', 'muted');
  const result = await safeSend<TestServerResult>({ type: 'testServer' });
  if (result.ok) {
    setPill(els.connectionPill, result.data.version ? `已连接 · v${result.data.version}` : '已连接', 'ok');
    els.connectionPill.title = `服务端状态：${result.data.status}`;
  } else {
    setPill(els.connectionPill, '不可达', 'error');
    els.connectionPill.title = result.error.message;
  }
}

async function handleSyncNow(): Promise<void> {
  if (syncing) return;
  syncing = true;
  els.syncNow.disabled = true;
  const originalLabel = els.syncNow.textContent ?? '立即同步';
  els.syncNow.textContent = '同步中…';
  hideMessage(els.syncMessage);

  const result = await safeSend<SyncNowResult>({ type: 'syncNow' });
  if (result.ok) {
    const {
      synced,
      pending,
      syncedWords = 0,
      syncedPassages = 0,
      pendingWords = pending,
      pendingPassages = 0,
    } = result.data;
    const syncedParts: string[] = [];
    if (syncedWords > 0) syncedParts.push(`${syncedWords} 个单词`);
    if (syncedPassages > 0) syncedParts.push(`${syncedPassages} 个句子/文章`);
    if (synced > 0) {
      setMessage(
        els.syncMessage,
        `已同步 ${syncedParts.join('、')}，剩余 ${pendingWords} 个单词、${pendingPassages} 个句子/文章`,
        'ok',
      );
    } else if (pending === 0) {
      setMessage(els.syncMessage, '队列为空，无需同步', 'ok');
    } else {
      setMessage(
        els.syncMessage,
        `没有可同步的条目（剩余 ${pendingWords} 个单词、${pendingPassages} 个句子/文章）`,
        'muted',
      );
    }
  } else if (result.error.code === 'SERVER_NOT_CONFIGURED') {
    setMessage(els.syncMessage, '尚未配置服务器地址，内容会先暂存在本地队列', 'muted');
  } else if (result.error.code === 'NEED_LOGIN') {
    setMessage(els.syncMessage, '请先登录（点击“登录 / 注册”或右上角设置）', 'error');
  } else {
    setMessage(els.syncMessage, result.error.message, 'error');
  }

  els.syncNow.textContent = originalLabel;
  els.syncNow.disabled = false;
  syncing = false;
  await refreshStatus();
  void refreshConnection();
}

// ---------------------------------------------------------------------------
// 快速翻译
// ---------------------------------------------------------------------------

async function handleQuickTranslate(): Promise<void> {
  if (quickBusy) return;
  const text = els.quickInput.value.trim();
  if (!text) {
    setMessage(els.quickMessage, '请输入要翻译的文本', 'error');
    return;
  }
  if (text.length > 2000) {
    setMessage(els.quickMessage, '文本过长（最多 2000 字符）', 'error');
    return;
  }

  const seq = ++quickRequestSeq;
  quickAutoSaveStatus = 'none';
  quickAutoSaveObservedAt = 0;
  renderQuickAutoSaveStatus();
  quickBusy = true;
  els.quickTranslate.disabled = true;
  els.quickTranslate.textContent = '翻译中…';
  hideMessage(els.quickMessage);
  els.quickMeta.hidden = true;
  els.quickResult.hidden = false;
  els.quickResult.textContent = '翻译中…';

  const result = await safeSend<TranslateResponseData>({ type: 'translate', text, from: 'auto' });
  if (result.ok) {
    els.quickResult.textContent = result.data.text;
    els.quickMeta.hidden = false;
    els.quickMeta.textContent = providerSummary(result.data);
    void autoSaveQuickTranslation(text, result.data.text, seq);
  } else {
    els.quickResult.hidden = true;
    setMessage(els.quickMessage, `翻译失败：${result.error.message}`, 'error');
  }

  els.quickTranslate.disabled = false;
  els.quickTranslate.textContent = '翻译';
  quickBusy = false;
}

async function autoSaveQuickTranslation(
  text: string,
  translation: string,
  seq: number,
): Promise<void> {
  quickAutoSaveStatus = 'saving';
  quickAutoSaveObservedAt = 0;
  renderQuickAutoSaveStatus();
  const saved = await safeSend<SavePassageResult>({
    type: 'savePassage',
    ...buildAutoQuickPassage(text, translation),
  });
  if (seq !== quickRequestSeq) return;
  if (!saved.ok) {
    quickAutoSaveStatus = 'error';
    quickAutoSaveObservedAt = 0;
    renderQuickAutoSaveStatus();
    return;
  }
  quickAutoSaveStatus = autoSaveStatusFromResult(saved.data);
  quickAutoSaveObservedAt = quickAutoSaveStatus === 'queued' ? Date.now() : 0;
  renderQuickAutoSaveStatus();
  // 刷新待同步数；若已登录且待同步归零，queued 状态会升级为“已自动保存”。
  await refreshStatus();
}

// ---------------------------------------------------------------------------
// 整页翻译（双语对照 / 仅译文）
// ---------------------------------------------------------------------------

function isToggleOn(state: PageState): boolean {
  return state.state === 'translating' || state.translatedCount > 0;
}

function autoSaveStatusView(
  status: AutoSaveStatus,
  observedAt = 0,
): { text: string; kind: 'muted' | 'ok' | 'error' } {
  if (status === 'saved') return { text: `自动保存：${autoSaveStatusText('saved')}`, kind: 'ok' };
  if (status === 'queued') {
    // 之前暂存的内容在登录/配置服务器后由 syncNow/alarm 同步；待同步数归零时显示“已自动保存”。
    const canSync = Boolean(statusData?.loggedIn) && isServerConfigured(statusData?.serverUrl ?? '');
    if (canSync && (statusData?.pendingPassages ?? 0) === 0 && lastStatusAt >= observedAt) {
      return { text: `自动保存：${autoSaveStatusText('saved')}`, kind: 'ok' };
    }
    return { text: `自动保存：${autoSaveStatusText('queued')}`, kind: 'muted' };
  }
  if (status === 'saving') return { text: `自动保存：${autoSaveStatusText('saving')}`, kind: 'muted' };
  if (status === 'error') return { text: `自动保存：${autoSaveStatusText('error')}`, kind: 'error' };
  return { text: '自动保存：—', kind: 'muted' };
}

function renderPageAutoSaveStatus(state: PageState | null): void {
  const status = state?.autoSaveStatus ?? 'none';
  if (status === 'none') {
    setMessage(els.pageAutoStatus, '自动保存：翻译完成后自动保存', 'muted');
    return;
  }
  const view = autoSaveStatusView(status, pageAutoSaveObservedAt);
  setMessage(els.pageAutoStatus, view.text, view.kind);
}

function renderQuickAutoSaveStatus(): void {
  const view = autoSaveStatusView(quickAutoSaveStatus, quickAutoSaveObservedAt);
  setMessage(els.quickAutoStatus, view.text, view.kind);
}

function selectedPageDisplay(): PageDisplay {
  return pageState?.display ?? statusData?.settings.pageDisplay ?? 'bilingual';
}

function renderPageDisplayButtons(display: PageDisplay, disabled = false): void {
  els.pageDisplayBilingual.setAttribute('aria-pressed', String(display === 'bilingual'));
  els.pageDisplayOnly.setAttribute('aria-pressed', String(display === 'translationOnly'));
  els.pageDisplayBilingual.disabled = disabled;
  els.pageDisplayOnly.disabled = disabled;
}

function renderPageState(): void {
  if (pageUnavailable || !pageState) {
    setPill(els.pagePill, '不可用', 'muted');
    els.pageDetail.textContent = '当前页面不支持整页翻译（浏览器内置页面、扩展商店等除外）';
    els.pageProgress.hidden = true;
    els.pageToggle.checked = false;
    els.pageToggle.disabled = true;
    els.pageTranslate.textContent = '翻译整页';
    els.pageTranslate.disabled = true;
    els.pageStop.disabled = true;
    els.pageRestore.disabled = true;
    renderPageDisplayButtons(selectedPageDisplay(), true);
    setMessage(els.pageAutoStatus, '自动保存：—', 'muted');
    return;
  }

  const state = pageState;
  const styleLabel = state.style === 'inline' ? '行内追加' : '原文下方';
  const display: PageDisplay = state.display ?? statusData?.settings.pageDisplay ?? 'bilingual';
  const displayLabel = display === 'translationOnly' ? '仅译文' : '双语对照';
  renderPageDisplayButtons(display);
  renderPageAutoSaveStatus(state);
  els.pageToggle.disabled = false;
  els.pageToggle.checked = isToggleOn(state);
  els.pageProgress.hidden = state.state !== 'translating';
  els.pageProgressBar.style.width =
    state.total > 0 ? `${Math.round((Math.min(state.done, state.total) / state.total) * 100)}%` : '0%';

  switch (state.state) {
    case 'idle':
      setPill(els.pagePill, '未翻译', 'muted');
      els.pageDetail.textContent =
        display === 'translationOnly'
          ? '译文将替换原文显示（仅译文，并发 3 段）'
          : `译文将显示在${styleLabel}（双语对照，并发 3 段，可在设置中修改样式）`;
      els.pageTranslate.textContent = '翻译整页';
      els.pageTranslate.disabled = false;
      els.pageStop.disabled = true;
      els.pageRestore.disabled = state.translatedCount === 0;
      break;
    case 'translating':
      setPill(els.pagePill, '翻译中', 'accent');
      els.pageDetail.textContent = `已完成 ${state.done}/${state.total} 段${state.failed > 0 ? ` · 失败 ${state.failed}` : ''}`;
      els.pageTranslate.textContent = '翻译中…';
      els.pageTranslate.disabled = true;
      els.pageStop.disabled = false;
      els.pageRestore.disabled = false;
      break;
    case 'translated':
      setPill(els.pagePill, '已翻译', 'ok');
      els.pageDetail.textContent = `已翻译 ${state.translatedCount} 段${state.failed > 0 ? ` · 失败 ${state.failed}` : ''}（${displayLabel}${display === 'bilingual' ? ` · ${styleLabel}` : ''}）`;
      els.pageTranslate.textContent = '重新翻译';
      els.pageTranslate.disabled = false;
      els.pageStop.disabled = true;
      els.pageRestore.disabled = state.translatedCount === 0;
      break;
    case 'stopped':
      setPill(els.pagePill, '已停止', 'muted');
      els.pageDetail.textContent = `已停止：完成 ${state.done}/${state.total} 段${state.failed > 0 ? ` · 失败 ${state.failed}` : ''}`;
      els.pageTranslate.textContent = '继续翻译';
      els.pageTranslate.disabled = false;
      els.pageStop.disabled = true;
      els.pageRestore.disabled = state.translatedCount === 0;
      break;
  }

}

async function refreshPageState(): Promise<void> {
  if (activeTabId === null) {
    pageUnavailable = true;
    pageState = null;
    renderPageState();
    return;
  }
  const result = await safeSend<PageState>({ type: 'pageState', tabId: activeTabId });
  if (result.ok) {
    pageUnavailable = false;
    pageState = result.data;
    pageAutoSaveObservedAt = 0;
    hideMessage(els.pageMessage);
  } else {
    pageUnavailable = true;
    pageState = null;
    pageAutoSaveObservedAt = 0;
  }
  renderPageState();
}

async function handlePageTranslate(): Promise<void> {
  if (activeTabId === null) return;
  hideMessage(els.pageMessage);
  const force = pageState?.state === 'translated';
  els.pageTranslate.disabled = true;
  const result = await safeSend<TranslatePagePayload>({
    type: 'translatePage',
    tabId: activeTabId,
    force,
    display: selectedPageDisplay(),
  });
  if (!result.ok) {
    setMessage(els.pageMessage, result.error.message, 'error');
    renderPageState();
    return;
  }
  pageUnavailable = false;
  pageState = result.data.state;
  pageAutoSaveObservedAt = 0;
  renderPageState();
  if (!result.data.started) {
    if (result.data.reason === 'NO_BLOCKS') {
      setMessage(els.pageMessage, '没有找到可翻译的段落（可能已全部翻译或页面没有可译内容）', 'muted');
    } else if (result.data.reason === 'BUSY') {
      setMessage(els.pageMessage, '正在翻译中，请稍候…', 'muted');
    }
  }
}

async function handlePageToggle(): Promise<void> {
  if (activeTabId === null) return;
  const enabled = els.pageToggle.checked;
  hideMessage(els.pageMessage);

  if (enabled) {
    // 打开开关：开始（或继续）整页翻译；若当前已是已翻译状态则重新翻译。
    const force = pageState?.state === 'translated';
    els.pageToggle.disabled = true;
    const result = await safeSend<TranslatePagePayload>({
      type: 'translatePage',
      tabId: activeTabId,
      force,
      display: selectedPageDisplay(),
    });
    if (!result.ok) {
      setMessage(els.pageMessage, result.error.message, 'error');
      renderPageState();
      return;
    }
    pageUnavailable = false;
    pageState = result.data.state;
    pageAutoSaveObservedAt = 0;
    renderPageState();
    if (!result.data.started) {
      if (result.data.reason === 'NO_BLOCKS') {
        setMessage(els.pageMessage, '没有找到可翻译的段落（可能已全部翻译或页面没有可译内容）', 'muted');
      } else if (result.data.reason === 'BUSY') {
        setMessage(els.pageMessage, '正在翻译中，请稍候…', 'muted');
      }
    }
    return;
  }

  // 关闭开关：恢复原文。
  const result = await safeSend<{ restored: boolean }>({ type: 'restorePage', tabId: activeTabId });
  if (!result.ok) {
    setMessage(els.pageMessage, result.error.message, 'error');
    renderPageState();
    return;
  }
  const style: BilingualStyle = pageState?.style ?? statusData?.settings.bilingualStyle ?? 'below';
  pageState = {
    state: 'idle',
    done: 0,
    total: 0,
    failed: 0,
    style,
    display: selectedPageDisplay(),
    translatedCount: 0,
    autoSaveStatus: 'none',
  };
  pageAutoSaveObservedAt = 0;
  pageUnavailable = false;
  renderPageState();
}

async function handlePageDisplayChange(display: PageDisplay): Promise<void> {
  if (activeTabId === null) return;
  hideMessage(els.pageMessage);
  const saved = await safeSend<Settings>({ type: 'saveSettings', settings: { pageDisplay: display } });
  if (!saved.ok) {
    setMessage(els.pageMessage, saved.error.message, 'error');
    return;
  }
  if (statusData) statusData = { ...statusData, settings: saved.data };
  if (pageUnavailable) {
    renderPageState();
    return;
  }
  if (!pageState) {
    await refreshPageState();
    return;
  }
  const hasTranslation = pageState.state !== 'idle' || pageState.translatedCount > 0;
  if (hasTranslation) {
    const result = await safeSend<TranslatePagePayload>({
      type: 'translatePage',
      tabId: activeTabId,
      force: true,
      display,
    });
    if (!result.ok) {
      setMessage(els.pageMessage, result.error.message, 'error');
      renderPageState();
      return;
    }
    pageUnavailable = false;
    pageState = result.data.state;
    pageAutoSaveObservedAt = 0;
    renderPageState();
    return;
  }
  if (pageState) pageState = { ...pageState, display };
  renderPageState();
}

async function handlePageStop(): Promise<void> {
  if (activeTabId === null) return;
  const result = await safeSend<{ stopped: boolean }>({ type: 'stopPage', tabId: activeTabId });
  if (!result.ok) {
    setMessage(els.pageMessage, result.error.message, 'error');
    return;
  }
  if (pageState) {
    pageState = { ...pageState, state: 'stopped' };
    renderPageState();
  }
}

async function handlePageRestore(): Promise<void> {
  if (activeTabId === null) return;
  hideMessage(els.pageMessage);
  const result = await safeSend<{ restored: boolean }>({ type: 'restorePage', tabId: activeTabId });
  if (!result.ok) {
    setMessage(els.pageMessage, result.error.message, 'error');
    return;
  }
  const style: BilingualStyle =
    pageState?.style ?? statusData?.settings.bilingualStyle ?? 'below';
  pageState = {
    state: 'idle',
    done: 0,
    total: 0,
    failed: 0,
    style,
    display: selectedPageDisplay(),
    translatedCount: 0,
    autoSaveStatus: 'none',
  };
  pageAutoSaveObservedAt = 0;
  pageUnavailable = false;
  renderPageState();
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
    els.applyUpdate.hidden = false;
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

  els.applyUpdate.hidden = true;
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
  els.checkUpdate.disabled = true;
  els.checkUpdate.textContent = '检查中…';
  els.applyUpdate.hidden = true;
  hideMessage(els.updateMessage);
  setPill(els.updatePill, '检查中…', 'muted');

  const result = await safeSend<UpdateCheckData>({ type: 'checkUpdate' });
  els.checkUpdate.disabled = false;
  els.checkUpdate.textContent = '检查更新';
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
  els.applyUpdate.disabled = true;
  hideMessage(els.updateMessage);
  setMessage(els.updateMessage, '正在准备更新…', 'muted');

  const result = await safeSend<ApplyUpdateData>({ type: 'applyUpdate' });
  if (!result.ok) {
    els.applyUpdate.disabled = false;
    setMessage(els.updateMessage, result.error.message, 'error');
    updateBusy = false;
    return;
  }

  if (result.data.action === 'reload') {
    setMessage(els.updateMessage, '正在重新加载扩展以完成更新…', 'ok');
    // 扩展通常会立即重新加载并关闭 popup；若没有发生，稍后恢复按钮。
    window.setTimeout(() => {
      els.applyUpdate.disabled = false;
      updateBusy = false;
    }, 2000);
    return;
  }

  setMessage(els.updateMessage, '已打开下载/发布页：下载新版本后按说明更新。', 'ok');
  els.applyUpdate.disabled = false;
  updateBusy = false;
}

// ---------------------------------------------------------------------------
// 事件与初始化
// ---------------------------------------------------------------------------

function openSettings(hash = ''): void {
  const url = `${chrome.runtime.getURL('options.html')}${hash}`;
  void chrome.tabs.create({ url });
}

function handleRuntimeMessage(rawMessage: unknown): boolean {
  const message = rawMessage as Message;
  if (!message || typeof message !== 'object') return false;
  if (message.type !== 'pageProgress') return false;
  if (typeof message.tabId !== 'number' || message.tabId !== activeTabId) return false;

  const previous = pageState;
  const previousAuto = previous?.autoSaveStatus ?? 'none';
  const nextAuto = message.autoSaveStatus ?? previousAuto;
  if (nextAuto === 'queued' && previousAuto !== 'queued') {
    pageAutoSaveObservedAt = Date.now();
  } else if (nextAuto !== 'queued') {
    pageAutoSaveObservedAt = 0;
  }
  pageState = {
    state: message.state,
    done: message.done,
    total: message.total,
    failed: message.failed,
    style: message.style ?? previous?.style ?? statusData?.settings.bilingualStyle ?? 'below',
    display: message.display ?? previous?.display ?? statusData?.settings.pageDisplay ?? 'bilingual',
    translatedCount:
      message.translatedCount ?? (message.state === 'idle' ? 0 : (previous?.translatedCount ?? 0)),
    autoSaveStatus: nextAuto,
  };
  pageUnavailable = false;
  renderPageState();
  if ((nextAuto === 'saved' || nextAuto === 'queued') && nextAuto !== previousAuto) {
    void refreshStatus();
  }
  return false;
}

function bindEvents(): void {
  els.openOptions.addEventListener('click', () => openSettings());
  els.goLogin.addEventListener('click', () => openSettings('#account'));
  els.syncNow.addEventListener('click', () => {
    void handleSyncNow();
  });
  els.quickTranslate.addEventListener('click', () => {
    void handleQuickTranslate();
  });
  els.quickInput.addEventListener('keydown', (event) => {
    if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
      event.preventDefault();
      void handleQuickTranslate();
    }
  });
  els.pageToggle.addEventListener('change', () => {
    void handlePageToggle();
  });
  els.pageTranslate.addEventListener('click', () => {
    void handlePageTranslate();
  });
  els.pageStop.addEventListener('click', () => {
    void handlePageStop();
  });
  els.pageRestore.addEventListener('click', () => {
    void handlePageRestore();
  });
  els.pageDisplayBilingual.addEventListener('click', () => {
    void handlePageDisplayChange('bilingual');
  });
  els.pageDisplayOnly.addEventListener('click', () => {
    void handlePageDisplayChange('translationOnly');
  });
  els.checkUpdate.addEventListener('click', () => {
    void handleCheckUpdate();
  });
  els.applyUpdate.addEventListener('click', () => {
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
  bindEvents();
  chrome.runtime.onMessage.addListener(handleRuntimeMessage);
  activeTabId = await getActiveTabId();
  await refreshStatus();
  await refreshPageState();
  void refreshConnection();
}

void init();
