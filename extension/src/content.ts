import contentCss from './content.css';
import {
  DEFAULT_SETTINGS,
  MAX_TEXT_LENGTH,
  PAGE_TRANSLATE_CONCURRENCY,
  PROVIDER_SHORT_LABELS,
} from './shared/constants';
import {
  autoSaveStatusFromResult,
  autoSaveStatusText,
  buildAutoArticlePassage,
  buildAutoSentencePassage,
  shouldAutoSavePage,
} from './shared/autoSave';
import { translateChromeBuiltin } from './shared/providers/chromeBuiltin';
import { hasLetterOrDigit } from './shared/passages';
import { getSettings, sanitizeSettings } from './shared/storage';
import type {
  AutoSaveStatus,
  BilingualStyle,
  Message,
  PageDisplay,
  PagePassagePayload,
  PageProgress,
  PageState,
  PageTranslateState,
  PassageSegment,
  Result,
  SavePassageResult,
  Settings,
  TranslatePagePayload,
  TranslateResponseData,
  TranslateSelectionPayload,
  TranslateWithChromePayload,
} from './shared/types';
import { ProviderError } from './shared/types';

/**
 * 雪英语内容脚本：
 * 1. 划词翻译：mouseup 显示悬浮按钮 → 译文卡片（原文/译文/复制/朗读/关闭），翻译成功后自动保存 passage；
 * 2. 整页翻译：收集块级元素，并发 3 翻译，支持双语对照（below/inline）与仅译文（替换原文、可恢复），可停止/恢复/重新翻译；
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
  closeButton: HTMLButtonElement;
  toast: HTMLDivElement;
  toastTimer: number | null;
}

interface CardState {
  text: string;
  translation: string;
  autoSaveStatus: AutoSaveStatus;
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
  display: PageDisplay;
  finished: boolean;
}

interface OpenCardOptions {
  rect: DOMRect | null;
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
let pageAutoSaveSeq = 0;
let lastPageState: PageState = {
  state: 'idle',
  done: 0,
  total: 0,
  failed: 0,
  style: 'below',
  display: 'bilingual',
  translatedCount: 0,
  autoSaveStatus: 'none',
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

  // closed：页面脚本无法访问扩展的 Shadow DOM，也就无法程序化点击“译”按钮触发翻译与自动保存。
  const shadow = host.attachShadow({ mode: 'closed' });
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
  actions.append(copyButton, speakButton);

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
    void openTranslationCard(text, { rect, context });
  });

  current.closeButton.addEventListener('click', () => closeCard());
  current.copyButton.addEventListener('click', () => {
    void copyCurrentTranslation();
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
    autoSaveStatus: 'none',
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
  positionCard(current, rect);

  // 翻译成功即自动保存 passage（单词/短语/句子统一 kind=sentence）。
  void autoSaveCardPassage(current, currentCard, seq);
}

async function autoSaveCardPassage(current: SnowUi, card: CardState, seq: number): Promise<void> {
  // 纯符号内容（没有字母或数字）服务端无法分析，不自动保存，也不显示失败状态。
  if (!hasLetterOrDigit(card.text)) return;
  card.autoSaveStatus = 'saving';
  showCardStatus(current, autoSaveStatusText('saving'));
  const result = await sendToBackground<SavePassageResult>({
    type: 'savePassage',
    ...buildAutoSentencePassage(card.text, card.translation, card.sourceUrl),
  });
  if (seq !== cardRequestSeq || currentCard !== card) return;
  if (!result.ok) {
    card.autoSaveStatus = 'error';
    showCardStatus(current, autoSaveStatusText('error'), true);
    return;
  }
  card.autoSaveStatus = autoSaveStatusFromResult(result.data);
  showCardStatus(current, autoSaveStatusText(card.autoSaveStatus));
  notifyDroppedQueuedItems(result.data.dropped);
}

/** 自动保存时本地队列已满、丢弃了更早的未同步内容：明确提示用户，而不是只显示“已暂存”。 */
function notifyDroppedQueuedItems(dropped: number): void {
  if (dropped > 0) showToast(`本地待同步队列已满，最早的 ${dropped} 条内容被丢弃，请登录并同步`);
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
// 整页翻译（双语对照 / 仅译文）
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
  'a',
  'summary',
  'label',
  '[role="button"]',
  '[role="link"]',
  '[aria-hidden="true"]',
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
  '[data-snow-orig-nodes="1"]',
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

/**
 * 移除孤儿译文节点：原段落已被页面删除或替换（SPA）时，其后的 .snow-trans-block 会残留。
 * li/td/th 内部的译文节点父元素就是已翻译元素，予以保留。
 */
function removeOrphanTranslations(): void {
  document.querySelectorAll('.snow-trans-block').forEach((node) => {
    if (node.parentElement?.hasAttribute('data-snow-translated')) return;
    const previous = node.previousElementSibling;
    if (!(previous instanceof Element) || !previous.hasAttribute('data-snow-translated')) node.remove();
  });
}

function hasBlockChild(element: Element): boolean {
  for (const child of Array.from(element.children)) {
    if (BLOCK_LEVEL_TAGS.has(child.tagName)) return true;
    if (hasBlockChild(child)) return true;
  }
  return false;
}

/**
 * 后代元素对“文本”而言是否不可见（不参与翻译）：sr-only（1×1 像素的读屏器专用文本）、
 * display:none、visibility:hidden、opacity:0、负缩进裁剪、aria-hidden、hidden 属性。
 * 只用于判断是否跳过该后代的文字：display:contents 本身没有盒子，按可见处理并继续遍历其子节点。
 */
function isHiddenForText(element: Element): boolean {
  if (element.hasAttribute('hidden')) return true;
  if (element.getAttribute('aria-hidden') === 'true') return true;
  if (!(element instanceof HTMLElement)) return false;
  const style = getComputedStyle(element);
  if (style.display === 'none' || style.visibility !== 'visible') return true;
  if (style.display !== 'contents') {
    const rect = element.getBoundingClientRect();
    if (rect.width < 2 || rect.height < 1) return true;
  }
  if (Number.parseFloat(style.opacity) === 0) return true;
  if (style.overflow === 'hidden') {
    const textIndent = Number.parseFloat(style.textIndent);
    if (Number.isFinite(textIndent) && textIndent <= -100) return true;
  }
  return false;
}

/** 提取块内可翻译文本（跳过 script/style/code 等、视觉隐藏的后代，以及已插入的译文节点）。 */
function extractBlockText(element: Element): string {
  const parts: string[] = [];
  const hiddenCache = new WeakMap<Element, boolean>();
  const isHidden = (el: Element): boolean => {
    const cached = hiddenCache.get(el);
    if (cached !== undefined) return cached;
    const result = isHiddenForText(el);
    hiddenCache.set(el, result);
    return result;
  };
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
    if (
      child.getAttribute('data-snow-trans') === '1' ||
      child.getAttribute('data-snow-root') === '1' ||
      child.getAttribute('data-snow-orig-nodes') === '1'
    ) {
      return;
    }
    if (isHidden(child)) return;
    for (const grandchild of Array.from(child.childNodes)) visit(grandchild);
  };
  for (const child of Array.from(element.childNodes)) visit(child);
  return normalizeText(parts.join(''));
}

