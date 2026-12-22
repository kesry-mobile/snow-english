import contentCss from './content.css';
import {
  DEFAULT_SETTINGS,
  MAX_TEXT_LENGTH,
  PAGE_TRANSLATE_CONCURRENCY,
  PROVIDER_SHORT_LABELS,
} from './shared/constants';
import { describePassageSave } from './shared/passages';
import { translateChromeBuiltin } from './shared/providers/chromeBuiltin';
import { getSettings, sanitizeSettings } from './shared/storage';
import type {
  BilingualStyle,
  Message,
  PagePassagePayload,
  PageProgress,
  PageState,
  PageTranslateState,
  PassageSegment,
  Result,
  SavePassageResult,
  SaveWordResult,
  Settings,
  TranslatePagePayload,
  TranslateResponseData,
  TranslateSelectionPayload,
  TranslateWithChromePayload,
} from './shared/types';
import { ProviderError } from './shared/types';

/**
 * 雪英语内容脚本：
 * 1. 划词翻译：mouseup 显示悬浮按钮 → 译文卡片（原文/译文/复制/朗读/加入单词本/关闭）；
 * 2. 整页双语对照翻译：收集块级元素，并发 3 翻译，below/inline 两种插入方式，可停止/恢复/重新翻译；
 * 3. 响应 background 转发的消息（整页翻译、右键菜单、Chrome 内置翻译）。
 *
 * 所有 UI 放在 Shadow DOM 中（宿主 #snow-english-root），避免页面样式污染；
 * content.css 通过 esbuild 以文本形式内联并注入 shadow root，同一份 CSS 也由 manifest 注入页面
 * （UI 元素只在 Shadow DOM 中存在，页面上的 .snow-trans-* 规则用于整页译文节点）。
 */

// ---------------------------------------------------------------------------
// 模块状态
// ---------------------------------------------------------------------------

interface ContentGlobal {
  __snowEnglishContentLoaded?: boolean;
}

interface SnowUi {
  host: HTMLDivElement;
  button: HTMLButtonElement;
  card: HTMLDivElement;
  cardMeta: HTMLSpanElement;
  cardSource: HTMLDivElement;
  cardTranslation: HTMLDivElement;
  cardStatus: HTMLDivElement;
  copyButton: HTMLButtonElement;
  speakButton: HTMLButtonElement;
  saveSentenceButton: HTMLButtonElement;
  saveButton: HTMLButtonElement;
  closeButton: HTMLButtonElement;
  toast: HTMLDivElement;
  toastTimer: number | null;
}

interface CardState {
  text: string;
  translation: string;
  saved: boolean;
  sentenceSaved: boolean;
  rect: DOMRect | null;
  sourceUrl: string;
  context: string;
  status: 'loading' | 'done' | 'error';
}

interface PendingSelection {
  text: string;
  rect: DOMRect;
  context: string;
}

interface PageRun {
  abort: AbortController;
  total: number;
  done: number;
  failed: number;
  style: BilingualStyle;
  finished: boolean;
}

interface OpenCardOptions {
  rect: DOMRect | null;
  autoSave: boolean;
  context?: string;
  sourceUrl?: string;
}

let settings: Settings = { ...DEFAULT_SETTINGS };
let settingsReady: Promise<void> = Promise.resolve();
let ui: SnowUi | null = null;
let pendingSelection: PendingSelection | null = null;
let currentCard: CardState | null = null;
let cardRequestSeq = 0;
let pageRun: PageRun | null = null;
let lastPageState: PageState = {
  state: 'idle',
  done: 0,
  total: 0,
  failed: 0,
  style: 'below',
  translatedCount: 0,
};

// ---------------------------------------------------------------------------
// 通用工具
// ---------------------------------------------------------------------------

function okResult<T>(data: T): Result<T> {
  return { ok: true, data };
}