/**
 * 视觉上隐藏的元素不翻译（否则译文会以可见形式插入页面）：屏幕阅读器专用文本（1×1 像素）、
 * 图片替换标题（负缩进 + 裁剪）、visibility:hidden、带 aria-hidden="true" 的元素。
 * 只看元素自身：译文节点是原文的兄弟节点，祖先的 opacity:0（滚动渐显动画）或 aria-hidden
 * 会让译文与原文一起隐藏 / 显示，不会单独泄露出来；跳过它们反而会使这些段落永远不被翻译。
 */
function isVisuallyHidden(element: HTMLElement): boolean {
  const rect = element.getBoundingClientRect();
  if (rect.width < 2 || rect.height < 1) return true;
  const style = getComputedStyle(element);
  // visibility 会被继承：祖先隐藏且元素未显式改回 visible 时，计算值就是 hidden。
  if (style.visibility !== 'visible') return true;
  if (element.getAttribute('aria-hidden') === 'true') return true;
  const textIndent = Number.parseFloat(style.textIndent);
  if (style.overflow === 'hidden' && Number.isFinite(textIndent) && textIndent <= -100) return true;
  return false;
}

function isTranslatableText(text: string): boolean {
  if (text.length < 2) return false;
  // 至少包含一个字母（排除纯数字、纯符号）
  return /\p{L}/u.test(text);
}

/** 可以作为译文容器的块级显示类型；flex/grid/inline/contents 等布局容器不插入译文，避免破坏页面布局。 */
function isTranslatableDisplay(display: string): boolean {
  return (
    display === 'block' ||
    display.startsWith('block ') ||
    display === 'list-item' ||
    display === 'table-cell' ||
    display === 'table-caption' ||
    display === 'flow-root'
  );
}

/**
 * 元素的直接父级是否为横向 flex 行（导航栏、按钮行等）：这类容器里的元素高度被挤动就会错位，
 * 因此跳过（纵向 flex 与普通块级流不受影响）。
 */
function isInRowFlexParent(element: Element): boolean {
  const parent = element.parentElement;
  if (!parent) return false;
  const style = getComputedStyle(parent);
  if (!style.display.includes('flex')) return false;
  return style.flexDirection !== 'column' && style.flexDirection !== 'column-reverse';
}

function collectTranslatableBlocks(): Element[] {
  const blocks: Element[] = [];
  const candidates = document.querySelectorAll(BLOCK_SELECTOR);
  for (const element of Array.from(candidates)) {
    if (!(element instanceof HTMLElement)) continue;
    if (element.closest(SKIP_ANCESTOR_SELECTOR)) continue;
    if (element.isContentEditable) continue;
    if (hasBlockChild(element)) continue;
    // 布局容器（flex/grid/inline/contents 等）不翻译：插入译文会改变容器布局。
    if (!isTranslatableDisplay(getComputedStyle(element).display)) continue;
    const text = extractBlockText(element);
    if (!isTranslatableText(text)) continue;
    // 横向 flex 行里的短文本（导航、按钮行、徽标）容易因高度变化而错位：跳过；长文本（正文段落）仍翻译。
    if (isInRowFlexParent(element) && text.length < 60) continue;
    if (element.getClientRects().length === 0) continue;
    if (isVisuallyHidden(element)) continue;
    blocks.push(element);
  }
  return blocks;
}

/** 仅译文模式允许保留的简单行内格式标签；含链接、控件或带样式的子元素时回退为双语，避免丢失样式与交互。 */
const SIMPLE_INLINE_TAGS = new Set([
  'SPAN',
  'EM',
  'STRONG',
  'B',
  'I',
  'U',
  'S',
  'SMALL',
  'MARK',
  'SUP',
  'SUB',
  'ABBR',
  'CITE',
  'Q',
  'TIME',
  'BR',
  'WBR',
]);

/**
 * 仅译文模式下能否安全替换：含图片/媒体/表单控件/链接/按钮，或含带样式、非简单行内标签的子元素时
 * 回退为双语对照（保留原文的链接与样式）。
 */
function canReplaceOriginal(element: Element): boolean {
  if (
    element.querySelector(
      'img, picture, video, audio, svg, canvas, iframe, input, button, select, textarea, label, a, summary, [role="button"], [role="link"]',
    ) !== null
  ) {
    return false;
  }
  for (const child of Array.from(element.querySelectorAll('*'))) {
    if (!SIMPLE_INLINE_TAGS.has(child.tagName)) return false;
    if (child.hasAttribute('class') || child.hasAttribute('style') || child.hasAttribute('id')) return false;
  }
  return true;
}

/**
 * 译文块的基准字号：取元素与父元素中较小的字号再乘 0.94，避免译文放在标题里时跟着标题字号放大。
 */
function translationFontSize(element: Element): string {
  const own = Number.parseFloat(getComputedStyle(element).fontSize);
  const parentSize = element.parentElement ? Number.parseFloat(getComputedStyle(element.parentElement).fontSize) : NaN;
  const base = Number.isFinite(own) && Number.isFinite(parentSize) ? Math.min(own, parentSize) : own;
  return Number.isFinite(base) ? `${(base * 0.94).toFixed(1)}px` : '';
}

/**
 * 译文节点使用自定义标签 snow-trans（而不是 div/span），避免命中页面针对 div/span 的样式选择器；
 * 样式由 .snow-trans-block / .snow-trans-inline 提供。
 */
function createTranslationNode(className?: string): HTMLElement {
  const node = document.createElement('snow-trans');
  if (className) node.className = className;
  node.setAttribute('data-snow-trans', '1');
  return node;
}