function failResult(code: string, message: string): Result<never> {
  return { ok: false, error: { code, message } };
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

function normalizeText(text: string): string {
  return text.replace(/\s+/g, ' ').trim();
}

function isSingleWord(text: string): boolean {
  const trimmed = text.trim();
  return trimmed.length > 0 && trimmed.length <= 50 && /^[A-Za-z][A-Za-z'’-]*$/u.test(trimmed);
}

function el<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  className?: string,
  text?: string,
): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

async function sendToBackground<T>(message: Message): Promise<Result<T>> {
  try {
    const response = (await chrome.runtime.sendMessage(message)) as Result<T> | undefined;
    if (response && typeof response === 'object' && typeof (response as { ok?: unknown }).ok === 'boolean') {
      return response as Result<T>;
    }
    return failResult('NO_RESPONSE', '扩展后台没有响应');
  } catch (error) {
    return failResult('NO_RESPONSE', `无法连接扩展后台：${errorMessage(error)}`);
  }
}

// ---------------------------------------------------------------------------
// Shadow DOM UI
// ---------------------------------------------------------------------------

function ensureUi(): SnowUi {
  if (ui) return ui;

  const host = document.createElement('div');
  host.id = 'snow-english-root';
  host.setAttribute('data-snow-root', '1');
  host.style.cssText =
    'all: initial !important; position: fixed !important; inset: 0 !important; width: 100vw !important; height: 100vh !important; z-index: 2147483647 !important; pointer-events: none !important; display: block !important;';

  const shadow = host.attachShadow({ mode: 'open' });
  // 优先使用 Constructable Stylesheet（不受页面 CSP 的 style-src 限制），失败时回退到 <style>。
  try {
    const sheet = new CSSStyleSheet();
    sheet.replaceSync(contentCss);
    shadow.adoptedStyleSheets = [sheet];
  } catch {
    const style = el('style');
    style.textContent = contentCss;
    shadow.appendChild(style);
  }

  const button = el('button', 'snow-trigger', '译');
  button.type = 'button';
  button.hidden = true;
  button.title = '雪英语：翻译选中文本';
  button.setAttribute('aria-label', '翻译选中文本');

  const card = el('div', 'snow-card');
  card.hidden = true;
  card.setAttribute('role', 'dialog');
  card.setAttribute('aria-label', '雪英语翻译结果');

  const head = el('div', 'snow-card-head');
  const brand = el('div', 'snow-brand');
  brand.append(el('span', 'snow-dot'), el('span', 'snow-brand-name', '雪英语'));
  const meta = el('span', 'snow-meta');
  brand.append(meta);
  const closeButton = el('button', 'snow-icon-btn', '×');
  closeButton.type = 'button';
  closeButton.title = '关闭';
  closeButton.setAttribute('aria-label', '关闭');
  head.append(brand, closeButton);

  const source = el('div', 'snow-source');
  source.hidden = true;
  const translation = el('div', 'snow-result', '');
  const status = el('div', 'snow-status');
  status.hidden = true;

  const actions = el('div', 'snow-actions');
  const copyButton = el('button', 'snow-btn snow-btn-ghost', '复制');
  copyButton.type = 'button';
  const speakButton = el('button', 'snow-btn snow-btn-ghost', '朗读');
  speakButton.type = 'button';
  const saveSentenceButton = el('button', 'snow-btn snow-btn-ghost', '保存句子');
  saveSentenceButton.type = 'button';
  saveSentenceButton.hidden = true;
  saveSentenceButton.title = '把整句保存到雪英语，服务端会分析语法并提取单词';
  const saveButton = el('button', 'snow-btn snow-btn-primary', '加入单词本');
  saveButton.type = 'button';
  actions.append(copyButton, speakButton, saveSentenceButton, saveButton);

  card.append(head, source, translation, status, actions);

  const toast = el('div', 'snow-toast');
  toast.hidden = true;
  toast.setAttribute('role', 'status');

  shadow.append(button, card, toast);
  (document.documentElement ?? document.body).appendChild(host);

  ui = {
    host,
    button,
    card,
    cardMeta: meta,
    cardSource: source,
    cardTranslation: translation,
    cardStatus: status,
    copyButton,
    speakButton,
    saveSentenceButton,
    saveButton,
    closeButton,
    toast,
    toastTimer: null,
  };
  return ui;
}

function attachUiListeners(): void {
  const current = ensureUi();

  current.button.addEventListener('mousedown', (event) => {
    // 防止点击按钮时页面选区被清除
    event.preventDefault();
  });
  current.button.addEventListener('click', (event) => {
    event.preventDefault();
    event.stopPropagation();
    const selection = window.getSelection();
    const pending = pendingSelection;
    const text = pending?.text ?? normalizeText(selection?.toString() ?? '');
    const rect = pending?.rect ?? getSelectionRect();
    if (!text) return;
    const context = pending?.context ?? getContextForSelection();
    pendingSelection = null;
    hideTrigger();
    void openTranslationCard(text, { rect, autoSave: true, context });
  });

  current.closeButton.addEventListener('click', () => closeCard());
  current.copyButton.addEventListener('click', () => {
    void copyCurrentTranslation();
  });
  current.saveButton.addEventListener('click', () => {
    void saveCurrentCard();
  });
  current.saveSentenceButton.addEventListener('click', () => {
    void saveCurrentSentence();
  });
  current.speakButton.addEventListener('click', () => speakCurrentCard());

  document.addEventListener('mouseup', onDocumentMouseUp, true);
  document.addEventListener('pointerdown', onDocumentPointerDown, true);
  document.addEventListener('keydown', onDocumentKeyDown, true);
  document.addEventListener('scroll', onDocumentScroll, true);
  window.addEventListener('resize', onWindowResize);
}

function onDocumentMouseUp(event: MouseEvent): void {
  if (event.button !== 0) return;
  if (ui && event.composedPath().includes(ui.host)) return;

  window.setTimeout(() => {
    if (!settings.selectionButton) {
      hideTrigger();
      return;
    }
    const selection = window.getSelection();
    const text = normalizeText(selection?.toString() ?? '');
    if (!selection || selection.isCollapsed || !text || text.length > MAX_TEXT_LENGTH) {
      hideTrigger();
      return;
    }
    const rect = getSelectionRect();
    if (!rect) {
      hideTrigger();
      return;
    }
    const contextElement = getSelectionElement();
    pendingSelection = { text, rect, context: getContextForSelection() };
    showTrigger(rect, detectDarkBackground(contextElement ?? document.body));
  }, 0);
}

function onDocumentPointerDown(event: PointerEvent): void {
  if (!ui) return;
  if (event.composedPath().includes(ui.host)) return;
  hideTrigger();
  closeCard();
}

function onDocumentKeyDown(event: KeyboardEvent): void {
  if (event.key !== 'Escape') return;
  hideTrigger();
  closeCard();
}

function onDocumentScroll(): void {
  hideTrigger();
}

function onWindowResize(): void {
  hideTrigger();
  if (ui && currentCard && !ui.card.hidden) positionCard(ui, currentCard.rect);
}

function showTrigger(rect: DOMRect, dark: boolean): void {
  const current = ensureUi();
  const size = 32;
  const gap = 6;
  const viewportWidth = window.innerWidth;
  const viewportHeight = window.innerHeight;

  let left = rect.right + gap;
  let top = rect.bottom + gap;
  if (left + size > viewportWidth - 4) left = rect.right - size;
  if (top + size > viewportHeight - 4) top = rect.top - size - gap;
  left = Math.min(Math.max(4, left), Math.max(4, viewportWidth - size - 4));
  top = Math.min(Math.max(4, top), Math.max(4, viewportHeight - size - 4));

  current.button.style.left = `${Math.round(left)}px`;
  current.button.style.top = `${Math.round(top)}px`;
  current.button.classList.toggle('snow-dark', dark);
  current.button.hidden = false;
}

function hideTrigger(): void {
  pendingSelection = null;
  if (ui) ui.button.hidden = true;
}

function closeCard(): void {
  cardRequestSeq += 1;
  currentCard = null;
  if (ui) {
    ui.card.hidden = true;
    ui.card.dataset.state = 'idle';
  }
}

function getSelectionElement(): Element | null {
  const selection = window.getSelection();
  if (!selection || selection.rangeCount === 0) return null;
  try {
    const node = selection.getRangeAt(0).commonAncestorContainer;
    if (node.nodeType === Node.TEXT_NODE) return node.parentElement;
    return node instanceof Element ? node : null;
  } catch {
    return null;
  }
}

function getSelectionRect(): DOMRect | null {
  const selection = window.getSelection();
  if (!selection || selection.rangeCount === 0 || selection.isCollapsed) return null;
  try {
    const range = selection.getRangeAt(0);
    const rect = range.getBoundingClientRect();
    if (rect.width > 0 || rect.height > 0) return rect;
    const rects = range.getClientRects();
    for (let i = rects.length - 1; i >= 0; i -= 1) {
      const candidate = rects[i];
      if (candidate.width > 0 || candidate.height > 0) return candidate;
    }
  } catch {
    // 忽略选区读取异常
  }
  return null;
}

function getContextForSelection(): string {
  const element = getSelectionElement();
  if (!element) return '';
  const block =
    element.closest('p, li, h1, h2, h3, h4, h5, h6, td, th, blockquote, figcaption, div, article, section') ??
    element;
  const text = normalizeText(block.textContent ?? '');
  return text.length > 300 ? `${text.slice(0, 300)}…` : text;
}

function parseColor(color: string): { r: number; g: number; b: number; a: number } | null {
  const match = /^rgba?\(([^)]+)\)$/i.exec(color.trim());
  if (!match) return null;
  const parts = match[1].split(',').map((part) => Number.parseFloat(part.trim()));
  if (parts.length < 3 || parts.slice(0, 3).some((value) => !Number.isFinite(value))) return null;
  return {
    r: parts[0],
    g: parts[1],
    b: parts[2],
    a: parts.length >= 4 && Number.isFinite(parts[3]) ? parts[3] : 1,
  };
}