function insertTranslation(
  element: Element,
  originalText: string,
  translation: string,
  style: BilingualStyle,
  display: PageDisplay,
): void {
  if (element.hasAttribute('data-snow-translated')) return;
  element.setAttribute('data-snow-translated', '1');
  element.setAttribute('data-snow-orig', originalText);
  element.setAttribute('data-snow-style', style);
  element.setAttribute('data-snow-trans-text', translation);

  // 仅译文（v0.4.0）：用译文替换原文；原始节点保存在元素内的隐藏容器中以便恢复。
  if (display === 'translationOnly' && canReplaceOriginal(element)) {
    element.setAttribute('data-snow-display', 'translationOnly');
    // 原始子节点整体移入隐藏容器（而不是序列化成 HTML）：恢复时原样移回，
    // 节点上由页面脚本注册的事件监听器不会丢失。
    const original = document.createElement('snow-orig');
    original.setAttribute('data-snow-orig-nodes', '1');
    original.hidden = true;
    original.style.setProperty('display', 'none', 'important');
    while (element.firstChild) original.appendChild(element.firstChild);
    element.appendChild(original);
    const translated = createTranslationNode();
    translated.textContent = translation;
    element.appendChild(translated);
    return;
  }
  element.setAttribute('data-snow-display', 'bilingual');

  const fontSize = translationFontSize(element);

  if (style === 'inline') {
    const span = createTranslationNode('snow-trans-inline');
    span.textContent = `（${translation}）`;
    if (fontSize) span.style.setProperty('font-size', fontSize, 'important');
    element.appendChild(span);
    return;
  }

  // 译文放在元素内部（而不是作为兄弟节点插入）：flex/grid 布局里的兄弟节点会成为新的布局项，
  // 导致整行换行、错位；放在元素内部只会让该元素自身变高，不会改变父级布局结构。
  const block = createTranslationNode('snow-trans-block');
  block.textContent = translation;
  if (fontSize) block.style.setProperty('font-size', fontSize, 'important');
  element.appendChild(block);
}

function updateTranslatingState(run: PageRun): void {
  if (pageRun !== run) return;
  lastPageState = {
    state: 'translating',
    done: run.done,
    total: run.total,
    failed: run.failed,
    style: run.style,
    display: run.display,
    translatedCount: countTranslated(),
    autoSaveStatus: 'none',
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
        // 整页/段落翻译按句子翻译，不使用单词词典词条（避免出现 n./v. 等词性释义）。
        mode: 'text',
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
      insertTranslation(element, text, translation, run.style, run.display);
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

  const cancelled = pageRun !== run;
  run.finished = true;
  if (pageRun === run) pageRun = null;
  if (cancelled) return;

  const state: PageTranslateState = signal.aborted ? 'stopped' : 'translated';
  const translatedCount = countTranslated();
  lastPageState = {
    state,
    done: run.done,
    total: run.total,
    failed: run.failed,
    style: run.style,
    display: run.display,
    translatedCount,
    autoSaveStatus: 'none',
  };
  broadcastProgress(state);
  if (shouldAutoSavePage(state, translatedCount)) {
    void autoSavePageArticle();
  }
}

function currentPageState(): PageState {
  removeOrphanTranslations();
  // 空闲时样式以当前设置为准（用户可能刚在设置页切换了 below/inline）。
  const style = lastPageState.state === 'idle' ? settings.bilingualStyle : lastPageState.style;
  const display = lastPageState.state === 'idle' ? settings.pageDisplay : lastPageState.display;
  return { ...lastPageState, style, display, translatedCount: countTranslated() };
}

function broadcastProgress(state: PageTranslateState): void {
  removeOrphanTranslations();
  const progress: PageProgress = {
    type: 'pageProgress',
    state,
    done: lastPageState.done,
    total: lastPageState.total,
    failed: lastPageState.failed,
    style: lastPageState.style,
    display: lastPageState.display,
    translatedCount: countTranslated(),
    autoSaveStatus: lastPageState.autoSaveStatus,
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

function startPageTranslation(options: { force?: boolean; display?: PageDisplay } = {}): TranslatePagePayload {
  if (pageRun && !pageRun.finished) {
    if (!options.force) {
      return { started: false, reason: 'BUSY', state: currentPageState() };
    }
    // 重新翻译/切换显示方式：中止当前运行，稍后整体恢复再重译。
    pageRun.abort.abort();
    pageRun.finished = true;
    pageRun = null;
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
      display: options.display ?? settings.pageDisplay,
      translatedCount,
      autoSaveStatus: translatedCount > 0 ? lastPageState.autoSaveStatus ?? 'none' : 'none',
    };
    broadcastProgress(lastPageState.state);
    return { started: false, reason: 'NO_BLOCKS', state: currentPageState() };
  }

  const style = settings.bilingualStyle;
  const display = options.display ?? settings.pageDisplay;
  pageAutoSaveSeq += 1;
  const run: PageRun = {
    abort: new AbortController(),
    total: blocks.length,
    done: 0,
    failed: 0,
    style,
    display,
    finished: false,
  };
  pageRun = run;
  lastPageState = {
    state: 'translating',
    done: 0,
    total: blocks.length,
    failed: 0,
    style,
    display,
    translatedCount: countTranslated(),
    autoSaveStatus: 'none',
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
    display: run.display,
    translatedCount: countTranslated(),
    autoSaveStatus: 'none',
  };
  broadcastProgress('stopped');
}

function restorePageTranslations(options: { silent?: boolean } = {}): void {
  pageAutoSaveSeq += 1;
  if (pageRun && !pageRun.finished) {
    pageRun.abort.abort();
    pageRun.finished = true;
    pageRun = null;
  }
  // 仅译文节点：把保存在元素内的原始子节点移回原位；
  // 旧版本（序列化为 HTML）留下的状态仍按原方式还原。双语节点只需移除插入的译文节点。
  document.querySelectorAll('[data-snow-translated]').forEach((node) => {
    const wrapper = node.querySelector(':scope > [data-snow-orig-nodes="1"]');
    if (wrapper) {
      while (wrapper.firstChild) node.insertBefore(wrapper.firstChild, wrapper);
      wrapper.remove();
      node.querySelectorAll(':scope > [data-snow-trans="1"]').forEach((translated) => translated.remove());
      return;
    }
    const origHtml = node.getAttribute('data-snow-orig-html');
    if (origHtml !== null) node.innerHTML = origHtml;
  });
  document.querySelectorAll('[data-snow-trans="1"]').forEach((node) => node.remove());
  document.querySelectorAll('[data-snow-translated]').forEach((node) => {
    node.removeAttribute('data-snow-translated');
    node.removeAttribute('data-snow-orig');
    node.removeAttribute('data-snow-orig-html');
    node.removeAttribute('data-snow-style');
    node.removeAttribute('data-snow-display');
    node.removeAttribute('data-snow-trans-text');
  });
  lastPageState = {
    state: 'idle',
    done: 0,
    total: 0,
    failed: 0,
    style: settings.bilingualStyle,
    display: settings.pageDisplay,
    translatedCount: 0,
    autoSaveStatus: 'none',
  };
  if (!options.silent) broadcastProgress('idle');
}

/** 收集当前页面已翻译的块（整页翻译自动保存与 popup 调试使用）。 */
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

/** 整页翻译完成/停止后自动保存已翻译块（kind=article）；失败不弹错误，只更新状态。 */
async function autoSavePageArticle(): Promise<void> {
  const token = pageAutoSaveSeq;
  const input = buildAutoArticlePassage(collectTranslatedPassage());
  if (!input) return;

  lastPageState = { ...lastPageState, autoSaveStatus: 'saving' };
  broadcastProgress(lastPageState.state);
  const result = await sendToBackground<SavePassageResult>({
    type: 'savePassage',
    ...input,
  });
  if (token !== pageAutoSaveSeq || lastPageState.state === 'idle') return;

  const status: AutoSaveStatus = result.ok ? autoSaveStatusFromResult(result.data) : 'error';
  lastPageState = { ...lastPageState, autoSaveStatus: status };
  broadcastProgress(lastPageState.state);
  if (result.ok) notifyDroppedQueuedItems(result.data.dropped);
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
          sendResponse(
            okResult(
              startPageTranslation({ force: Boolean(message.force), display: message.display }),
            ),
          );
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
        void openTranslationCard(text, { rect, context, sourceUrl: location.href });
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