function colorLuminance(color: { r: number; g: number; b: number }): number {
  return (0.2126 * color.r + 0.7152 * color.g + 0.0722 * color.b) / 255;
}

/** 根据选区所在元素的背景亮度判断是否深色页面（拿不到时回退到系统主题）。 */
function detectDarkBackground(element: Element | null): boolean {
  let node: Element | null = element;
  while (node) {
    let style: CSSStyleDeclaration | null = null;
    try {
      style = window.getComputedStyle(node);
    } catch {
      style = null;
    }
    if (style) {
      const color = parseColor(style.backgroundColor);
      if (color && color.a > 0.1) return colorLuminance(color) < 0.5;
    }
    node = node.parentElement;
  }
  return typeof window.matchMedia === 'function' && window.matchMedia('(prefers-color-scheme: dark)').matches;
}

function positionCard(current: SnowUi, rect: DOMRect | null): void {
  const card = current.card;
  if (card.hidden) return;
  const viewportWidth = window.innerWidth;
  const viewportHeight = window.innerHeight;
  const bounds = card.getBoundingClientRect();
  const width = bounds.width || 340;
  const height = bounds.height || 200;

  let left: number;
  let top: number;
  if (rect) {
    left = Math.min(Math.max(8, rect.left), Math.max(8, viewportWidth - width - 8));
    top = rect.bottom + 12;
    if (top + height > viewportHeight - 8) top = rect.top - height - 12;
    if (top < 8) top = Math.max(8, Math.min(viewportHeight - height - 8, rect.bottom + 12));
  } else {
    left = Math.max(8, (viewportWidth - width) / 2);
    top = Math.max(8, Math.min(viewportHeight - height - 8, 72));
  }
  top = Math.max(8, Math.min(top, Math.max(8, viewportHeight - height - 8)));
  left = Math.max(8, Math.min(left, Math.max(8, viewportWidth - width - 8)));

  card.style.left = `${Math.round(left)}px`;
  card.style.top = `${Math.round(top)}px`;
}

function showToast(message: string): void {
  let current: SnowUi;
  try {
    current = ensureUi();
  } catch {
    return;
  }
  current.toast.textContent = message;
  current.toast.hidden = false;
  if (current.toastTimer !== null) window.clearTimeout(current.toastTimer);
  current.toastTimer = window.setTimeout(() => {
    if (ui) {
      ui.toast.hidden = true;
      ui.toastTimer = null;
    }
  }, 2600);
}

function showCardStatus(current: SnowUi, message: string, isError = false): void {
  current.cardStatus.textContent = message;
  current.cardStatus.hidden = false;
  current.cardStatus.classList.toggle('snow-status-error', isError);
}

function providerLabel(data: TranslateResponseData): string {
  if (data.cached) {
    const label = data.provider
      ? PROVIDER_SHORT_LABELS[data.provider]
      : PROVIDER_SHORT_LABELS[data.requested];
    return `${label} · 缓存`;
  }
  return PROVIDER_SHORT_LABELS[data.provider ?? data.requested];
}

async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // 页面可能禁止 clipboard API，继续尝试 execCommand 回退
  }
  try {
    const area = document.createElement('textarea');
    area.value = text;
    area.setAttribute('readonly', '');
    area.style.cssText = 'position: fixed; top: -1000px; left: -1000px; opacity: 0;';
    (document.body ?? document.documentElement).appendChild(area);
    area.select();
    const success = document.execCommand('copy');
    area.remove();
    return success;
  } catch {
    return false;
  }
}

// ---------------------------------------------------------------------------
// 译文卡片
// ---------------------------------------------------------------------------

async function openTranslationCard(rawText: string, options: OpenCardOptions): Promise<void> {
  const text = normalizeText(rawText);
  if (!text) return;
  if (text.length > MAX_TEXT_LENGTH) {
    showToast(`选中文本过长（最多 ${MAX_TEXT_LENGTH} 字符）`);
    return;
  }

  let current: SnowUi;
  try {
    current = ensureUi();
  } catch {
    return;
  }
  hideTrigger();

  const seq = ++cardRequestSeq;
  const rect = options.rect;
  const context = options.context ?? '';
  const sourceUrl = options.sourceUrl ?? location.href;
  const dark = detectDarkBackground(getSelectionElement() ?? document.body);

  currentCard = {
    text,
    translation: '',
    saved: false,
    sentenceSaved: false,
    rect,
    sourceUrl,
    context,
    status: 'loading',
  };

  current.card.hidden = false;
  current.card.dataset.state = 'loading';
  current.card.classList.toggle('snow-dark', dark);
  current.cardSource.textContent = text;
  current.cardSource.hidden = false;
  current.cardTranslation.textContent = '翻译中…';
  current.cardTranslation.classList.remove('snow-error');
  current.cardMeta.textContent = '';
  current.cardStatus.hidden = true;
  current.cardStatus.textContent = '';
  current.cardStatus.classList.remove('snow-status-error');
  current.saveButton.disabled = false;
  current.saveButton.textContent = '加入单词本';
  current.saveSentenceButton.hidden = true;
  current.saveSentenceButton.disabled = true;
  current.saveSentenceButton.textContent = '保存句子';
  current.copyButton.disabled = true;
  positionCard(current, rect);

  const result = await sendToBackground<TranslateResponseData>({
    type: 'translate',
    text,
    from: 'auto',
    to: settings.targetLang,
  });
  if (seq !== cardRequestSeq || !currentCard) return;

  if (!result.ok) {
    currentCard.status = 'error';
    current.card.dataset.state = 'error';
    current.cardTranslation.textContent = `翻译失败：${result.error.message}`;
    current.cardTranslation.classList.add('snow-error');
    current.cardMeta.textContent = '';
    current.copyButton.disabled = true;
    positionCard(current, rect);
    return;
  }

  currentCard.translation = result.data.text;
  currentCard.status = 'done';
  current.card.dataset.state = 'done';
  current.cardTranslation.textContent = result.data.text;
  current.cardTranslation.classList.remove('snow-error');
  current.cardMeta.textContent = providerLabel(result.data);
  current.copyButton.disabled = false;
  // 单个单词只提供“加入单词本”；多词/句子额外提供“保存句子”（服务端分析语法并提取单词）。
  current.saveSentenceButton.hidden = isSingleWord(text);
  current.saveSentenceButton.disabled = isSingleWord(text);
  positionCard(current, rect);

  // 自动保存单个单词（仅划词按钮触发的翻译；右键菜单“翻译选中文本”不自动保存）。
  if (options.autoSave && settings.autoSaveWord && isSingleWord(text)) {
    const saved = await requestSaveWord(text, result.data.text, context, sourceUrl, current);
    if (saved && seq === cardRequestSeq && currentCard) {
      current.saveButton.disabled = true;
      current.saveButton.textContent = saved.synced ? '已保存' : '已暂存';
      showCardStatus(
        current,
        saved.synced
          ? '已自动加入单词本并同步'
          : saved.loginRequired
            ? '已自动加入单词本，登录后自动同步'
            : '已自动加入单词本，等待同步',
      );
    }
  }
}

async function requestSaveWord(
  word: string,
  translation: string,
  context: string,
  sourceUrl: string,
  current: SnowUi,
): Promise<SaveWordResult | null> {
  const result = await sendToBackground<SaveWordResult>({
    type: 'saveWord',
    word,
    translation,
    context: context || undefined,
    sourceUrl: sourceUrl || undefined,
  });
  if (!result.ok) {
    showCardStatus(current, `保存失败：${result.error.message}`, true);
    return null;
  }
  if (currentCard) currentCard.saved = true;
  return result.data;
}

async function saveCurrentCard(): Promise<void> {
  const current = ensureUi();
  const card = currentCard;
  if (!card || card.status !== 'done' || !card.translation) return;
  if (card.saved) {
    showToast('已在单词本中');
    return;
  }

  current.saveButton.disabled = true;
  const saved = await requestSaveWord(card.text, card.translation, card.context, card.sourceUrl, current);
  if (currentCard !== card) return;
  if (!saved) {
    current.saveButton.disabled = false;
    return;
  }
  current.saveButton.disabled = true;
  current.saveButton.textContent = saved.synced ? '已保存' : '已暂存';
  showCardStatus(
    current,
    saved.synced ? '已加入单词本并同步' : saved.loginRequired ? '已暂存，登录后自动同步' : '已加入单词本，等待同步',
  );
  showToast(saved.synced ? '已加入单词本并同步' : '已暂存到本地队列');
}

async function saveCurrentSentence(): Promise<void> {
  const current = ensureUi();
  const card = currentCard;
  if (!card || card.status !== 'done' || !card.translation) return;
  if (isSingleWord(card.text)) {
    showToast('单个单词请使用“加入单词本”');
    return;
  }
  if (card.sentenceSaved) {
    showToast('该句子已保存');
    return;
  }

  current.saveSentenceButton.disabled = true;
  const result = await sendToBackground<SavePassageResult>({
    type: 'savePassage',
    kind: 'sentence',
    title: '',
    sourceUrl: card.sourceUrl,
    segments: [{ text: card.text, translation: card.translation }],
    collectWords: true,
  });
  if (currentCard !== card) return;
  if (!result.ok) {
    current.saveSentenceButton.disabled = false;
    showCardStatus(current, `保存句子失败：${result.error.message}`, true);
    return;
  }

  card.sentenceSaved = true;
  current.saveSentenceButton.disabled = true;
  current.saveSentenceButton.textContent = result.data.synced ? '已保存' : '已暂存';
  showCardStatus(current, describePassageSave('句子', result.data));
  showToast(
    result.data.analysis
      ? '句子已保存并完成分析'
      : result.data.synced
        ? '句子已保存'
        : result.data.loginRequired
          ? '句子已暂存，登录后自动同步'
          : '句子已暂存到本地队列',
  );
}

async function copyCurrentTranslation(): Promise<void> {
  if (!currentCard || !currentCard.translation) return;
  const success = await copyText(currentCard.translation);
  showToast(success ? '已复制译文' : '复制失败，请手动选择译文');
}

function speakCurrentCard(): void {
  if (!currentCard) return;
  if (typeof speechSynthesis === 'undefined' || typeof SpeechSynthesisUtterance === 'undefined') {
    showToast('当前浏览器不支持朗读');
    return;
  }
  try {
    speechSynthesis.cancel();
    const utterance = new SpeechSynthesisUtterance(currentCard.text);
    utterance.lang = 'en-US';
    speechSynthesis.speak(utterance);
  } catch {
    showToast('朗读失败');
  }
}

// ---------------------------------------------------------------------------
// 整页双语翻译
// ---------------------------------------------------------------------------

const BLOCK_SELECTOR = 'p, li, h1, h2, h3, h4, h5, h6, td, th, blockquote, figcaption, div';

const SKIP_ANCESTOR_SELECTOR = [
  'script',
  'style',
  'noscript',
  'code',
  'pre',
  'textarea',
  'select',
  'option',
  'button',
  'input',
  'svg',
  'canvas',
  'iframe',
  'template',
  '[contenteditable=""]',
  '[contenteditable="true"]',
  '[contenteditable="plaintext-only"]',
  '[translate="no"]',
  '[data-snow-translated="1"]',
  '[data-snow-trans="1"]',
  '[data-snow-root="1"]',
].join(', ');

const EXCLUDED_TEXT_TAGS = new Set([
  'SCRIPT',
  'STYLE',
  'NOSCRIPT',
  'CODE',
  'PRE',
  'TEXTAREA',
  'SELECT',
  'OPTION',
  'BUTTON',
  'SVG',
  'CANVAS',
  'IFRAME',
  'TEMPLATE',
]);

const BLOCK_LEVEL_TAGS = new Set([
  'ADDRESS',
  'ARTICLE',
  'ASIDE',
  'BLOCKQUOTE',
  'CANVAS',
  'DD',
  'DETAILS',
  'DIALOG',
  'DIV',
  'DL',
  'DT',
  'FIELDSET',
  'FIGCAPTION',
  'FIGURE',
  'FOOTER',
  'FORM',
  'H1',
  'H2',
  'H3',
  'H4',
  'H5',
  'H6',
  'HEADER',
  'HR',
  'IFRAME',
  'LI',
  'MAIN',
  'MENU',
  'NAV',
  'OL',
  'P',
  'PRE',
  'SECTION',
  'SUMMARY',
  'TABLE',
  'TBODY',
  'TD',
  'TFOOT',
  'TH',
  'THEAD',
  'TR',
  'UL',
]);

function countTranslated(): number {
  return document.querySelectorAll('[data-snow-translated="1"]').length;
}

function hasBlockChild(element: Element): boolean {
  for (const child of Array.from(element.children)) {
    if (BLOCK_LEVEL_TAGS.has(child.tagName)) return true;
    if (hasBlockChild(child)) return true;
  }
  return false;
}

/** 提取块内可翻译文本（跳过 script/style/code 等，以及已插入的译文节点）。 */
function extractBlockText(element: Element): string {
  const parts: string[] = [];
  const visit = (node: Node): void => {
    if (node.nodeType === Node.TEXT_NODE) {
      parts.push(node.textContent ?? '');
      return;
    }
    if (node.nodeType !== Node.ELEMENT_NODE) return;
    const child = node as Element;
    if (EXCLUDED_TEXT_TAGS.has(child.tagName)) return;
    if (child.tagName === 'BR') {
      parts.push(' ');
      return;
    }
    if (child.getAttribute('data-snow-trans') === '1' || child.getAttribute('data-snow-root') === '1') return;
    for (const grandchild of Array.from(child.childNodes)) visit(grandchild);
  };
  for (const child of Array.from(element.childNodes)) visit(child);
  return normalizeText(parts.join(''));
}

function isTranslatableText(text: string): boolean {
  if (text.length < 2) return false;
  // 至少包含一个字母（排除纯数字、纯符号）
  return /\p{L}/u.test(text);
}

function collectTranslatableBlocks(): Element[] {
  const blocks: Element[] = [];
  const candidates = document.querySelectorAll(BLOCK_SELECTOR);
  for (const element of Array.from(candidates)) {
    if (!(element instanceof HTMLElement)) continue;
    if (element.closest(SKIP_ANCESTOR_SELECTOR)) continue;
    if (element.isContentEditable) continue;
    if (hasBlockChild(element)) continue;
    const text = extractBlockText(element);
    if (!isTranslatableText(text)) continue;
    if (element.getClientRects().length === 0) continue;
    blocks.push(element);
  }
  return blocks;
}

function insertTranslation(
  element: Element,
  originalText: string,
  translation: string,
  style: BilingualStyle,
): void {
  if (element.hasAttribute('data-snow-translated')) return;
  element.setAttribute('data-snow-translated', '1');
  element.setAttribute('data-snow-orig', originalText);
  element.setAttribute('data-snow-style', style);
  element.setAttribute('data-snow-trans-text', translation);

  if (style === 'inline') {
    const span = document.createElement('span');
    span.className = 'snow-trans-inline';
    span.setAttribute('data-snow-trans', '1');
    span.textContent = `（${translation}）`;
    element.appendChild(span);
    return;
  }

  const block = document.createElement('div');
  block.className = 'snow-trans-block';
  block.setAttribute('data-snow-trans', '1');
  block.textContent = translation;

  // li/td/th 内部插入译文，避免在 ul/ol/table 结构里产生非法兄弟节点。
  if (element.tagName === 'LI' || element.tagName === 'TD' || element.tagName === 'TH') {
    element.appendChild(block);
  } else {
    element.insertAdjacentElement('afterend', block);
  }
}

function updateTranslatingState(run: PageRun): void {
  if (pageRun !== run) return;
  lastPageState = {
    state: 'translating',
    done: run.done,
    total: run.total,
    failed: run.failed,
    style: run.style,
    translatedCount: countTranslated(),
  };
  broadcastProgress('translating');
}

async function runPageTranslation(blocks: Element[], run: PageRun): Promise<void> {
  const signal = run.abort.signal;
  let cursor = 0;
  const inFlight = new Map<string, Promise<string>>();

  const translateBlockText = (text: string): Promise<string> => {
    const existing = inFlight.get(text);
    if (existing) return existing;
    const promise = (async () => {
      const result = await sendToBackground<TranslateResponseData>({
        type: 'translate',
        text,
        from: 'auto',
        to: settings.targetLang,
      });
      if (!result.ok) throw new Error(result.error.message);
      return result.data.text;
    })();
    inFlight.set(text, promise);
    void promise
      .finally(() => {
        inFlight.delete(text);
      })
      .catch(() => undefined);
    return promise;
  };

  const processBlock = async (element: Element): Promise<void> => {
    if (signal.aborted) return;
    if (element.hasAttribute('data-snow-translated')) {
      run.done += 1;
      return;
    }
    const text = extractBlockText(element);
    if (!text) {
      run.done += 1;
      return;
    }
    try {
      const translation = await translateBlockText(text);
      if (signal.aborted || !translation) return;
      if (!element.isConnected) return;
      insertTranslation(element, text, translation, run.style);
    } catch (error) {
      if (!signal.aborted) {
        run.failed += 1;
        console.warn('[雪英语] 段落翻译失败：', error);
      }
    } finally {
      if (!signal.aborted) {
        run.done += 1;
        updateTranslatingState(run);
      }
    }
  };

  const worker = async (): Promise<void> => {
    for (;;) {
      if (signal.aborted) return;
      const index = cursor;
      cursor += 1;
      if (index >= blocks.length) return;
      await processBlock(blocks[index]);
    }
  };

  const workerCount = Math.min(PAGE_TRANSLATE_CONCURRENCY, blocks.length);
  await Promise.all(Array.from({ length: workerCount }, () => worker()));

  run.finished = true;
  if (pageRun === run) pageRun = null;

  const state: PageTranslateState = signal.aborted ? 'stopped' : 'translated';
  lastPageState = {
    state,
    done: run.done,
    total: run.total,
    failed: run.failed,
    style: run.style,
    translatedCount: countTranslated(),
  };
  broadcastProgress(state);
}

function currentPageState(): PageState {
  // 空闲时样式以当前设置为准（用户可能刚在设置页切换了 below/inline）。
  const style = lastPageState.state === 'idle' ? settings.bilingualStyle : lastPageState.style;
  return { ...lastPageState, style, translatedCount: countTranslated() };
}

function broadcastProgress(state: PageTranslateState): void {
  const progress: PageProgress = {
    type: 'pageProgress',
    state,
    done: lastPageState.done,
    total: lastPageState.total,
    failed: lastPageState.failed,
    style: lastPageState.style,
    translatedCount: countTranslated(),
  };
  try {
    const result = chrome.runtime.sendMessage(progress) as unknown;
    if (result && typeof (result as Promise<unknown>).catch === 'function') {
      void (result as Promise<unknown>).catch(() => undefined);
    }
  } catch {
    // background 不可用时忽略
  }
}

function startPageTranslation(options: { force?: boolean } = {}): TranslatePagePayload {
  if (pageRun && !pageRun.finished) {
    return { started: false, reason: 'BUSY', state: currentPageState() };
  }
  if (options.force) {
    restorePageTranslations({ silent: true });
  }

  const blocks = collectTranslatableBlocks();
  if (blocks.length === 0) {
    const translatedCount = countTranslated();
    lastPageState = {
      state: translatedCount > 0 ? 'translated' : 'idle',
      done: 0,
      total: 0,
      failed: 0,
      style: settings.bilingualStyle,
      translatedCount,
    };
    broadcastProgress(lastPageState.state);
    return { started: false, reason: 'NO_BLOCKS', state: currentPageState() };
  }

  const style = settings.bilingualStyle;
  const run: PageRun = {
    abort: new AbortController(),
    total: blocks.length,
    done: 0,
    failed: 0,
    style,
    finished: false,
  };
  pageRun = run;
  lastPageState = {
    state: 'translating',
    done: 0,
    total: blocks.length,
    failed: 0,
    style,
    translatedCount: countTranslated(),
  };
  broadcastProgress('translating');
  void runPageTranslation(blocks, run).catch((error) => {
    console.warn('[雪英语] 整页翻译异常：', error);
  });
  return { started: true, state: currentPageState() };
}

function stopPageTranslation(): void {
  const run = pageRun;
  if (!run || run.finished) return;
  run.abort.abort();
  // 立即通知 UI 已停止；后台 worker 结束时会再次广播最终状态。
  lastPageState = {
    state: 'stopped',
    done: run.done,
    total: run.total,
    failed: run.failed,
    style: run.style,
    translatedCount: countTranslated(),
  };
  broadcastProgress('stopped');
}

function restorePageTranslations(options: { silent?: boolean } = {}): void {
  if (pageRun && !pageRun.finished) {
    pageRun.abort.abort();
    pageRun.finished = true;
    pageRun = null;
  }
  document.querySelectorAll('[data-snow-trans="1"]').forEach((node) => node.remove());
  document.querySelectorAll('[data-snow-translated]').forEach((node) => {
    node.removeAttribute('data-snow-translated');
    node.removeAttribute('data-snow-orig');
    node.removeAttribute('data-snow-style');
    node.removeAttribute('data-snow-trans-text');
  });
  lastPageState = {
    state: 'idle',
    done: 0,
    total: 0,
    failed: 0,
    style: settings.bilingualStyle,
    translatedCount: 0,
  };
  if (!options.silent) broadcastProgress('idle');
}

/** 收集当前页面已翻译的块（供 popup “保存整篇”使用）。 */
function collectTranslatedPassage(): PagePassagePayload {
  const segments: PassageSegment[] = [];
  const elements = document.querySelectorAll('[data-snow-translated="1"]');
  for (const element of Array.from(elements)) {
    const text = (element.getAttribute('data-snow-orig') ?? '').trim();
    const translation = (element.getAttribute('data-snow-trans-text') ?? '').trim();
    if (!text || !translation) continue;
    segments.push({ text, translation });
  }
  return {
    title: typeof document.title === 'string' ? document.title : '',
    sourceUrl: location.href,
    segments,
  };
}

// ---------------------------------------------------------------------------
// 消息处理
// ---------------------------------------------------------------------------

function handleRuntimeMessage(
  rawMessage: unknown,
  _sender: chrome.runtime.MessageSender,
  sendResponse: (response?: unknown) => void,
): boolean {
  const message = rawMessage as Message;
  if (!message || typeof message !== 'object') return false;

  switch (message.type) {
    case 'pageState':
      sendResponse(okResult(currentPageState()));
      return false;

    case 'translatePage': {
      void settingsReady.then(() => {
        try {
          sendResponse(okResult(startPageTranslation({ force: Boolean(message.force) })));
        } catch (error) {
          sendResponse(failResult('PAGE_TRANSLATE_FAILED', `整页翻译失败：${errorMessage(error)}`));
        }
      });
      return true;
    }

    case 'stopPage':
      stopPageTranslation();
      sendResponse(okResult({ stopped: true }));
      return false;

    case 'restorePage':
      restorePageTranslations();
      sendResponse(okResult({ restored: true }));
      return false;

    case 'collectPassages':
      sendResponse(okResult(collectTranslatedPassage()));
      return false;

    case 'translateWithChrome': {
      translateChromeBuiltin({
        text: message.text,
        from: message.from ?? 'auto',
        to: message.to ?? settings.targetLang,
      })
        .then((text) => sendResponse(okResult<TranslateWithChromePayload>({ text })))
        .catch((error: unknown) => {
          const code = error instanceof ProviderError ? error.code : 'TRANSLATE_FAILED';
          sendResponse(failResult(code, errorMessage(error)));
        });
      return true;
    }

    case 'translateSelection': {
      const text = normalizeText(message.text ?? '');
      if (!text) {
        sendResponse(failResult('EMPTY_TEXT', '没有可翻译的文本'));
        return false;
      }
      void settingsReady.then(() => {
        const rect = getSelectionRect();
        const context = getContextForSelection();
        void openTranslationCard(text, { rect, autoSave: false, context, sourceUrl: location.href });
      });
      sendResponse(okResult<TranslateSelectionPayload>({ started: true }));
      return false;
    }

    case 'showToast':
      showToast(message.message);
      sendResponse(okResult({ shown: true }));
      return false;

    default:
      return false;
  }
}

// ---------------------------------------------------------------------------
// 初始化
// ---------------------------------------------------------------------------

async function loadSettings(): Promise<void> {
  try {
    settings = await getSettings();
  } catch {
    settings = { ...DEFAULT_SETTINGS };
  }
}

function onStorageChanged(
  changes: Record<string, chrome.storage.StorageChange>,
  areaName: string,
): void {
  if (areaName !== 'local' || !changes.settings) return;
  settings = sanitizeSettings(changes.settings.newValue);
  if (!settings.selectionButton) hideTrigger();
}

function initContent(): void {
  try {
    ensureUi();
    attachUiListeners();
  } catch (error) {
    console.warn('[雪英语] 初始化界面失败：', error);
  }
  chrome.runtime.onMessage.addListener(handleRuntimeMessage);
  chrome.storage.onChanged.addListener(onStorageChanged);
  settingsReady = loadSettings();
}

const contentGlobal = globalThis as unknown as ContentGlobal;
if (!contentGlobal.__snowEnglishContentLoaded) {
  contentGlobal.__snowEnglishContentLoaded = true;
  try {
    initContent();
  } catch (error) {
    console.warn('[雪英语] 内容脚本初始化失败：', error);
  }
}
