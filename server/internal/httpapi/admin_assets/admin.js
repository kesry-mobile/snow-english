/* 雪英语管理后台（原生 JS，无外部依赖）
 * - 所有服务端/用户文本一律通过 textContent 渲染，避免 XSS。
 * - 所有 API 走同源 /api/v1，token 存在 localStorage 的 snow_admin_token。
 */
(function () {
  'use strict';

  const TOKEN_KEY = 'snow_admin_token';
  const API_BASE = '/api/v1';
  const PAGE_LIMIT = 50;

  const LEVELS = [
    { value: 'primary', label: '小学' },
    { value: 'junior', label: '初中' },
    { value: 'senior', label: '高中' },
    { value: 'cet4', label: 'CET-4' },
  ];
  const LEVEL_LABELS = {};
  for (const level of LEVELS) LEVEL_LABELS[level.value] = level.label;

  const ROLE_LABELS = { admin: '管理员', user: '普通用户' };
  const STATUS_LABELS = { active: '正常', pending: '待审核', disabled: '已禁用' };
  const KIND_LABELS = { sentence: '句子', article: '文章' };
  const SOURCE_LABELS = { seed: '种子', admin: '后台' };
  const REG_LABELS = { open: '开放注册', approval: '注册需审核', closed: '关闭注册' };

  const IMPORT_LEVELS = [
    { value: 'primary', label: '小学' },
    { value: 'junior', label: '初中' },
    { value: 'senior', label: '高中' },
    { value: 'college', label: '大学' },
    { value: 'cet4', label: 'CET-4' },
    { value: 'domain', label: '专业领域' },
  ];
  const IMPORT_LEVEL_LABELS = {};
  for (const level of IMPORT_LEVELS) IMPORT_LEVEL_LABELS[level.value] = level.label;
  const IMPORT_STATUS_LABELS = { draft: '草稿', published: '已发布' };
  const IMPORT_SOURCE_LABELS = { text: '粘贴文本', txt: 'TXT', md: 'Markdown', docx: 'Word', pdf: 'PDF' };
  const SENTENCE_KIND_LABELS = { short: '短句', long: '长句', hard: '长难句' };
  const IMPORT_FILE_TYPES = ['.pdf', '.docx', '.txt', '.md'];
  const IMPORT_MAX_FILE_BYTES = 10 * 1024 * 1024;
  const IMPORT_MAX_TEXT = 200000;
  const IMPORT_UPLOAD_TIMEOUT_MS = 120000;
  const IMPORT_SENTENCE_LIMIT = 20;
  const IMPORT_WORD_LIMIT = 50;

  function createImportsState(seq) {
    return {
      items: [],
      nextCursor: '',
      status: '',
      level: '',
      seq: seq || 0,
      detail: {
        openId: 0,
        summary: null,
        summarySeq: 0,
        sentences: { items: [], nextCursor: '', kind: '', seq: 0 },
        words: { items: [], nextCursor: '', q: '', seq: 0 },
      },
    };
  }

  const state = {
    token: '',
    user: null,
    view: 'overview',
    overview: null,
    registrationMode: '',
    users: { items: [], nextCursor: '', q: '', status: '', seq: 0 },
    submissions: {
      usersLoaded: false,
      users: [],
      passages: { items: [], nextCursor: '', userId: '', kind: '', seq: 0 },
      wordbook: { items: [], nextCursor: '', userId: '', q: '', seq: 0 },
    },
    content: {
      tab: 'words',
      packsLoaded: false,
      packs: [],
      words: { items: [], nextCursor: '', pack: '', q: '', seq: 0 },
      grammar: { items: [], nextCursor: '', level: '', q: '', seq: 0 },
    },
    imports: createImportsState(0),
  };

  const dom = {
    loginView: document.getElementById('login-view'),
    loginForm: document.getElementById('login-form'),
    loginUsername: document.getElementById('login-username'),
    loginPassword: document.getElementById('login-password'),
    loginSubmit: document.getElementById('login-submit'),
    loginError: document.getElementById('login-error'),
    appView: document.getElementById('app-view'),
    pillVersion: document.getElementById('pill-version'),
    pillMode: document.getElementById('pill-mode'),
    currentUser: document.getElementById('current-user'),
    logoutBtn: document.getElementById('logout-btn'),
    overviewRefresh: document.getElementById('overview-refresh'),
    overviewContent: document.getElementById('overview-content'),
    usersQ: document.getElementById('users-q'),
    usersStatus: document.getElementById('users-status'),
    usersSearchBtn: document.getElementById('users-search-btn'),
    usersResetBtn: document.getElementById('users-reset-btn'),
    usersCreateBtn: document.getElementById('users-create-btn'),
    usersCount: document.getElementById('users-count'),
    usersTbody: document.getElementById('users-tbody'),
    usersEmpty: document.getElementById('users-empty'),
    usersMoreBtn: document.getElementById('users-more-btn'),
    passagesUser: document.getElementById('passages-user'),
    passagesKind: document.getElementById('passages-kind'),
    passagesSearchBtn: document.getElementById('passages-search-btn'),
    passagesTbody: document.getElementById('passages-tbody'),
    passagesEmpty: document.getElementById('passages-empty'),
    passagesMoreBtn: document.getElementById('passages-more-btn'),
    passagesCount: document.getElementById('passages-count'),
    wordbookUser: document.getElementById('wordbook-user'),
    wordbookQ: document.getElementById('wordbook-q'),
    wordbookSearchBtn: document.getElementById('wordbook-search-btn'),
    wordbookTbody: document.getElementById('wordbook-tbody'),
    wordbookEmpty: document.getElementById('wordbook-empty'),
    wordbookMoreBtn: document.getElementById('wordbook-more-btn'),
    wordbookCount: document.getElementById('wordbook-count'),
    contentTabWords: document.getElementById('content-tab-words'),
    contentTabGrammar: document.getElementById('content-tab-grammar'),
    contentWords: document.getElementById('content-words'),
    contentGrammar: document.getElementById('content-grammar'),
    wordsPack: document.getElementById('words-pack'),
    wordsQ: document.getElementById('words-q'),
    wordsSearchBtn: document.getElementById('words-search-btn'),
    wordsCreateBtn: document.getElementById('words-create-btn'),
    wordsCount: document.getElementById('words-count'),
    wordsTbody: document.getElementById('words-tbody'),
    wordsEmpty: document.getElementById('words-empty'),
    wordsMoreBtn: document.getElementById('words-more-btn'),
    grammarLevel: document.getElementById('grammar-level'),
    grammarQ: document.getElementById('grammar-q'),
    grammarSearchBtn: document.getElementById('grammar-search-btn'),
    grammarCreateBtn: document.getElementById('grammar-create-btn'),
    grammarCount: document.getElementById('grammar-count'),
    grammarTbody: document.getElementById('grammar-tbody'),
    grammarEmpty: document.getElementById('grammar-empty'),
    grammarMoreBtn: document.getElementById('grammar-more-btn'),
    importsForm: document.getElementById('imports-form'),
    importsTitle: document.getElementById('imports-title'),
    importsLevel: document.getElementById('imports-level'),
    importsDomain: document.getElementById('imports-domain'),
    importsDescription: document.getElementById('imports-description'),
    importsFile: document.getElementById('imports-file'),
    importsText: document.getElementById('imports-text'),
    importsSubmit: document.getElementById('imports-submit'),
    importsMessage: document.getElementById('imports-message'),
    importsRefresh: document.getElementById('imports-refresh'),
    importsStatus: document.getElementById('imports-status'),
    importsLevelFilter: document.getElementById('imports-level-filter'),
    importsCount: document.getElementById('imports-count'),
    importsTbody: document.getElementById('imports-tbody'),
    importsEmpty: document.getElementById('imports-empty'),
    importsMoreBtn: document.getElementById('imports-more-btn'),
    importDetail: document.getElementById('import-detail'),
    importDetailTitle: document.getElementById('import-detail-title'),
    importDetailSub: document.getElementById('import-detail-sub'),
    importDetailClose: document.getElementById('import-detail-close'),
    importDetailSummary: document.getElementById('import-detail-summary'),
    importSentencesFilters: document.getElementById('import-sentences-filters'),
    importSentencesList: document.getElementById('import-sentences-list'),
    importSentencesEmpty: document.getElementById('import-sentences-empty'),
    importSentencesCount: document.getElementById('import-sentences-count'),
    importSentencesMoreBtn: document.getElementById('import-sentences-more-btn'),
    importWordsQ: document.getElementById('import-words-q'),
    importWordsSearchBtn: document.getElementById('import-words-search-btn'),
    importWordsList: document.getElementById('import-words-list'),
    importWordsEmpty: document.getElementById('import-words-empty'),
    importWordsCount: document.getElementById('import-words-count'),
    importWordsMoreBtn: document.getElementById('import-words-more-btn'),
    settingsForm: document.getElementById('settings-form'),
    settingsSaveBtn: document.getElementById('settings-save-btn'),
    settingsMessage: document.getElementById('settings-message'),
    settingsCurrent: document.getElementById('settings-current'),
    modalRoot: document.getElementById('modal-root'),
    modalOverlay: document.getElementById('modal-overlay'),
    modalDialog: document.getElementById('modal-dialog'),
    modalTitle: document.getElementById('modal-title'),
    modalClose: document.getElementById('modal-close'),
    modalBody: document.getElementById('modal-body'),
    toastContainer: document.getElementById('toast-container'),
  };

  // -------------------------------------------------------------------------
  // 基础工具
  // -------------------------------------------------------------------------

  function el(tag, options, children) {
    const node = document.createElement(tag);
    const opts = options || {};
    if (opts.className) node.className = opts.className;
    if (opts.id) node.id = opts.id;
    if (opts.text !== undefined && opts.text !== null) node.textContent = String(opts.text);
    if (opts.title !== undefined && opts.title !== null) node.title = String(opts.title);
    if (opts.type !== undefined) node.type = opts.type;
    if (opts.value !== undefined && opts.value !== null) node.value = String(opts.value);
    if (opts.placeholder !== undefined && opts.placeholder !== null) node.placeholder = String(opts.placeholder);
    if (opts.checked) node.checked = true;
    if (opts.disabled) node.disabled = true;
    if (opts.hidden) node.hidden = true;
    if (opts.attrs) {
      for (const key of Object.keys(opts.attrs)) {
        const value = opts.attrs[key];
        if (value === undefined || value === null || value === false) continue;
        node.setAttribute(key, value === true ? '' : String(value));
      }
    }
    if (opts.on) {
      for (const event of Object.keys(opts.on)) node.addEventListener(event, opts.on[event]);
    }
    const list = Array.isArray(children) ? children : [children];
    for (const child of list) {
      if (child === undefined || child === null || child === false) continue;
      node.append(child instanceof Node ? child : document.createTextNode(String(child)));
    }
    return node;
  }

  function dash(value) {
    return value === undefined || value === null || value === '' ? '—' : String(value);
  }

  function formatTime(value) {
    if (!value) return '—';
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return String(value);
    const pad = (n) => String(n).padStart(2, '0');
    return (
      date.getFullYear() +
      '-' +
      pad(date.getMonth() + 1) +
      '-' +
      pad(date.getDate()) +
      ' ' +
      pad(date.getHours()) +
      ':' +
      pad(date.getMinutes())
    );
  }

  function truncate(value, max) {
    const text = value === undefined || value === null ? '' : String(value);
    if (text.length <= max) return text;
    return text.slice(0, max) + '…';
  }

  function pill(text, kind) {
    return el('span', { className: 'pill pill-' + (kind || 'muted'), text: text });
  }

  function actionButton(label, kind, onClick, options) {
    const opts = options || {};
    const btn = el('button', {
      className: 'btn btn-sm' + (kind ? ' btn-' + kind : ''),
      text: label,
      type: 'button',
      disabled: Boolean(opts.disabled),
      title: opts.title || '',
    });
    btn.addEventListener('click', function () {
      if (!btn.disabled) onClick();
    });
    return btn;
  }

  function textInput(options) {
    const opts = options || {};
    return el('input', {
      className: 'input',
      id: opts.id,
      type: opts.type || 'text',
      value: opts.value === undefined ? '' : opts.value,
      placeholder: opts.placeholder || '',
      attrs: opts.attrs,
    });
  }

  function textareaInput(options) {
    const opts = options || {};
    const ta = el('textarea', {
      className: 'textarea',
      id: opts.id,
      placeholder: opts.placeholder || '',
      attrs: { rows: String(opts.rows || 4) },
    });
    ta.value = opts.value === undefined ? '' : opts.value;
    return ta;
  }

  function selectInput(options) {
    const opts = options || {};
    const select = el('select', { className: 'select', id: opts.id });
    if (opts.includeEmpty) select.append(el('option', { value: '', text: opts.emptyLabel || '全部' }));
    for (const option of opts.options || []) {
      select.append(el('option', { value: String(option.value), text: option.label }));
    }
    const wanted = opts.value === undefined || opts.value === null ? '' : String(opts.value);
    select.value = wanted;
    if (select.value !== wanted) {
      select.value = opts.options && opts.options.length > 0 ? String(opts.options[0].value) : '';
    }
    return select;
  }

  function field(labelText, input, hint, className) {
    const wrapper = el('div', { className: 'field' + (className ? ' ' + className : '') });
    const label = el('label', { text: labelText });
    if (input.id) label.setAttribute('for', input.id);
    wrapper.append(label, input);
    if (hint) wrapper.append(el('p', { className: 'hint', text: hint }));
    return wrapper;
  }

  function toast(message, type) {
    const kind = type || 'info';
    const text = message === undefined || message === null || message === '' ? '操作完成' : String(message);
    const node = el('div', { className: 'toast toast-' + kind, text: text, attrs: { role: 'status' } });
    dom.toastContainer.append(node);
    window.setTimeout(function () {
      node.classList.add('toast-out');
      window.setTimeout(function () {
        node.remove();
      }, 220);
    }, kind === 'error' ? 4500 : 3200);
  }

  function showError(error) {
    if (error && error.silent) return;
    toast(error && error.message ? error.message : '操作失败，请稍后重试', 'error');
  }

  // -------------------------------------------------------------------------
  // API 客户端
  // -------------------------------------------------------------------------

  function ApiError(message, options) {
    const opts = options || {};
    this.name = 'ApiError';
    this.message = message;
    this.status = opts.status || 0;
    this.code = opts.code || '';
    this.silent = Boolean(opts.silent);
  }
  ApiError.prototype = Object.create(Error.prototype);
  ApiError.prototype.constructor = ApiError;

  function defaultErrorMessage(status) {
    if (status === 400) return '请求参数有误';
    if (status === 401) return '未登录或登录已过期';
    if (status === 403) return '没有权限执行该操作';
    if (status === 404) return '资源不存在';
    if (status === 409) return '操作冲突';
    if (status === 429) return '请求过于频繁，请稍后重试';
    if (status >= 500) return '服务器内部错误，请稍后重试';
    return '请求失败（HTTP ' + status + '）';
  }

  async function api(path, options) {
    const opts = options || {};
    const method = opts.method || 'GET';
    const auth = opts.auth !== false;
    const isForm = typeof FormData !== 'undefined' && opts.formData instanceof FormData;
    const headers = { Accept: 'application/json' };
    if (opts.body !== undefined && !isForm) headers['Content-Type'] = 'application/json';
    if (auth && state.token) headers.Authorization = 'Bearer ' + state.token;

    const timeoutMs =
      typeof opts.timeoutMs === 'number' && opts.timeoutMs > 0 ? opts.timeoutMs : 15000;
    const controller = new AbortController();
    const timer = window.setTimeout(function () {
      controller.abort();
    }, timeoutMs);

    let response;
    try {
      response = await fetch(API_BASE + path, {
        method: method,
        headers: headers,
        // FormData 由浏览器自动设置 multipart boundary，不能手动设置 Content-Type。
        body: isForm ? opts.formData : opts.body === undefined ? undefined : JSON.stringify(opts.body),
        signal: controller.signal,
      });
    } catch (error) {
      window.clearTimeout(timer);
      const aborted = error && error.name === 'AbortError';
      throw new ApiError(
        aborted
          ? opts.timeoutMessage || '请求超时，请稍后重试'
          : '网络请求失败，请检查服务是否运行',
        { code: 'NETWORK_ERROR' },
      );
    }
    window.clearTimeout(timer);

    let data = null;
    let raw = '';
    try {
      raw = await response.text();
    } catch (error) {
      raw = '';
    }
    if (raw) {
      try {
        data = JSON.parse(raw);
      } catch (error) {
        data = null;
      }
    }

    if (!response.ok) {
      const detail = data && data.error ? data.error : null;
      const code = detail && detail.code ? String(detail.code) : '';
      const message = detail && detail.message ? String(detail.message) : defaultErrorMessage(response.status);
      if (response.status === 401 && auth) {
        handleUnauthorized();
        throw new ApiError(message, { status: 401, code: code, silent: true });
      }
      throw new ApiError(message, { status: response.status, code: code });
    }
    return data;
  }

  // -------------------------------------------------------------------------
  // 登录 / 会话
  // -------------------------------------------------------------------------

  function clearToken() {
    state.token = '';
    state.user = null;
    window.localStorage.removeItem(TOKEN_KEY);
  }

  function resetStateAfterLogout() {
    state.overview = null;
    state.registrationMode = '';
    state.users = { items: [], nextCursor: '', q: '', status: '', seq: state.users.seq + 1 };
    state.submissions = {
      usersLoaded: false,
      users: [],
      passages: {
        items: [],
        nextCursor: '',
        userId: '',
        kind: '',
        seq: state.submissions.passages.seq + 1,
      },
      wordbook: {
        items: [],
        nextCursor: '',
        userId: '',
        q: '',
        seq: state.submissions.wordbook.seq + 1,
      },
    };
    state.content = {
      tab: 'words',
      packsLoaded: false,
      packs: [],
      words: { items: [], nextCursor: '', pack: '', q: '', seq: state.content.words.seq + 1 },
      grammar: { items: [], nextCursor: '', level: '', q: '', seq: state.content.grammar.seq + 1 },
    };
    state.imports = createImportsState(state.imports.seq + 1);
    const tables = [
      dom.usersTbody,
      dom.passagesTbody,
      dom.wordbookTbody,
      dom.wordsTbody,
      dom.grammarTbody,
      dom.importsTbody,
    ];
    for (const tbody of tables) tbody.replaceChildren();
    dom.overviewContent.replaceChildren();
    dom.usersQ.value = '';
    dom.usersStatus.value = '';
    dom.passagesUser.value = '';
    dom.passagesKind.value = '';
    dom.wordbookUser.value = '';
    dom.wordbookQ.value = '';
    dom.wordsPack.value = '';
    dom.wordsQ.value = '';
    dom.grammarLevel.value = '';
    dom.grammarQ.value = '';
    dom.settingsCurrent.textContent = '—';
    const radios = document.querySelectorAll('input[name="registration-mode"]');
    for (const radio of radios) radio.checked = false;
    resetImportsUi();
    updateTopbar();
  }

  function handleUnauthorized() {
    if (!state.token) return;
    clearToken();
    resetStateAfterLogout();
    closeModal();
    showLoginView('登录已过期，请重新登录');
  }

  function showLoginError(message) {
    dom.loginError.textContent = message || '登录失败';
    dom.loginError.hidden = false;
  }

  function showLoginView(message) {
    dom.appView.hidden = true;
    dom.loginView.hidden = false;
    dom.loginError.hidden = true;
    dom.loginError.textContent = '';
    if (message) {
      dom.loginError.textContent = message;
      dom.loginError.hidden = false;
    }
    dom.loginPassword.value = '';
    dom.loginSubmit.disabled = false;
    dom.loginSubmit.textContent = '登录';
    window.setTimeout(function () {
      if (dom.loginUsername.value.trim()) dom.loginPassword.focus();
      else dom.loginUsername.focus();
    }, 0);
  }

  function showAppView() {
    dom.loginView.hidden = true;
    dom.appView.hidden = false;
    updateTopbar();
    switchView('overview');
  }

  async function handleLoginSubmit(event) {
    event.preventDefault();
    const username = dom.loginUsername.value.trim();
    const password = dom.loginPassword.value;
    dom.loginError.hidden = true;
    dom.loginError.textContent = '';
    if (!username || !password) {
      showLoginError('请输入用户名和密码');
      return;
    }
    dom.loginSubmit.disabled = true;
    dom.loginSubmit.textContent = '登录中…';
    try {
      const data = await api('/auth/login', {
        method: 'POST',
        body: { username: username, password: password },
        auth: false,
      });
      if (!data || typeof data.token !== 'string' || !data.user) {
        throw new Error('登录响应格式异常');
      }
      if (data.user.role !== 'admin') {
        clearToken();
        throw new Error('非管理员账号，无法访问管理后台');
      }
      state.token = data.token;
      state.user = data.user;
      window.localStorage.setItem(TOKEN_KEY, data.token);
      dom.loginPassword.value = '';
      dom.loginError.hidden = true;
      showAppView();
    } catch (error) {
      showLoginError(error && error.message ? error.message : '登录失败，请稍后重试');
    } finally {
      dom.loginSubmit.disabled = false;
      dom.loginSubmit.textContent = '登录';
    }
  }

  function handleLogout() {
    clearToken();
    resetStateAfterLogout();
    closeModal();
    showLoginView();
  }

  function updateTopbar() {
    if (state.overview && state.overview.serverVersion) {
      dom.pillVersion.textContent = '服务端 v' + state.overview.serverVersion;
    } else {
      dom.pillVersion.textContent = '服务端版本 —';
    }
    const mode = state.registrationMode || (state.overview && state.overview.registrationMode) || '';
    dom.pillMode.textContent = mode ? '注册模式：' + (REG_LABELS[mode] || mode) : '注册模式 —';
    if (state.user) {
      const role = ROLE_LABELS[state.user.role] || state.user.role || '管理员';
      dom.currentUser.textContent = (state.user.username || 'admin') + '（' + role + '）';
    } else {
      dom.currentUser.textContent = '—';
    }
  }

  // -------------------------------------------------------------------------
  // 弹窗
  // -------------------------------------------------------------------------

  let modalCloseCallback = null;

  function openModal(options) {
    const opts = options || {};
    dom.modalTitle.textContent = opts.title || '';
    dom.modalBody.replaceChildren(opts.content);
    dom.modalDialog.classList.toggle('modal-sm', Boolean(opts.small));
    dom.modalRoot.hidden = false;
    document.body.classList.add('modal-open');
    modalCloseCallback = typeof opts.onClose === 'function' ? opts.onClose : null;
    window.setTimeout(function () {
      const focusable = dom.modalBody.querySelector(
        'input:not([type="hidden"]), select, textarea, button',
      );
      if (focusable && typeof focusable.focus === 'function') focusable.focus();
    }, 0);
  }

  function closeModal() {
    if (dom.modalRoot.hidden) return;
    dom.modalRoot.hidden = true;
    dom.modalBody.replaceChildren();
    dom.modalTitle.textContent = '';
    dom.modalDialog.classList.remove('modal-sm');
    document.body.classList.remove('modal-open');
    const callback = modalCloseCallback;
    modalCloseCallback = null;
    if (callback) callback();
  }

  function confirmDialog(options) {
    const opts = options || {};
    return new Promise(function (resolve) {
      let settled = false;
      const finish = function (value) {
        if (settled) return;
        settled = true;
        resolve(value);
      };
      const body = el('div', {}, [
        el('p', { className: 'confirm-message', text: opts.message || '' }),
        el('div', { className: 'form-actions' }, [
          el('button', {
            className: 'btn',
            text: '取消',
            type: 'button',
            on: {
              click: function () {
                finish(false);
                closeModal();
              },
            },
          }),
          el('button', {
            className: 'btn ' + (opts.danger ? 'btn-danger' : 'btn-primary'),
            text: opts.confirmLabel || '确认',
            type: 'button',
            on: {
              click: function () {
                finish(true);
                closeModal();
              },
            },
          }),
        ]),
      ]);
      openModal({
        title: opts.title || '请确认',
        content: body,
        small: true,
        onClose: function () {
          finish(false);
        },
      });
    });
  }

  function formDialog(options) {
    const opts = options || {};
    const form = el('form', { className: 'form', attrs: { novalidate: true } });
    const body = opts.buildBody();
    const errorBox = el('p', { className: 'form-error', hidden: true, attrs: { role: 'alert' } });
    const submitBtn = el('button', {
      className: 'btn btn-primary',
      text: opts.submitLabel || '保存',
      type: 'submit',
    });
    const cancelBtn = el('button', { className: 'btn', text: '取消', type: 'button' });
    cancelBtn.addEventListener('click', closeModal);
    const actions = el('div', { className: 'form-actions' }, [cancelBtn, submitBtn]);
    form.append(body, errorBox, actions);
    form.addEventListener('submit', async function (event) {
      event.preventDefault();
      if (submitBtn.disabled) return;
      errorBox.hidden = true;
      errorBox.textContent = '';
      submitBtn.disabled = true;
      const originalLabel = submitBtn.textContent;
      submitBtn.textContent = '保存中…';
      try {
        await opts.onSubmit();
        closeModal();
      } catch (error) {
        errorBox.textContent = error && error.message ? error.message : '保存失败，请稍后重试';
        errorBox.hidden = false;
        submitBtn.disabled = false;
        submitBtn.textContent = originalLabel;
        if (typeof errorBox.scrollIntoView === 'function') {
          errorBox.scrollIntoView({ block: 'nearest' });
        }
      }
    });
    openModal({ title: opts.title || '编辑', content: form, small: Boolean(opts.small) });
  }

  function detailList(rows) {
    return el(
      'div',
      { className: 'detail-list' },
      rows.map(function (row) {
        return el('div', { className: 'detail-row' }, [
          el('span', { className: 'detail-label', text: row[0] }),
          el('span', { className: 'detail-value', text: dash(row[1]) }),
        ]);
      }),
    );
  }

  function openDetailModal(title, rows) {
    openModal({ title: title, content: detailList(rows) });
  }

  // -------------------------------------------------------------------------
  // 导航
  // -------------------------------------------------------------------------

  function switchView(view) {
    state.view = view;
    const panels = document.querySelectorAll('.view');
    for (const panel of panels) {
      panel.hidden = panel.getAttribute('data-view-panel') !== view;
    }
    const tabs = document.querySelectorAll('.tab-btn');
    for (const tab of tabs) {
      tab.classList.toggle('active', tab.getAttribute('data-view') === view);
    }
    if (view === 'overview') {
      void loadOverview();
    } else if (view === 'users') {
      void loadUsers(true);
    } else if (view === 'submissions') {
      void loadSubmissions();
    } else if (view === 'content') {
      void loadContent();
    } else if (view === 'imports') {
      void loadImports(true);
    } else if (view === 'settings') {
      void loadSettings();
    }
  }

  // -------------------------------------------------------------------------
  // 概览
  // -------------------------------------------------------------------------

  function statGroup(title, entries) {
    const cards = entries.map(function (entry) {
      return el('div', { className: 'stat-card' }, [
        el('span', {
          className: 'stat-value',
          text: entry[1] === undefined || entry[1] === null ? '0' : String(entry[1]),
        }),
        el('span', { className: 'stat-label', text: entry[0] }),
      ]);
    });
    return el('div', { className: 'stat-group' }, [
      el('h3', { className: 'stat-group-title', text: title }),
      el('div', { className: 'stat-cards' }, cards),
    ]);
  }

  function metaRow(label, value) {
    return el('div', { className: 'meta-row' }, [
      el('span', { className: 'meta-label', text: label }),
      el('span', { className: 'meta-value', text: dash(value) }),
    ]);
  }

  function renderOverview(data) {
    dom.overviewContent.replaceChildren();
    if (!data) {
      dom.overviewContent.append(el('p', { className: 'empty', text: '暂无概览数据' }));
      return;
    }
    const users = data.users || {};
    const content = data.content || {};
    const submissions = data.submissions || {};
    const checkins = data.checkins || {};

    if ((users.pending || 0) > 0) {
      const banner = el('div', { className: 'banner banner-warn' }, [
        el('span', { className: 'banner-text', text: '有 ' + users.pending + ' 个待审核用户' }),
        el('button', {
          className: 'btn btn-sm btn-primary',
          text: '查看待审核用户',
          type: 'button',
          on: {
            click: function () {
              dom.usersStatus.value = 'pending';
              switchView('users');
            },
          },
        }),
      ]);
      dom.overviewContent.append(banner);
    }

    dom.overviewContent.append(
      el('div', { className: 'stat-grid' }, [
        statGroup('用户', [
          ['总数', users.total],
          ['正常', users.active],
          ['待审核', users.pending],
          ['已禁用', users.disabled],
          ['管理员', users.admins],
        ]),
        statGroup('内容', [
          ['词库包', content.packs],
          ['单词', content.words],
          ['语法点', content.grammar],
        ]),
        statGroup('提交', [
          ['句子/文章', submissions.passages],
          ['句子', submissions.sentences],
          ['单词本', submissions.wordbook],
        ]),
        statGroup('打卡', [
          ['累计打卡', checkins.total],
          ['今日打卡', checkins.today],
        ]),
      ]),
    );

    const mode = data.registrationMode || state.registrationMode || '';
    dom.overviewContent.append(
      el('div', { className: 'card' }, [
        el('h3', { text: '系统信息' }),
        el('div', { className: 'meta-list' }, [
          metaRow('注册模式', mode ? (REG_LABELS[mode] || mode) + '（' + mode + '）' : '—'),
          metaRow('服务端版本', data.serverVersion ? 'v' + data.serverVersion : '—'),
          metaRow('内容版本', data.contentVersion || '—'),
        ]),
      ]),
    );
  }

  async function loadOverview() {
    dom.overviewContent.replaceChildren(
      el('p', { className: 'loading', text: '正在加载概览…' }),
    );
    try {
      const data = await api('/admin/overview');
      state.overview = data;
      if (data && data.registrationMode) state.registrationMode = data.registrationMode;
      renderOverview(data);
      updateTopbar();
    } catch (error) {
      showError(error);
      dom.overviewContent.replaceChildren(
        el('p', { className: 'empty', text: '概览加载失败，请稍后重试。' }),
      );
    }
  }

  // -------------------------------------------------------------------------
  // 用户管理
  // -------------------------------------------------------------------------

  function renderUserRow(user) {
    const isSelf = Boolean(state.user && state.user.id === user.id);
    const actions = el('div', { className: 'cell-actions' });
    if (user.status === 'pending') {
      actions.append(actionButton('批准', 'primary', function () { void approveUser(user); }));
      actions.append(
        actionButton('禁用', 'warn', function () { void disableUser(user); }, {
          disabled: isSelf,
          title: isSelf ? '不能禁用自己' : '',
        }),
      );
    } else if (user.status === 'active') {
      actions.append(
        actionButton('禁用', 'warn', function () { void disableUser(user); }, {
          disabled: isSelf,
          title: isSelf ? '不能禁用自己' : '',
        }),
      );
    } else if (user.status === 'disabled') {
      actions.append(actionButton('启用', 'primary', function () { void enableUser(user); }));
    }
    if (user.role === 'admin') {
      actions.append(
        actionButton('设为普通用户', '', function () { void changeRole(user, 'user'); }, {
          disabled: isSelf,
          title: isSelf ? '不能修改自己的角色' : '',
        }),
      );
    } else {
      actions.append(
        actionButton('设为管理员', '', function () { void changeRole(user, 'admin'); }),
      );
    }
    actions.append(actionButton('重置密码', '', function () { resetPassword(user); }));
    actions.append(
      actionButton('删除', 'danger', function () { void deleteUser(user); }, {
        disabled: isSelf,
        title: isSelf ? '不能删除自己' : '',
      }),
    );

    const stats = user.stats || {};
    const statsText = user.stats
      ? '词 ' + (stats.wordbook || 0) + ' · 文 ' + (stats.passages || 0) + ' · 卡 ' + (stats.checkins || 0)
      : '—';

    const userCell = el('td', {}, [
      el('div', { className: 'cell-main', text: dash(user.username) }),
      isSelf ? el('div', { className: 'cell-sub', text: '当前登录账号' }) : null,
    ]);

    return el('tr', {}, [
      el('td', { text: dash(user.id) }),
      userCell,
      el('td', { text: dash(user.displayName) }),
      el('td', {}, [
        pill(ROLE_LABELS[user.role] || user.role || '—', user.role === 'admin' ? 'info' : 'muted'),
      ]),
      el('td', {}, [
        pill(
          STATUS_LABELS[user.status] || user.status || '—',
          user.status === 'active' ? 'ok' : user.status === 'pending' ? 'warn' : 'danger',
        ),
      ]),
      el('td', { text: dash(user.dailyGoal) }),
      el('td', { text: statsText }),
      el('td', { text: formatTime(user.createdAt) }),
      el('td', {}, [actions]),
    ]);
  }

  function renderUsers() {
    const list = state.users.items;
    dom.usersTbody.replaceChildren();
    if (list.length === 0) {
      dom.usersEmpty.hidden = false;
      dom.usersMoreBtn.hidden = true;
      dom.usersCount.textContent = '共 0 条';
      return;
    }
    dom.usersEmpty.hidden = true;
    for (const user of list) dom.usersTbody.append(renderUserRow(user));
    dom.usersCount.textContent =
      '共 ' + list.length + ' 条' + (state.users.nextCursor ? '（还有更多）' : '');
    dom.usersMoreBtn.hidden = !state.users.nextCursor;
  }

  async function loadUsers(reset) {
    const isReset = reset !== false;
    if (isReset) {
      state.users.q = dom.usersQ.value.trim();
      state.users.status = dom.usersStatus.value;
      state.users.items = [];
      state.users.nextCursor = '';
    }
    const seq = ++state.users.seq;
    const params = new URLSearchParams({ limit: String(PAGE_LIMIT) });
    if (state.users.q) params.set('q', state.users.q);
    if (state.users.status) params.set('status', state.users.status);
    if (!isReset && state.users.nextCursor) params.set('cursor', state.users.nextCursor);
    if (isReset) {
      dom.usersTbody.replaceChildren(
        el('tr', {}, [el('td', { className: 'table-loading', attrs: { colspan: '9' }, text: '加载中…' })]),
      );
      dom.usersEmpty.hidden = true;
    }
    try {
      const data = await api('/admin/users?' + params.toString());
      if (seq !== state.users.seq) return;
      const items = Array.isArray(data && data.items) ? data.items : [];
      state.users.items = isReset ? items : state.users.items.concat(items);
      state.users.nextCursor = (data && data.nextCursor) || '';
      renderUsers();
    } catch (error) {
      if (seq !== state.users.seq) return;
      showError(error);
      if (isReset) {
        state.users.items = [];
        state.users.nextCursor = '';
        renderUsers();
      }
    }
  }

  async function patchUser(user, patch, successMessage) {
    try {
      await api('/admin/users/' + user.id, { method: 'PATCH', body: patch });
      toast(successMessage, 'success');
      state.submissions.usersLoaded = false;
      await loadUsers(true);
      void loadOverview();
    } catch (error) {
      showError(error);
    }
  }

  async function approveUser(user) {
    const ok = await confirmDialog({
      title: '批准用户',
      message: '批准用户 ' + user.username + ' 登录？批准后账号状态变为“正常”。',
      confirmLabel: '批准',
    });
    if (!ok) return;
    await patchUser(user, { status: 'active' }, '已批准用户');
  }

  async function disableUser(user) {
    const ok = await confirmDialog({
      title: '禁用用户',
      message: '禁用用户 ' + user.username + '？禁用后该用户已登录的 token 会立即失效。',
      confirmLabel: '禁用',
      danger: true,
    });
    if (!ok) return;
    await patchUser(user, { status: 'disabled' }, '已禁用用户');
  }

  async function enableUser(user) {
    const ok = await confirmDialog({
      title: '启用用户',
      message: '启用用户 ' + user.username + '？启用后该用户可以正常登录。',
      confirmLabel: '启用',
    });
    if (!ok) return;
    await patchUser(user, { status: 'active' }, '已启用用户');
  }

  async function changeRole(user, role) {
    const roleLabel = ROLE_LABELS[role] || role;
    const ok = await confirmDialog({
      title: '修改角色',
      message: '将用户 ' + user.username + ' 设为“' + roleLabel + '”？',
      confirmLabel: '确认',
    });
    if (!ok) return;
    await patchUser(user, { role: role }, '已设为' + roleLabel);
  }

  function resetPassword(user) {
    const input = textInput({
      id: 'reset-password',
      type: 'password',
      placeholder: '至少 8 位',
      attrs: { autocomplete: 'new-password' },
    });
    formDialog({
      title: '重置密码 · ' + user.username,
      submitLabel: '重置密码',
      small: true,
      buildBody: function () {
        return el('div', { className: 'form-fields' }, [
          el('p', { className: 'sub', text: '为用户 ' + user.username + ' 设置新密码（8–128 位）。' }),
          field('新密码', input),
        ]);
      },
      onSubmit: async function () {
        const password = input.value;
        if (password.length < 8 || password.length > 128) {
          throw new Error('密码长度需为 8–128 位');
        }
        await api('/admin/users/' + user.id, { method: 'PATCH', body: { password: password } });
        // 服务端 v0.5.1 起，重置密码会让该账号已签发的登录令牌全部失效：
        // 重置的是当前登录的管理员自己时，直接回到登录页，而不是等下一个请求报 401。
        if (state.user && state.user.id === user.id) {
          toast('密码已重置，请使用新密码重新登录', 'success');
          handleLogout();
          return;
        }
        toast('密码已重置', 'success');
        await loadUsers(true);
        void loadOverview();
      },
    });
  }

  function openCreateUserForm() {
    const username = textInput({
      id: 'user-username',
      placeholder: '3–32 位字母、数字或下划线',
      attrs: { autocomplete: 'off' },
    });
    const password = textInput({
      id: 'user-password',
      type: 'password',
      placeholder: '至少 8 位',
      attrs: { autocomplete: 'new-password' },
    });
    const displayName = textInput({
      id: 'user-display-name',
      placeholder: '可选，默认同用户名',
    });
    const role = selectInput({
      id: 'user-role',
      options: [
        { value: 'user', label: '普通用户' },
        { value: 'admin', label: '管理员' },
      ],
      value: 'user',
    });
    const status = selectInput({
      id: 'user-status',
      options: [
        { value: 'active', label: '正常' },
        { value: 'pending', label: '待审核' },
        { value: 'disabled', label: '已禁用' },
      ],
      value: 'active',
    });
    const dailyGoal = textInput({
      id: 'user-daily-goal',
      type: 'number',
      value: '20',
      attrs: { min: '5', max: '500', step: '1' },
    });
    const body = el('div', { className: 'form-grid' }, [
      field('用户名 *', username),
      field('密码 *', password),
      field('显示名', displayName),
      field('角色', role),
      field('状态', status),
      field('每日目标（5–500）', dailyGoal),
    ]);
    formDialog({
      title: '新建用户',
      submitLabel: '创建用户',
      buildBody: function () {
        return body;
      },
      onSubmit: async function () {
        const uname = username.value.trim();
        const pwd = password.value;
        if (!/^[A-Za-z0-9_]{3,32}$/.test(uname)) {
          throw new Error('用户名需为 3–32 位字母、数字或下划线');
        }
        if (pwd.length < 8 || pwd.length > 128) {
          throw new Error('密码长度需为 8–128 位');
        }
        const goal = Number(dailyGoal.value);
        if (!Number.isInteger(goal) || goal < 5 || goal > 500) {
          throw new Error('每日目标需为 5–500 的整数');
        }
        const display = displayName.value.trim();
        if (display.length > 64) throw new Error('显示名称不能超过 64 个字符');
        await api('/admin/users', {
          method: 'POST',
          body: {
            username: uname,
            password: pwd,
            displayName: display,
            role: role.value,
            status: status.value,
            dailyGoal: goal,
          },
        });
        toast('用户已创建', 'success');
        state.submissions.usersLoaded = false;
        await loadUsers(true);
        void loadOverview();
      },
    });
  }

  async function deleteUser(user) {
    const ok = await confirmDialog({
      title: '删除用户',
      message:
        '删除用户 ' +
        user.username +
        '？该用户的单词本、学习进度、打卡、句子/文章会一并删除，且不可恢复。',
      confirmLabel: '删除',
      danger: true,
    });
    if (!ok) return;
    try {
      await api('/admin/users/' + user.id, { method: 'DELETE' });
      toast('用户已删除', 'success');
      state.submissions.usersLoaded = false;
      await loadUsers(true);
      void loadOverview();
    } catch (error) {
      showError(error);
    }
  }

  // -------------------------------------------------------------------------
  // 提交内容
  // -------------------------------------------------------------------------

  function fillUserSelect(select, users, selectedValue) {
    const current = selectedValue ? String(selectedValue) : '';
    select.replaceChildren(el('option', { value: '', text: '全部用户' }));
    for (const user of users) {
      select.append(
        el('option', {
          value: String(user.id),
          text: (user.username || '用户') + '（#' + user.id + '）',
        }),
      );
    }
    if (current) {
      const exists = Array.from(select.options).some(function (option) {
        return option.value === current;
      });
      // 用户超过一页（200）时保留当前筛选值；否则视为已删除用户，回退到“全部用户”。
      if (!exists && users.length >= 200) {
        select.append(el('option', { value: current, text: '用户 #' + current }));
      }
    }
    select.value = current;
    if (select.value !== current) select.value = '';
  }

  async function ensureSubmissionUsers() {
    if (state.submissions.usersLoaded) return;
    try {
      const data = await api('/admin/users?limit=200');
      const users = Array.isArray(data && data.items) ? data.items : [];
      state.submissions.users = users;
      fillUserSelect(dom.passagesUser, users, dom.passagesUser.value);
      fillUserSelect(dom.wordbookUser, users, dom.wordbookUser.value);
      state.submissions.usersLoaded = true;
    } catch (error) {
      showError(error);
    }
  }

  function userLabel(item) {
    if (!item) return '—';
    if (item.username) return item.username + '（#' + item.userId + '）';
    return '#' + dash(item.userId);
  }

  function openPassagePreview(passage) {
    openDetailModal('句子/文章预览 #' + dash(passage.id), [
      ['ID', passage.id],
      ['用户', userLabel(passage)],
      ['类型', KIND_LABELS[passage.kind] || passage.kind],
      ['标题', passage.title || '—'],
      [
        '句子 / 单词 / 语法',
        (passage.sentenceCount || 0) + ' / ' + (passage.wordCount || 0) + ' / ' + (passage.grammarCount || 0),
      ],
      ['来源 URL', passage.sourceUrl || '—'],
      ['创建时间', formatTime(passage.createdAt)],
      ['更新时间', formatTime(passage.updatedAt)],
      ['预览', passage.preview || '—'],
    ]);
  }

  function renderPassages() {
    const list = state.submissions.passages.items;
    dom.passagesTbody.replaceChildren();
    if (list.length === 0) {
      dom.passagesEmpty.hidden = false;
      dom.passagesMoreBtn.hidden = true;
      dom.passagesCount.textContent = '共 0 条';
      return;
    }
    dom.passagesEmpty.hidden = true;
    for (const passage of list) {
      const kindLabel = KIND_LABELS[passage.kind] || passage.kind || '—';
      const preview = passage.preview || '';
      const sourceUrl = passage.sourceUrl || '';
      const actions = el('div', { className: 'cell-actions' }, [
        actionButton('预览', '', function () { openPassagePreview(passage); }),
        actionButton('删除', 'danger', function () { void deletePassage(passage); }),
      ]);
      dom.passagesTbody.append(
        el('tr', {}, [
          el('td', { text: dash(passage.id) }),
          el('td', { text: userLabel(passage) }),
          el('td', {}, [pill(kindLabel, passage.kind === 'article' ? 'info' : 'muted')]),
          el('td', { text: dash(passage.title) }),
          el('td', {}, [el('div', { className: 'truncate', text: preview || '—', title: preview })]),
          el('td', {
            text:
              (passage.sentenceCount || 0) +
              ' / ' +
              (passage.wordCount || 0) +
              ' / ' +
              (passage.grammarCount || 0),
          }),
          el('td', {}, [el('div', { className: 'truncate', text: sourceUrl || '—', title: sourceUrl })]),
          el('td', { text: formatTime(passage.createdAt) }),
          el('td', {}, [actions]),
        ]),
      );
    }
    dom.passagesCount.textContent =
      '共 ' + list.length + ' 条' + (state.submissions.passages.nextCursor ? '（还有更多）' : '');
    dom.passagesMoreBtn.hidden = !state.submissions.passages.nextCursor;
  }

  async function loadPassages(reset) {
    const isReset = reset !== false;
    if (isReset) {
      state.submissions.passages.userId = dom.passagesUser.value;
      state.submissions.passages.kind = dom.passagesKind.value;
      state.submissions.passages.items = [];
      state.submissions.passages.nextCursor = '';
    }
    const seq = ++state.submissions.passages.seq;
    const params = new URLSearchParams({ limit: String(PAGE_LIMIT) });
    if (state.submissions.passages.userId) params.set('userId', state.submissions.passages.userId);
    if (state.submissions.passages.kind) params.set('kind', state.submissions.passages.kind);
    if (!isReset && state.submissions.passages.nextCursor) {
      params.set('cursor', state.submissions.passages.nextCursor);
    }
    if (isReset) {
      dom.passagesTbody.replaceChildren(
        el('tr', {}, [el('td', { className: 'table-loading', attrs: { colspan: '9' }, text: '加载中…' })]),
      );
      dom.passagesEmpty.hidden = true;
    }
    try {
      const data = await api('/admin/passages?' + params.toString());
      if (seq !== state.submissions.passages.seq) return;
      const items = Array.isArray(data && data.items) ? data.items : [];
      state.submissions.passages.items = isReset
        ? items
        : state.submissions.passages.items.concat(items);
      state.submissions.passages.nextCursor = (data && data.nextCursor) || '';
      renderPassages();
    } catch (error) {
      if (seq !== state.submissions.passages.seq) return;
      showError(error);
      if (isReset) {
        state.submissions.passages.items = [];
        state.submissions.passages.nextCursor = '';
        renderPassages();
      }
    }
  }

  async function deletePassage(passage) {
    const kindLabel = KIND_LABELS[passage.kind] || '内容';
    const ok = await confirmDialog({
      title: '删除提交内容',
      message:
        '删除' +
        kindLabel +
        ' #' +
        passage.id +
        '（用户 ' +
        (passage.username || passage.userId) +
        '）？其句子与单词关联会一并删除，且不可恢复。',
      confirmLabel: '删除',
      danger: true,
    });
    if (!ok) return;
    try {
      await api('/admin/passages/' + passage.id, { method: 'DELETE' });
      toast('已删除提交内容', 'success');
      await loadPassages(true);
      void loadOverview();
    } catch (error) {
      showError(error);
    }
  }

  function renderWordbook() {
    const list = state.submissions.wordbook.items;
    dom.wordbookTbody.replaceChildren();
    if (list.length === 0) {
      dom.wordbookEmpty.hidden = false;
      dom.wordbookMoreBtn.hidden = true;
      dom.wordbookCount.textContent = '共 0 条';
      return;
    }
    dom.wordbookEmpty.hidden = true;
    for (const item of list) {
      const context = item.context || '';
      const sourceUrl = item.sourceUrl || '';
      const actions = el('div', { className: 'cell-actions' }, [
        actionButton('删除', 'danger', function () { void deleteWordbookItem(item); }),
      ]);
      dom.wordbookTbody.append(
        el('tr', {}, [
          el('td', { text: dash(item.id) }),
          el('td', { text: userLabel(item) }),
          el('td', {}, [el('div', { className: 'cell-main', text: dash(item.word) })]),
          el('td', { text: dash(item.translation) }),
          el('td', { text: dash(item.phonetic) }),
          el('td', {}, [
            pill(SOURCE_LABELS[item.source] || item.source || '—', item.source === 'admin' ? 'info' : 'muted'),
          ]),
          el('td', {}, [pill(item.status || '—', 'muted')]),
          el('td', {}, [
            el('div', {
              className: 'truncate',
              text: context || sourceUrl || '—',
              title: [context, sourceUrl].filter(Boolean).join('\n'),
            }),
          ]),
          el('td', { text: formatTime(item.createdAt) }),
          el('td', {}, [actions]),
        ]),
      );
    }
    dom.wordbookCount.textContent =
      '共 ' + list.length + ' 条' + (state.submissions.wordbook.nextCursor ? '（还有更多）' : '');
    dom.wordbookMoreBtn.hidden = !state.submissions.wordbook.nextCursor;
  }

  async function loadWordbook(reset) {
    const isReset = reset !== false;
    if (isReset) {
      state.submissions.wordbook.userId = dom.wordbookUser.value;
      state.submissions.wordbook.q = dom.wordbookQ.value.trim();
      state.submissions.wordbook.items = [];
      state.submissions.wordbook.nextCursor = '';
    }
    const seq = ++state.submissions.wordbook.seq;
    const params = new URLSearchParams({ limit: String(PAGE_LIMIT) });
    if (state.submissions.wordbook.userId) params.set('userId', state.submissions.wordbook.userId);
    if (state.submissions.wordbook.q) params.set('q', state.submissions.wordbook.q);
    if (!isReset && state.submissions.wordbook.nextCursor) {
      params.set('cursor', state.submissions.wordbook.nextCursor);
    }
    if (isReset) {
      dom.wordbookTbody.replaceChildren(
        el('tr', {}, [el('td', { className: 'table-loading', attrs: { colspan: '10' }, text: '加载中…' })]),
      );
      dom.wordbookEmpty.hidden = true;
    }
    try {
      const data = await api('/admin/wordbook?' + params.toString());
      if (seq !== state.submissions.wordbook.seq) return;
      const items = Array.isArray(data && data.items) ? data.items : [];
      state.submissions.wordbook.items = isReset
        ? items
        : state.submissions.wordbook.items.concat(items);
      state.submissions.wordbook.nextCursor = (data && data.nextCursor) || '';
      renderWordbook();
    } catch (error) {
      if (seq !== state.submissions.wordbook.seq) return;
      showError(error);
      if (isReset) {
        state.submissions.wordbook.items = [];
        state.submissions.wordbook.nextCursor = '';
        renderWordbook();
      }
    }
  }

  async function deleteWordbookItem(item) {
    const ok = await confirmDialog({
      title: '删除单词本条目',
      message:
        '删除单词本条目 #' +
        item.id +
        '（用户 ' +
        (item.username || item.userId) +
        '，单词 ' +
        (item.word || '—') +
        '）？不可恢复。',
      confirmLabel: '删除',
      danger: true,
    });
    if (!ok) return;
    try {
      await api('/admin/wordbook/' + item.id, { method: 'DELETE' });
      toast('已删除单词本条目', 'success');
      await loadWordbook(true);
      void loadOverview();
    } catch (error) {
      showError(error);
    }
  }

  async function loadSubmissions() {
    await ensureSubmissionUsers();
    await Promise.all([loadPassages(true), loadWordbook(true)]);
  }

  // -------------------------------------------------------------------------
  // 内容管理
  // -------------------------------------------------------------------------

  function switchContentTab(tab) {
    state.content.tab = tab === 'grammar' ? 'grammar' : 'words';
    const isWords = state.content.tab === 'words';
    dom.contentTabWords.classList.toggle('active', isWords);
    dom.contentTabGrammar.classList.toggle('active', !isWords);
    dom.contentTabWords.setAttribute('aria-selected', isWords ? 'true' : 'false');
    dom.contentTabGrammar.setAttribute('aria-selected', isWords ? 'false' : 'true');
    dom.contentWords.hidden = !isWords;
    dom.contentGrammar.hidden = isWords;
  }

  function fillPackFilter(select, packs, selectedValue) {
    const current = selectedValue ? String(selectedValue) : '';
    select.replaceChildren(el('option', { value: '', text: '全部词库' }));
    for (const pack of packs) {
      select.append(
        el('option', {
          value: String(pack.code),
          text: (pack.name || pack.code) + '（' + pack.code + '）',
        }),
      );
    }
    select.value = current;
    if (select.value !== current) select.value = '';
  }

  async function loadPacks() {
    try {
      const data = await api('/admin/packs');
      const packs = Array.isArray(data && data.items) ? data.items : [];
      state.content.packs = packs;
      state.content.packsLoaded = true;
      fillPackFilter(dom.wordsPack, packs, dom.wordsPack.value);
    } catch (error) {
      showError(error);
    }
  }

  function renderWords() {
    const list = state.content.words.items;
    dom.wordsTbody.replaceChildren();
    if (list.length === 0) {
      dom.wordsEmpty.hidden = false;
      dom.wordsMoreBtn.hidden = true;
      dom.wordsCount.textContent = '共 0 条';
      return;
    }
    dom.wordsEmpty.hidden = true;
    for (const word of list) {
      const definitions = Array.isArray(word.definitions) ? word.definitions : null;
      const firstMeaning = definitions && definitions.length > 0 ? definitions[0].meaning : '';
      const meaningText = definitions
        ? definitions.length > 1
          ? (firstMeaning || '—') + '（共 ' + definitions.length + ' 条）'
          : firstMeaning || '—'
        : '—';
      const phonetics = [word.phoneticUk, word.phoneticUs].filter(Boolean).join(' / ') || '—';
      const tags = Array.isArray(word.tags) ? word.tags : [];
      const actions = el('div', { className: 'cell-actions' }, [
        actionButton('编辑', '', function () { void openWordForm(word); }),
        actionButton('删除', 'danger', function () { void deleteWord(word); }),
      ]);
      const wordCell = el('td', {}, [
        el('div', { className: 'cell-main', text: dash(word.headword) }),
      ]);
      if (tags.length > 0) {
        wordCell.append(
          el(
            'div',
            { className: 'tags' },
            tags.map(function (tag) {
              return el('span', { className: 'tag', text: String(tag) });
            }),
          ),
        );
      }
      dom.wordsTbody.append(
        el('tr', {}, [
          el('td', { text: dash(word.id) }),
          el('td', { text: dash(word.packCode) }),
          wordCell,
          el('td', { text: phonetics }),
          el('td', { text: dash(word.partOfSpeech) }),
          el('td', { text: meaningText }),
          el('td', { text: dash(word.difficulty) }),
          el('td', {}, [
            pill(SOURCE_LABELS[word.source] || word.source || '—', word.source === 'admin' ? 'info' : 'muted'),
          ]),
          el('td', { text: formatTime(word.updatedAt) }),
          el('td', {}, [actions]),
        ]),
      );
    }
    dom.wordsCount.textContent =
      '共 ' + list.length + ' 条' + (state.content.words.nextCursor ? '（还有更多）' : '');
    dom.wordsMoreBtn.hidden = !state.content.words.nextCursor;
  }

  async function loadWords(reset) {
    const isReset = reset !== false;
    if (isReset) {
      state.content.words.pack = dom.wordsPack.value;
      state.content.words.q = dom.wordsQ.value.trim();
      state.content.words.items = [];
      state.content.words.nextCursor = '';
    }
    const seq = ++state.content.words.seq;
    const params = new URLSearchParams({ limit: String(PAGE_LIMIT) });
    if (state.content.words.pack) params.set('pack', state.content.words.pack);
    if (state.content.words.q) params.set('q', state.content.words.q);
    if (!isReset && state.content.words.nextCursor) {
      params.set('cursor', state.content.words.nextCursor);
    }
    if (isReset) {
      dom.wordsTbody.replaceChildren(
        el('tr', {}, [el('td', { className: 'table-loading', attrs: { colspan: '10' }, text: '加载中…' })]),
      );
      dom.wordsEmpty.hidden = true;
    }
    try {
      const data = await api('/admin/words?' + params.toString());
      if (seq !== state.content.words.seq) return;
      const items = Array.isArray(data && data.items) ? data.items : [];
      state.content.words.items = isReset ? items : state.content.words.items.concat(items);
      state.content.words.nextCursor = (data && data.nextCursor) || '';
      renderWords();
    } catch (error) {
      if (seq !== state.content.words.seq) return;
      showError(error);
      if (isReset) {
        state.content.words.items = [];
        state.content.words.nextCursor = '';
        renderWords();
      }
    }
  }

  function renderGrammar() {
    const list = state.content.grammar.items;
    dom.grammarTbody.replaceChildren();
    if (list.length === 0) {
      dom.grammarEmpty.hidden = false;
      dom.grammarMoreBtn.hidden = true;
      dom.grammarCount.textContent = '共 0 条';
      return;
    }
    dom.grammarEmpty.hidden = true;
    for (const grammar of list) {
      const actions = el('div', { className: 'cell-actions' }, [
        actionButton('编辑', '', function () { void openGrammarForm(grammar); }),
        actionButton('删除', 'danger', function () { void deleteGrammar(grammar); }),
      ]);
      dom.grammarTbody.append(
        el('tr', {}, [
          el('td', { text: dash(grammar.id) }),
          el('td', {}, [pill(LEVEL_LABELS[grammar.level] || grammar.level || '—', 'muted')]),
          el('td', {}, [el('div', { className: 'cell-main', text: dash(grammar.title) })]),
          el('td', {}, [
            el('div', { className: 'truncate', text: grammar.summary || '—', title: grammar.summary || '' }),
          ]),
          el('td', {}, [
            pill(SOURCE_LABELS[grammar.source] || grammar.source || '—', grammar.source === 'admin' ? 'info' : 'muted'),
          ]),
          el('td', { text: formatTime(grammar.updatedAt) }),
          el('td', {}, [actions]),
        ]),
      );
    }
    dom.grammarCount.textContent =
      '共 ' + list.length + ' 条' + (state.content.grammar.nextCursor ? '（还有更多）' : '');
    dom.grammarMoreBtn.hidden = !state.content.grammar.nextCursor;
  }

  async function loadGrammar(reset) {
    const isReset = reset !== false;
    if (isReset) {
      state.content.grammar.level = dom.grammarLevel.value;
      state.content.grammar.q = dom.grammarQ.value.trim();
      state.content.grammar.items = [];
      state.content.grammar.nextCursor = '';
    }
    const seq = ++state.content.grammar.seq;
    const params = new URLSearchParams({ limit: String(PAGE_LIMIT) });
    if (state.content.grammar.level) params.set('level', state.content.grammar.level);
    if (state.content.grammar.q) params.set('q', state.content.grammar.q);
    if (!isReset && state.content.grammar.nextCursor) {
      params.set('cursor', state.content.grammar.nextCursor);
    }
    if (isReset) {
      dom.grammarTbody.replaceChildren(
        el('tr', {}, [el('td', { className: 'table-loading', attrs: { colspan: '7' }, text: '加载中…' })]),
      );
      dom.grammarEmpty.hidden = true;
    }
    try {
      const data = await api('/admin/grammar?' + params.toString());
      if (seq !== state.content.grammar.seq) return;
      const items = Array.isArray(data && data.items) ? data.items : [];
      state.content.grammar.items = isReset
        ? items
        : state.content.grammar.items.concat(items);
      state.content.grammar.nextCursor = (data && data.nextCursor) || '';
      renderGrammar();
    } catch (error) {
      if (seq !== state.content.grammar.seq) return;
      showError(error);
      if (isReset) {
        state.content.grammar.items = [];
        state.content.grammar.nextCursor = '';
        renderGrammar();
      }
    }
  }

  async function loadContent() {
    switchContentTab(state.content.tab);
    await loadPacks();
    await Promise.all([loadWords(true), loadGrammar(true)]);
  }

  // ---- JSON 字段解析与校验 ----

  function parseJsonField(raw, label) {
    const text = String(raw || '').trim();
    if (!text) return [];
    try {
      return JSON.parse(text);
    } catch (error) {
      throw new Error(label + ' 不是合法的 JSON：' + (error && error.message ? error.message : '解析失败'));
    }
  }

  function requireArray(value, label) {
    if (!Array.isArray(value)) throw new Error(label + ' 必须是 JSON 数组');
    return value;
  }

  function requireObject(value, label) {
    if (!value || typeof value !== 'object' || Array.isArray(value)) {
      throw new Error(label + ' 必须是 JSON 对象');
    }
    return value;
  }

  function requireString(value, label, options) {
    const opts = options || {};
    if (typeof value !== 'string') throw new Error(label + ' 必须是字符串');
    const trimmed = value.trim();
    if (!opts.allowEmpty && !trimmed) throw new Error(label + ' 不能为空');
    return trimmed;
  }

  function parseDefinitions(raw) {
    const value = requireArray(parseJsonField(raw, '释义'), '释义');
    return value.map(function (item, index) {
      const label = '释义第 ' + (index + 1) + ' 项';
      const obj = requireObject(item, label);
      return {
        pos: obj.pos === undefined ? '' : requireString(obj.pos, label + '的 pos', { allowEmpty: true }),
        meaning: requireString(obj.meaning, label + '的 meaning'),
        example: obj.example === undefined ? '' : requireString(obj.example, label + '的 example', { allowEmpty: true }),
        exampleZh:
          obj.exampleZh === undefined
            ? ''
            : requireString(obj.exampleZh, label + '的 exampleZh', { allowEmpty: true }),
      };
    });
  }

  function parsePhrases(raw) {
    const value = requireArray(parseJsonField(raw, '短语'), '短语');
    return value.map(function (item, index) {
      const label = '短语第 ' + (index + 1) + ' 项';
      const obj = requireObject(item, label);
      return {
        phrase: requireString(obj.phrase, label + '的 phrase'),
        meaning: obj.meaning === undefined ? '' : requireString(obj.meaning, label + '的 meaning', { allowEmpty: true }),
      };
    });
  }

  function parseTags(raw) {
    const value = requireArray(parseJsonField(raw, '标签'), '标签');
    return value.map(function (item, index) {
      return requireString(item, '标签第 ' + (index + 1) + ' 项');
    });
  }

  function parseSections(raw) {
    const value = requireArray(parseJsonField(raw, '段落'), '段落');
    return value.map(function (item, index) {
      const label = '段落第 ' + (index + 1) + ' 项';
      const obj = requireObject(item, label);
      return {
        heading: requireString(obj.heading, label + '的 heading'),
        body: requireString(obj.body, label + '的 body'),
      };
    });
  }

  function parseExamples(raw) {
    const value = requireArray(parseJsonField(raw, '例句'), '例句');
    return value.map(function (item, index) {
      const label = '例句第 ' + (index + 1) + ' 项';
      const obj = requireObject(item, label);
      return {
        en: requireString(obj.en, label + '的 en'),
        zh: obj.zh === undefined ? '' : requireString(obj.zh, label + '的 zh', { allowEmpty: true }),
      };
    });
  }

  function parseTips(raw) {
    const value = requireArray(parseJsonField(raw, '提示'), '提示');
    return value.map(function (item, index) {
      return requireString(item, '提示第 ' + (index + 1) + ' 项');
    });
  }

  async function openWordForm(existing) {
    let word = existing || null;
    if (word) {
      const hasFull =
        Array.isArray(word.definitions) && Array.isArray(word.phrases) && Array.isArray(word.tags);
      if (!hasFull) {
        try {
          const detail = await api('/words/' + word.id);
          if (detail && typeof detail === 'object') word = Object.assign({}, word, detail);
        } catch (error) {
          showError(error);
          return;
        }
      }
    }
    if (state.content.packs.length === 0) await loadPacks();
    const packOptions = state.content.packs.map(function (pack) {
      return { value: pack.code, label: (pack.name || pack.code) + '（' + pack.code + '）' };
    });
    if (word && word.packCode) {
      const exists = packOptions.some(function (option) {
        return option.value === word.packCode;
      });
      if (!exists) packOptions.unshift({ value: word.packCode, label: word.packCode });
    }
    if (packOptions.length === 0) {
      toast('词库列表为空，无法新增或编辑单词', 'error');
      return;
    }

    const packSelect = selectInput({
      id: 'word-pack',
      options: packOptions,
      value: word ? word.packCode || '' : state.content.words.pack || packOptions[0].value,
    });
    const headwordInput = textInput({
      id: 'word-headword',
      value: word ? word.headword || '' : '',
      placeholder: '如 abandon',
    });
    const phoneticUkInput = textInput({
      id: 'word-phonetic-uk',
      value: word ? word.phoneticUk || '' : '',
      placeholder: '如 /əˈbændən/',
    });
    const phoneticUsInput = textInput({
      id: 'word-phonetic-us',
      value: word ? word.phoneticUs || '' : '',
      placeholder: '如 /əˈbændən/',
    });
    const posInput = textInput({
      id: 'word-pos',
      value: word ? word.partOfSpeech || '' : '',
      placeholder: '如 v. / n. / adj.',
    });
    const difficultyInput = textInput({
      id: 'word-difficulty',
      type: 'number',
      value: word && word.difficulty ? String(word.difficulty) : '1',
      attrs: { min: '1', max: '5', step: '1' },
    });
    const audioUrlInput = textInput({
      id: 'word-audio',
      value: word ? word.audioUrl || '' : '',
      placeholder: 'https://...（可选）',
    });
    const tagsInput = textareaInput({
      id: 'word-tags',
      value: word && Array.isArray(word.tags) ? JSON.stringify(word.tags, null, 2) : '',
      placeholder: '["cet4", "core"]',
      rows: 2,
    });
    const definitionsInput = textareaInput({
      id: 'word-definitions',
      value:
        word && Array.isArray(word.definitions) ? JSON.stringify(word.definitions, null, 2) : '',
      placeholder:
        '[{"pos":"v.","meaning":"放弃；抛弃","example":"They abandoned the plan.","exampleZh":"他们放弃了这个计划。"}]',
      rows: 5,
    });
    const phrasesInput = textareaInput({
      id: 'word-phrases',
      value: word && Array.isArray(word.phrases) ? JSON.stringify(word.phrases, null, 2) : '',
      placeholder: '[{"phrase":"abandon oneself to","meaning":"沉溺于"}]',
      rows: 3,
    });

    const grid = el('div', { className: 'form-grid' }, [
      field('词库 *', packSelect),
      field('单词 *', headwordInput),
      field('英式音标', phoneticUkInput),
      field('美式音标', phoneticUsInput),
      field('词性', posInput),
      field('难度（1–5）', difficultyInput),
      field('音频地址（可选）', audioUrlInput),
      field('标签（JSON 数组）', tagsInput, '例如：["cet4", "core"]', 'field-full'),
      field(
        '释义（JSON 数组，至少一项）*',
        definitionsInput,
        '每项为 {pos, meaning, example, exampleZh}；例如：[{"pos":"v.","meaning":"放弃；抛弃","example":"They abandoned the plan.","exampleZh":"他们放弃了这个计划。"}]',
        'field-full',
      ),
      field(
        '短语（JSON 数组）',
        phrasesInput,
        '每项为 {phrase, meaning}；例如：[{"phrase":"abandon oneself to","meaning":"沉溺于"}]',
        'field-full',
      ),
    ]);

    formDialog({
      title: word ? '编辑单词 · ' + (word.headword || word.id) : '新增单词',
      submitLabel: word ? '保存修改' : '创建单词',
      buildBody: function () {
        return grid;
      },
      onSubmit: async function () {
        const packCode = packSelect.value;
        if (!packCode) throw new Error('请选择词库');
        const headword = headwordInput.value.trim();
        if (!headword) throw new Error('单词不能为空');
        if (headword.length > 200) throw new Error('单词不能超过 200 个字符');
        const difficulty = Number(difficultyInput.value);
        if (!Number.isInteger(difficulty) || difficulty < 1 || difficulty > 5) {
          throw new Error('难度需为 1–5 的整数');
        }
        const definitions = parseDefinitions(definitionsInput.value);
        if (definitions.length === 0) throw new Error('释义至少需要一项（definitions 不能为空）');
        const phrases = parsePhrases(phrasesInput.value);
        const tags = parseTags(tagsInput.value);
        const payload = {
          packCode: packCode,
          headword: headword,
          phoneticUk: phoneticUkInput.value.trim(),
          phoneticUs: phoneticUsInput.value.trim(),
          partOfSpeech: posInput.value.trim(),
          definitions: definitions,
          phrases: phrases,
          tags: tags,
          difficulty: difficulty,
          audioUrl: audioUrlInput.value.trim(),
        };
        if (word) {
          await api('/admin/words/' + word.id, { method: 'PUT', body: payload });
          toast('单词已更新', 'success');
        } else {
          await api('/admin/words', { method: 'POST', body: payload });
          toast('单词已创建', 'success');
        }
        await loadWords(true);
        void loadPacks();
        void loadOverview();
      },
    });
  }

  async function deleteWord(word) {
    const ok = await confirmDialog({
      title: '删除单词',
      message:
        '删除单词 ' +
        (word.headword || word.id) +
        '（' +
        (word.packCode || '—') +
        '）？该单词会被软删除，并清理用户学习进度（单词本条目保留）。',
      confirmLabel: '删除',
      danger: true,
    });
    if (!ok) return;
    try {
      await api('/admin/words/' + word.id, { method: 'DELETE' });
      toast('单词已删除', 'success');
      await loadWords(true);
      void loadPacks();
      void loadOverview();
    } catch (error) {
      showError(error);
    }
  }

  async function openGrammarForm(existing) {
    let grammar = existing || null;
    if (grammar) {
      const hasFull =
        Array.isArray(grammar.sections) &&
        Array.isArray(grammar.examples) &&
        Array.isArray(grammar.tips);
      if (!hasFull) {
        try {
          const detail = await api('/grammar/' + grammar.id);
          if (detail && typeof detail === 'object') grammar = Object.assign({}, grammar, detail);
        } catch (error) {
          showError(error);
          return;
        }
      }
    }

    const levelSelect = selectInput({
      id: 'grammar-level-input',
      options: LEVELS,
      value: grammar ? grammar.level || 'primary' : state.content.grammar.level || 'primary',
    });
    const titleInput = textInput({
      id: 'grammar-title-input',
      value: grammar ? grammar.title || '' : '',
      placeholder: '如 一般现在时',
    });
    const summaryInput = textareaInput({
      id: 'grammar-summary-input',
      value: grammar ? grammar.summary || '' : '',
      placeholder: '一句话概括该语法点',
      rows: 2,
    });
    const sectionsInput = textareaInput({
      id: 'grammar-sections',
      value: grammar && Array.isArray(grammar.sections) ? JSON.stringify(grammar.sections, null, 2) : '',
      placeholder: '[{"heading":"基本用法","body":"主语是第三人称单数时，动词要加 -s 或 -es。"}]',
      rows: 4,
    });
    const examplesInput = textareaInput({
      id: 'grammar-examples',
      value: grammar && Array.isArray(grammar.examples) ? JSON.stringify(grammar.examples, null, 2) : '',
      placeholder: '[{"en":"She likes apples.","zh":"她喜欢苹果。"}]',
      rows: 3,
    });
    const tipsInput = textareaInput({
      id: 'grammar-tips',
      value: grammar && Array.isArray(grammar.tips) ? JSON.stringify(grammar.tips, null, 2) : '',
      placeholder: '["注意 be 动词与实义动词的否定形式不同。"]',
      rows: 2,
    });

    const grid = el('div', { className: 'form-grid' }, [
      field('等级 *', levelSelect),
      field('标题 *', titleInput),
      field('摘要 *', summaryInput, '', 'field-full'),
      field(
        '段落（JSON 数组，至少一项）*',
        sectionsInput,
        '每项为 {heading, body}；例如：[{"heading":"基本用法","body":"..."}]',
        'field-full',
      ),
      field(
        '例句（JSON 数组）',
        examplesInput,
        '每项为 {en, zh}；例如：[{"en":"She likes apples.","zh":"她喜欢苹果。"}]',
        'field-full',
      ),
      field(
        '提示（JSON 数组）',
        tipsInput,
        '字符串数组；例如：["注意 be 动词与实义动词的否定形式不同。"]',
        'field-full',
      ),
    ]);

    formDialog({
      title: grammar ? '编辑语法点 · ' + (grammar.title || grammar.id) : '新增语法点',
      submitLabel: grammar ? '保存修改' : '创建语法点',
      buildBody: function () {
        return grid;
      },
      onSubmit: async function () {
        const level = levelSelect.value;
        const validLevel = LEVELS.some(function (item) {
          return item.value === level;
        });
        if (!validLevel) throw new Error('请选择合法的等级');
        const title = titleInput.value.trim();
        if (!title) throw new Error('标题不能为空');
        if (title.length > 200) throw new Error('标题不能超过 200 个字符');
        const summary = summaryInput.value.trim();
        if (!summary) throw new Error('摘要不能为空');
        const sections = parseSections(sectionsInput.value);
        if (sections.length === 0) throw new Error('段落至少需要一项（sections 不能为空）');
        const examples = parseExamples(examplesInput.value);
        const tips = parseTips(tipsInput.value);
        const payload = {
          level: level,
          title: title,
          summary: summary,
          sections: sections,
          examples: examples,
          tips: tips,
        };
        if (grammar) {
          await api('/admin/grammar/' + grammar.id, { method: 'PUT', body: payload });
          toast('语法点已更新', 'success');
        } else {
          await api('/admin/grammar', { method: 'POST', body: payload });
          toast('语法点已创建', 'success');
        }
        await loadGrammar(true);
        void loadOverview();
      },
    });
  }

  async function deleteGrammar(grammar) {
    const ok = await confirmDialog({
      title: '删除语法点',
      message: '删除语法点 ' + (grammar.title || grammar.id) + '？该语法点会被软删除。',
      confirmLabel: '删除',
      danger: true,
    });
    if (!ok) return;
    try {
      await api('/admin/grammar/' + grammar.id, { method: 'DELETE' });
      toast('语法点已删除', 'success');
      await loadGrammar(true);
      void loadOverview();
    } catch (error) {
      showError(error);
    }
  }

  // -------------------------------------------------------------------------
  // 知识导入
  // -------------------------------------------------------------------------

  function statCard(label, value) {
    return el('div', { className: 'stat-card' }, [
      el('span', {
        className: 'stat-value',
        text: value === undefined || value === null ? '0' : String(value),
      }),
      el('span', { className: 'stat-label', text: label }),
    ]);
  }

  function importLevelLabel(level) {
    return IMPORT_LEVEL_LABELS[level] || level || '—';
  }

  function importLevelDomainText(item) {
    const data = item || {};
    const level = importLevelLabel(data.level);
    return data.domain ? level + ' · ' + data.domain : level;
  }

  function importStatusPill(status) {
    const label = IMPORT_STATUS_LABELS[status] || status || '—';
    return pill(label, status === 'published' ? 'ok' : 'muted');
  }

  function showImportsMessage(message) {
    dom.importsMessage.textContent = message || '';
    dom.importsMessage.hidden = !message;
  }

  function validateImportForm() {
    const title = dom.importsTitle.value.trim();
    const level = dom.importsLevel.value;
    const domain = dom.importsDomain.value.trim();
    const description = dom.importsDescription.value.trim();
    const text = dom.importsText.value;
    const file = dom.importsFile.files && dom.importsFile.files[0] ? dom.importsFile.files[0] : null;

    if (!title) return { error: '请填写标题' };
    if (title.length > 200) return { error: '标题不能超过 200 个字符' };
    if (
      !IMPORT_LEVELS.some(function (item) {
        return item.value === level;
      })
    ) {
      return { error: '请选择有效的级别' };
    }
    if (level === 'domain' && !domain) return { error: '级别为“专业领域”时必须填写领域' };
    if (domain.length > 100) return { error: '领域不能超过 100 个字符' };
    if (description.length > 1000) return { error: '说明不能超过 1000 个字符' };
    if (!file && !text.trim()) return { error: '请上传文件或粘贴文本（至少提供一项）' };

    if (file) {
      const name = String(file.name || '').toLowerCase();
      const supported = IMPORT_FILE_TYPES.some(function (ext) {
        return name.endsWith(ext);
      });
      if (!supported) return { error: '仅支持 .pdf、.docx、.txt、.md 文件' };
      if (file.size > IMPORT_MAX_FILE_BYTES) return { error: '文件不能超过 10 MiB' };
    } else if (text.length > IMPORT_MAX_TEXT) {
      return { error: '粘贴文本不能超过 200,000 个字符' };
    }

    return {
      title: title,
      level: level,
      domain: domain,
      description: description,
      text: text,
      file: file,
    };
  }

  async function handleImportSubmit(event) {
    event.preventDefault();
    if (dom.importsSubmit.disabled) return;
    showImportsMessage('');
    const checked = validateImportForm();
    if (checked.error) {
      showImportsMessage(checked.error);
      toast(checked.error, 'error');
      return;
    }

    const formData = new FormData();
    formData.append('title', checked.title);
    formData.append('level', checked.level);
    if (checked.domain) formData.append('domain', checked.domain);
    if (checked.description) formData.append('description', checked.description);
    if (checked.file) {
      formData.append('file', checked.file, checked.file.name);
    } else {
      formData.append('text', checked.text);
    }

    dom.importsSubmit.disabled = true;
    dom.importsSubmit.textContent = '分析中…';
    try {
      const data = await api('/admin/imports', {
        method: 'POST',
        formData: formData,
        timeoutMs: IMPORT_UPLOAD_TIMEOUT_MS,
        timeoutMessage: '分析超时（超过 120 秒），请稍后重试或改用更小的文件',
      });
      dom.importsForm.reset();
      showImportsMessage('');
      if (data && typeof data.sentenceCount === 'number') {
        const skipped = data.skippedWordCount || 0;
        toast(
          '导入完成：' +
            (data.sentenceCount || 0) +
            ' 句，' +
            (data.wordCount || 0) +
            ' 个单词' +
            (skipped ? '，跳过 ' + skipped + ' 个' : ''),
          'success',
        );
      } else {
        toast('导入完成', 'success');
      }
      await loadImports(true);
      void loadOverview();
    } catch (error) {
      if (error && error.silent) return;
      const message = error && error.message ? error.message : '导入失败，请稍后重试';
      showImportsMessage(message);
      toast(message, 'error');
    } finally {
      dom.importsSubmit.disabled = false;
      dom.importsSubmit.textContent = '提交并分析';
    }
  }

  function renderImports() {
    const list = state.imports.items;
    dom.importsTbody.replaceChildren();
    if (list.length === 0) {
      dom.importsEmpty.hidden = false;
      dom.importsMoreBtn.hidden = true;
      dom.importsCount.textContent = '共 0 条';
      return;
    }
    dom.importsEmpty.hidden = true;
    for (const item of list) {
      const isPublished = item.status === 'published';
      const actions = el('div', { className: 'cell-actions' }, [
        actionButton('查看', '', function () {
          void openImportDetail(item.id);
        }),
        isPublished
          ? actionButton('下线', 'warn', function () {
              void unpublishImport(item);
            })
          : actionButton('发布', 'primary', function () {
              void publishImport(item);
            }),
        actionButton('删除', 'danger', function () {
          void deleteImport(item);
        }),
      ]);
      dom.importsTbody.append(
        el('tr', {}, [
          el('td', { text: dash(item.id) }),
          el('td', {}, [
            el('div', { className: 'cell-main', text: dash(item.title) }),
            item.description
              ? el('div', {
                  className: 'cell-sub',
                  text: truncate(item.description, 60),
                  title: item.description,
                })
              : null,
          ]),
          el('td', {}, [
            el('div', { className: 'import-level-cell' }, [
              pill(importLevelLabel(item.level), 'info'),
              item.domain ? el('span', { className: 'cell-sub', text: item.domain }) : null,
            ]),
          ]),
          el('td', {}, [importStatusPill(item.status)]),
          el('td', {
            text:
              (item.shortCount || 0) +
              ' / ' +
              (item.longCount || 0) +
              ' / ' +
              (item.hardCount || 0),
            title: '共 ' + (item.sentenceCount || 0) + ' 句',
          }),
          el('td', {
            text: String(item.wordCount || 0),
            title: '跳过 ' + (item.skippedWordCount || 0) + ' 个单词',
          }),
          el('td', { text: formatTime(item.createdAt) }),
          el('td', {}, [actions]),
        ]),
      );
    }
    dom.importsCount.textContent =
      '共 ' + list.length + ' 条' + (state.imports.nextCursor ? '（还有更多）' : '');
    dom.importsMoreBtn.hidden = !state.imports.nextCursor;
  }

  async function loadImports(reset) {
    const isReset = reset !== false;
    if (isReset) {
      state.imports.status = dom.importsStatus.value;
      state.imports.level = dom.importsLevelFilter.value;
      state.imports.items = [];
      state.imports.nextCursor = '';
    }
    const seq = ++state.imports.seq;
    const params = new URLSearchParams({ limit: String(PAGE_LIMIT) });
    if (state.imports.status) params.set('status', state.imports.status);
    if (state.imports.level) params.set('level', state.imports.level);
    if (!isReset && state.imports.nextCursor) params.set('cursor', state.imports.nextCursor);
    if (isReset) {
      dom.importsTbody.replaceChildren(
        el('tr', {}, [
          el('td', { className: 'table-loading', attrs: { colspan: '8' }, text: '加载中…' }),
        ]),
      );
      dom.importsEmpty.hidden = true;
    }
    try {
      const data = await api('/admin/imports?' + params.toString());
      if (seq !== state.imports.seq) return;
      const items = Array.isArray(data && data.items) ? data.items : [];
      state.imports.items = isReset ? items : state.imports.items.concat(items);
      state.imports.nextCursor = (data && data.nextCursor) || '';
      renderImports();
    } catch (error) {
      if (seq !== state.imports.seq) return;
      showError(error);
      if (isReset) {
        state.imports.items = [];
        state.imports.nextCursor = '';
        renderImports();
      }
    }
  }

  async function publishImport(item) {
    const title = item.title || '导入 #' + item.id;
    const ok = await confirmDialog({
      title: '发布导入',
      message: '发布《' + title + '》？发布后普通用户可查看句子，并可下载对应的词库包。',
      confirmLabel: '发布',
    });
    if (!ok) return;
    try {
      await api('/admin/imports/' + item.id + '/publish', { method: 'POST' });
      toast('导入已发布', 'success');
      await loadImports(true);
      void loadOverview();
      if (state.imports.detail.openId === item.id) void loadImportSummary(item.id);
    } catch (error) {
      showError(error);
    }
  }

  async function unpublishImport(item) {
    const title = item.title || '导入 #' + item.id;
    const ok = await confirmDialog({
      title: '下线导入',
      message:
        '下线《' + title + '》？下线后普通用户将不再看到该资料，已下载的单词不受影响。',
      confirmLabel: '下线',
    });
    if (!ok) return;
    try {
      await api('/admin/imports/' + item.id + '/unpublish', { method: 'POST' });
      toast('导入已下线', 'success');
      await loadImports(true);
      void loadOverview();
      if (state.imports.detail.openId === item.id) void loadImportSummary(item.id);
    } catch (error) {
      showError(error);
    }
  }

  async function deleteImport(item) {
    const title = item.title || '导入 #' + item.id;
    const ok = await confirmDialog({
      title: '删除导入',
      message:
        '删除导入《' +
        title +
        '》？其句子、导入词库包及对应的学习进度会一并删除，且不可恢复。',
      confirmLabel: '删除',
      danger: true,
    });
    if (!ok) return;
    try {
      await api('/admin/imports/' + item.id, { method: 'DELETE' });
      toast('导入已删除', 'success');
      if (state.imports.detail.openId === item.id) closeImportDetail();
      await loadImports(true);
      void loadOverview();
    } catch (error) {
      showError(error);
    }
  }

  function setImportSentenceKind(kind) {
    state.imports.detail.sentences.kind = kind || '';
    const buttons = dom.importSentencesFilters.querySelectorAll('.seg-btn');
    for (const btn of buttons) {
      const active = (btn.getAttribute('data-kind') || '') === state.imports.detail.sentences.kind;
      btn.classList.toggle('active', active);
      btn.setAttribute('aria-selected', active ? 'true' : 'false');
    }
  }

  function closeImportDetail() {
    state.imports.detail.openId = 0;
    state.imports.detail.summary = null;
    state.imports.detail.summarySeq += 1;
    state.imports.detail.sentences.seq += 1;
    state.imports.detail.sentences.items = [];
    state.imports.detail.sentences.nextCursor = '';
    state.imports.detail.words.seq += 1;
    state.imports.detail.words.items = [];
    state.imports.detail.words.nextCursor = '';
    state.imports.detail.words.q = '';
    setImportSentenceKind('');
    dom.importDetail.hidden = true;
    dom.importDetailTitle.textContent = '导入详情';
    dom.importDetailSub.textContent = '';
    dom.importDetailSummary.replaceChildren();
    dom.importSentencesList.replaceChildren();
    dom.importSentencesEmpty.hidden = true;
    dom.importSentencesCount.textContent = '';
    dom.importSentencesMoreBtn.hidden = true;
    dom.importWordsQ.value = '';
    dom.importWordsList.replaceChildren();
    dom.importWordsEmpty.hidden = true;
    dom.importWordsCount.textContent = '';
    dom.importWordsMoreBtn.hidden = true;
  }

  async function openImportDetail(id) {
    const importId = Number(id);
    if (!importId) return;
    state.imports.detail.openId = importId;
    state.imports.detail.summary = null;
    state.imports.detail.sentences.items = [];
    state.imports.detail.sentences.nextCursor = '';
    state.imports.detail.words.items = [];
    state.imports.detail.words.nextCursor = '';
    state.imports.detail.words.q = '';
    dom.importWordsQ.value = '';
    setImportSentenceKind('');
    dom.importDetail.hidden = false;
    dom.importDetailTitle.textContent = '导入详情 #' + importId;
    dom.importDetailSub.textContent = '加载中…';
    dom.importDetailSummary.replaceChildren(
      el('div', { className: 'loading', text: '加载摘要中…' }),
    );
    dom.importSentencesList.replaceChildren(
      el('div', { className: 'loading', text: '加载句子中…' }),
    );
    dom.importSentencesEmpty.hidden = true;
    dom.importSentencesCount.textContent = '';
    dom.importSentencesMoreBtn.hidden = true;
    dom.importWordsList.replaceChildren(el('div', { className: 'loading', text: '加载单词中…' }));
    dom.importWordsEmpty.hidden = true;
    dom.importWordsCount.textContent = '';
    dom.importWordsMoreBtn.hidden = true;
    if (typeof dom.importDetail.scrollIntoView === 'function') {
      dom.importDetail.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
    await Promise.all([
      loadImportSummary(importId),
      loadImportSentences(true),
      loadImportWords(true),
    ]);
  }

  async function loadImportSummary(id) {
    const importId = Number(id) || state.imports.detail.openId;
    if (!importId) return;
    const seq = ++state.imports.detail.summarySeq;
    try {
      const data = await api('/admin/imports/' + importId);
      if (seq !== state.imports.detail.summarySeq || state.imports.detail.openId !== importId) {
        return;
      }
      state.imports.detail.summary = data || null;
      renderImportSummary();
    } catch (error) {
      if (seq !== state.imports.detail.summarySeq || state.imports.detail.openId !== importId) {
        return;
      }
      showError(error);
      if (state.imports.detail.openId === importId) {
        dom.importDetailSummary.replaceChildren(
          el('div', { className: 'empty', text: '摘要加载失败，请稍后重试' }),
        );
      }
    }
  }

  function renderImportSummary() {
    const item = state.imports.detail.summary;
    if (!item) {
      dom.importDetailSummary.replaceChildren();
      return;
    }
    dom.importDetailTitle.textContent =
      '导入详情 #' + dash(item.id) + ' · ' + (item.title || '未命名');
    dom.importDetailSub.textContent =
      importLevelDomainText(item) +
      ' · ' +
      (IMPORT_STATUS_LABELS[item.status] || item.status || '—');
    const stats = el('div', { className: 'stat-cards' }, [
      statCard('句子总数', item.sentenceCount),
      statCard('短句', item.shortCount),
      statCard('长句', item.longCount),
      statCard('长难句', item.hardCount),
      statCard('单词数', item.wordCount),
      statCard('跳过单词', item.skippedWordCount),
    ]);
    const sourceLabel = IMPORT_SOURCE_LABELS[item.sourceType] || item.sourceType || '—';
    const sourceText =
      item.sourceName && item.sourceName !== sourceLabel
        ? sourceLabel + ' · ' + item.sourceName
        : sourceLabel;
    const meta = detailList([
      ['导入 ID', item.id],
      ['标题', item.title || '—'],
      ['级别 / 领域', importLevelDomainText(item)],
      ['状态', IMPORT_STATUS_LABELS[item.status] || item.status],
      ['来源文件', sourceText],
      ['词库包', item.packCode || '—'],
      ['内容版本', item.version || '—'],
      ['创建时间', formatTime(item.createdAt)],
      ['更新时间', formatTime(item.updatedAt)],
      ['发布时间', item.publishedAt ? formatTime(item.publishedAt) : '—'],
      ['说明', item.description || '—'],
    ]);
    dom.importDetailSummary.replaceChildren(stats, meta);
  }

  function normalizeGrammar(raw) {
    let value = raw;
    if (typeof value === 'string') {
      if (!value.trim()) return [];
      try {
        value = JSON.parse(value);
      } catch (error) {
        return [];
      }
    }
    if (!Array.isArray(value)) return [];
    const list = [];
    for (const item of value) {
      if (item === null || item === undefined) continue;
      if (typeof item === 'string') {
        if (item.trim()) list.push({ label: item.trim(), title: item.trim() });
        continue;
      }
      if (typeof item === 'object') {
        const label = item.label || item.code || '';
        if (!label) continue;
        list.push({
          label: String(label),
          title: [item.explanation, item.evidence].filter(Boolean).join(' · ') || String(label),
        });
      }
    }
    return list;
  }

  function normalizeWords(raw) {
    let value = raw;
    if (typeof value === 'string') {
      if (!value.trim()) return [];
      try {
        value = JSON.parse(value);
      } catch (error) {
        return [];
      }
    }
    if (!Array.isArray(value)) return [];
    const list = [];
    for (const item of value) {
      if (typeof item === 'string') {
        if (item.trim()) list.push(item.trim());
      } else if (item && typeof item === 'object') {
        const word = item.headword || item.word || '';
        if (word) list.push(String(word));
      }
    }
    return list;
  }

  function normalizeDefinitions(raw) {
    let value = raw;
    if (typeof value === 'string') {
      if (!value.trim()) return [];
      try {
        value = JSON.parse(value);
      } catch (error) {
        return [];
      }
    }
    if (!Array.isArray(value)) return [];
    const list = [];
    for (const item of value) {
      if (typeof item === 'string') {
        if (item.trim()) list.push({ pos: '', meaning: item.trim() });
        continue;
      }
      if (item && typeof item === 'object') {
        const pos = item.pos ? String(item.pos) : '';
        const meaning = item.meaning ? String(item.meaning) : '';
        if (pos || meaning) list.push({ pos: pos, meaning: meaning });
      }
    }
    return list;
  }

  function renderSentenceItem(sentence) {
    const kind = sentence.kind || '';
    const kindLabel = SENTENCE_KIND_LABELS[kind] || kind || '—';
    const kindTone = kind === 'hard' ? 'danger' : kind === 'long' ? 'warn' : 'ok';
    const children = [
      el('div', { className: 'import-item-head' }, [
        el('span', { className: 'cell-sub', text: '#' + dash(sentence.position) }),
        pill(kindLabel, kindTone),
        el('span', { className: 'cell-sub', text: (sentence.wordCount || 0) + ' 词' }),
      ]),
      el('div', { className: 'sentence-text', text: dash(sentence.text) }),
    ];
    if (sentence.translation) {
      children.push(el('div', { className: 'cell-sub', text: sentence.translation }));
    }
    const grammar = normalizeGrammar(sentence.grammar);
    if (grammar.length > 0) {
      children.push(
        el(
          'div',
          { className: 'tags' },
          grammar.map(function (item) {
            return el('span', { className: 'tag', text: item.label, title: item.title });
          }),
        ),
      );
    }
    const words = normalizeWords(sentence.words);
    if (words.length > 0) {
      children.push(el('div', { className: 'cell-sub', text: '内容词：' + words.join('、') }));
    }
    return el('div', { className: 'import-item' }, children);
  }

  function renderImportSentences() {
    const detail = state.imports.detail;
    const list = detail.sentences.items;
    dom.importSentencesList.replaceChildren();
    if (list.length === 0) {
      dom.importSentencesEmpty.hidden = false;
      dom.importSentencesMoreBtn.hidden = true;
      dom.importSentencesCount.textContent = '共 0 句';
      return;
    }
    dom.importSentencesEmpty.hidden = true;
    for (const sentence of list) {
      dom.importSentencesList.append(renderSentenceItem(sentence));
    }
    dom.importSentencesCount.textContent =
      '共 ' + list.length + ' 句' + (detail.sentences.nextCursor ? '（还有更多）' : '');
    dom.importSentencesMoreBtn.hidden = !detail.sentences.nextCursor;
  }

  async function loadImportSentences(reset) {
    const isReset = reset !== false;
    const importId = state.imports.detail.openId;
    if (!importId) return;
    if (isReset) {
      state.imports.detail.sentences.items = [];
      state.imports.detail.sentences.nextCursor = '';
    }
    const seq = ++state.imports.detail.sentences.seq;
    const params = new URLSearchParams({ limit: String(IMPORT_SENTENCE_LIMIT) });
    if (state.imports.detail.sentences.kind) {
      params.set('kind', state.imports.detail.sentences.kind);
    }
    if (!isReset && state.imports.detail.sentences.nextCursor) {
      params.set('cursor', state.imports.detail.sentences.nextCursor);
    }
    if (isReset) {
      dom.importSentencesList.replaceChildren(
        el('div', { className: 'loading', text: '加载句子中…' }),
      );
      dom.importSentencesEmpty.hidden = true;
      dom.importSentencesMoreBtn.hidden = true;
    }
    try {
      const data = await api('/admin/imports/' + importId + '/sentences?' + params.toString());
      if (
        seq !== state.imports.detail.sentences.seq ||
        state.imports.detail.openId !== importId
      ) {
        return;
      }
      const items = Array.isArray(data && data.items) ? data.items : [];
      state.imports.detail.sentences.items = isReset
        ? items
        : state.imports.detail.sentences.items.concat(items);
      state.imports.detail.sentences.nextCursor = (data && data.nextCursor) || '';
      renderImportSentences();
    } catch (error) {
      if (
        seq !== state.imports.detail.sentences.seq ||
        state.imports.detail.openId !== importId
      ) {
        return;
      }
      showError(error);
      if (isReset) {
        state.imports.detail.sentences.items = [];
        state.imports.detail.sentences.nextCursor = '';
        renderImportSentences();
      }
    }
  }

  function renderImportWordItem(word) {
    const headword = word.headword || '#' + dash(word.wordId);
    const children = [
      el('div', { className: 'import-item-head' }, [
        el('span', { className: 'cell-main', text: headword }),
        pill('出现 ' + (word.frequency || 0) + ' 次', 'info'),
        el('span', { className: 'cell-sub', text: 'wordId ' + dash(word.wordId) }),
      ]),
    ];
    const phoneticParts = [];
    if (word.phoneticUk) phoneticParts.push('英 ' + word.phoneticUk);
    if (word.phoneticUs) phoneticParts.push('美 ' + word.phoneticUs);
    const metaParts = [];
    if (phoneticParts.length > 0) metaParts.push(phoneticParts.join('  '));
    if (word.partOfSpeech) metaParts.push('词性 ' + word.partOfSpeech);
    if (metaParts.length > 0) {
      children.push(el('div', { className: 'cell-sub', text: metaParts.join(' · ') }));
    }
    const definitions = normalizeDefinitions(word.definitions);
    if (definitions.length > 0) {
      children.push(
        el(
          'div',
          { className: 'word-defs' },
          definitions.map(function (def) {
            return el('div', { className: 'word-def' }, [
              def.pos ? el('span', { className: 'word-pos', text: def.pos }) : null,
              el('span', { text: def.meaning || '—' }),
            ]);
          }),
        ),
      );
    } else {
      children.push(el('div', { className: 'cell-sub', text: '暂无释义' }));
    }
    if (word.firstSentence) {
      children.push(el('div', { className: 'cell-sub', text: '首次出现：' + word.firstSentence }));
    }
    return el('div', { className: 'import-item' }, children);
  }

  function renderImportWords() {
    const detail = state.imports.detail;
    const list = detail.words.items;
    dom.importWordsList.replaceChildren();
    if (list.length === 0) {
      dom.importWordsEmpty.hidden = false;
      dom.importWordsMoreBtn.hidden = true;
      dom.importWordsCount.textContent = '共 0 个单词';
      return;
    }
    dom.importWordsEmpty.hidden = true;
    for (const word of list) {
      dom.importWordsList.append(renderImportWordItem(word));
    }
    dom.importWordsCount.textContent =
      '共 ' + list.length + ' 个单词' + (detail.words.nextCursor ? '（还有更多）' : '');
    dom.importWordsMoreBtn.hidden = !detail.words.nextCursor;
  }

  async function loadImportWords(reset) {
    const isReset = reset !== false;
    const importId = state.imports.detail.openId;
    if (!importId) return;
    if (isReset) {
      state.imports.detail.words.q = dom.importWordsQ.value.trim();
      state.imports.detail.words.items = [];
      state.imports.detail.words.nextCursor = '';
    }
    const seq = ++state.imports.detail.words.seq;
    const params = new URLSearchParams({ limit: String(IMPORT_WORD_LIMIT) });
    if (state.imports.detail.words.q) params.set('q', state.imports.detail.words.q);
    if (!isReset && state.imports.detail.words.nextCursor) {
      params.set('cursor', state.imports.detail.words.nextCursor);
    }
    if (isReset) {
      dom.importWordsList.replaceChildren(
        el('div', { className: 'loading', text: '加载单词中…' }),
      );
      dom.importWordsEmpty.hidden = true;
      dom.importWordsMoreBtn.hidden = true;
    }
    try {
      const data = await api('/admin/imports/' + importId + '/words?' + params.toString());
      if (seq !== state.imports.detail.words.seq || state.imports.detail.openId !== importId) {
        return;
      }
      const items = Array.isArray(data && data.items) ? data.items : [];
      state.imports.detail.words.items = isReset
        ? items
        : state.imports.detail.words.items.concat(items);
      state.imports.detail.words.nextCursor = (data && data.nextCursor) || '';
      renderImportWords();
    } catch (error) {
      if (seq !== state.imports.detail.words.seq || state.imports.detail.openId !== importId) {
        return;
      }
      showError(error);
      if (isReset) {
        state.imports.detail.words.items = [];
        state.imports.detail.words.nextCursor = '';
        renderImportWords();
      }
    }
  }

  function resetImportsUi() {
    dom.importsTbody.replaceChildren();
    dom.importsEmpty.hidden = true;
    dom.importsMoreBtn.hidden = true;
    dom.importsCount.textContent = '';
    dom.importsStatus.value = '';
    dom.importsLevelFilter.value = '';
    dom.importsForm.reset();
    showImportsMessage('');
    dom.importsSubmit.disabled = false;
    dom.importsSubmit.textContent = '提交并分析';
    closeImportDetail();
  }

  // -------------------------------------------------------------------------
  // 设置
  // -------------------------------------------------------------------------

  function applySettingsMode(mode) {
    const radios = document.querySelectorAll('input[name="registration-mode"]');
    for (const radio of radios) radio.checked = radio.value === mode;
    dom.settingsCurrent.textContent = mode ? (REG_LABELS[mode] || mode) + '（' + mode + '）' : '—';
  }

  function showSettingsMessage(message) {
    dom.settingsMessage.textContent = message || '';
    dom.settingsMessage.hidden = !message;
  }

  async function loadSettings() {
    showSettingsMessage('');
    try {
      const data = await api('/admin/settings');
      const mode = data && data.registrationMode ? data.registrationMode : '';
      state.registrationMode = mode;
      applySettingsMode(mode);
      updateTopbar();
    } catch (error) {
      showError(error);
    }
  }

  async function handleSaveSettings(event) {
    event.preventDefault();
    showSettingsMessage('');
    const radios = Array.from(document.querySelectorAll('input[name="registration-mode"]'));
    const checked = radios.find(function (radio) {
      return radio.checked;
    });
    if (!checked) {
      showSettingsMessage('请选择注册模式');
      return;
    }
    dom.settingsSaveBtn.disabled = true;
    try {
      const data = await api('/admin/settings', {
        method: 'PATCH',
        body: { registrationMode: checked.value },
      });
      const mode = data && data.registrationMode ? data.registrationMode : checked.value;
      state.registrationMode = mode;
      applySettingsMode(mode);
      updateTopbar();
      toast('注册模式已保存', 'success');
      void loadOverview();
    } catch (error) {
      if (error && error.silent) return;
      showSettingsMessage(error && error.message ? error.message : '保存失败');
    } finally {
      dom.settingsSaveBtn.disabled = false;
    }
  }

  // -------------------------------------------------------------------------
  // 事件绑定与初始化
  // -------------------------------------------------------------------------

  function bindEvents() {
    dom.loginForm.addEventListener('submit', handleLoginSubmit);
    dom.logoutBtn.addEventListener('click', handleLogout);
    dom.overviewRefresh.addEventListener('click', function () {
      void loadOverview();
    });

    const tabs = document.querySelectorAll('.tab-btn');
    for (const tab of tabs) {
      tab.addEventListener('click', function () {
        switchView(tab.getAttribute('data-view'));
      });
    }

    dom.usersSearchBtn.addEventListener('click', function () {
      void loadUsers(true);
    });
    dom.usersQ.addEventListener('keydown', function (event) {
      if (event.key === 'Enter') {
        event.preventDefault();
        void loadUsers(true);
      }
    });
    dom.usersStatus.addEventListener('change', function () {
      void loadUsers(true);
    });
    dom.usersResetBtn.addEventListener('click', function () {
      dom.usersQ.value = '';
      dom.usersStatus.value = '';
      void loadUsers(true);
    });
    dom.usersCreateBtn.addEventListener('click', openCreateUserForm);
    dom.usersMoreBtn.addEventListener('click', function () {
      void loadUsers(false);
    });

    dom.passagesUser.addEventListener('change', function () {
      void loadPassages(true);
    });
    dom.passagesKind.addEventListener('change', function () {
      void loadPassages(true);
    });
    dom.passagesSearchBtn.addEventListener('click', function () {
      void loadPassages(true);
    });
    dom.passagesMoreBtn.addEventListener('click', function () {
      void loadPassages(false);
    });

    dom.wordbookUser.addEventListener('change', function () {
      void loadWordbook(true);
    });
    dom.wordbookQ.addEventListener('keydown', function (event) {
      if (event.key === 'Enter') {
        event.preventDefault();
        void loadWordbook(true);
      }
    });
    dom.wordbookSearchBtn.addEventListener('click', function () {
      void loadWordbook(true);
    });
    dom.wordbookMoreBtn.addEventListener('click', function () {
      void loadWordbook(false);
    });

    dom.contentTabWords.addEventListener('click', function () {
      switchContentTab('words');
    });
    dom.contentTabGrammar.addEventListener('click', function () {
      switchContentTab('grammar');
    });

    dom.wordsPack.addEventListener('change', function () {
      void loadWords(true);
    });
    dom.wordsQ.addEventListener('keydown', function (event) {
      if (event.key === 'Enter') {
        event.preventDefault();
        void loadWords(true);
      }
    });
    dom.wordsSearchBtn.addEventListener('click', function () {
      void loadWords(true);
    });
    dom.wordsCreateBtn.addEventListener('click', function () {
      void openWordForm(null);
    });
    dom.wordsMoreBtn.addEventListener('click', function () {
      void loadWords(false);
    });

    dom.grammarLevel.addEventListener('change', function () {
      void loadGrammar(true);
    });
    dom.grammarQ.addEventListener('keydown', function (event) {
      if (event.key === 'Enter') {
        event.preventDefault();
        void loadGrammar(true);
      }
    });
    dom.grammarSearchBtn.addEventListener('click', function () {
      void loadGrammar(true);
    });
    dom.grammarCreateBtn.addEventListener('click', function () {
      void openGrammarForm(null);
    });
    dom.grammarMoreBtn.addEventListener('click', function () {
      void loadGrammar(false);
    });

    dom.importsForm.addEventListener('submit', handleImportSubmit);
    dom.importsRefresh.addEventListener('click', function () {
      void loadImports(true);
    });
    dom.importsStatus.addEventListener('change', function () {
      void loadImports(true);
    });
    dom.importsLevelFilter.addEventListener('change', function () {
      void loadImports(true);
    });
    dom.importsMoreBtn.addEventListener('click', function () {
      void loadImports(false);
    });
    dom.importDetailClose.addEventListener('click', closeImportDetail);
    const sentenceFilterButtons = dom.importSentencesFilters.querySelectorAll('.seg-btn');
    for (const btn of sentenceFilterButtons) {
      btn.addEventListener('click', function () {
        if (!state.imports.detail.openId) return;
        setImportSentenceKind(btn.getAttribute('data-kind') || '');
        void loadImportSentences(true);
      });
    }
    dom.importSentencesMoreBtn.addEventListener('click', function () {
      void loadImportSentences(false);
    });
    dom.importWordsSearchBtn.addEventListener('click', function () {
      void loadImportWords(true);
    });
    dom.importWordsQ.addEventListener('keydown', function (event) {
      if (event.key === 'Enter') {
        event.preventDefault();
        void loadImportWords(true);
      }
    });
    dom.importWordsMoreBtn.addEventListener('click', function () {
      void loadImportWords(false);
    });

    dom.settingsForm.addEventListener('submit', handleSaveSettings);

    dom.modalClose.addEventListener('click', closeModal);
    dom.modalOverlay.addEventListener('click', closeModal);
    document.addEventListener('keydown', function (event) {
      if (event.key === 'Escape' && !dom.modalRoot.hidden) closeModal();
    });
  }

  function init() {
    bindEvents();
    const saved = window.localStorage.getItem(TOKEN_KEY);
    if (!saved) {
      showLoginView();
      return;
    }
    state.token = saved;
    api('/me')
      .then(function (user) {
        if (!user || user.role !== 'admin') {
          clearToken();
          resetStateAfterLogout();
          showLoginView('当前账号不是管理员，无法访问管理后台');
          return;
        }
        state.user = user;
        showAppView();
      })
      .catch(function (error) {
        if (state.token) {
          clearToken();
          resetStateAfterLogout();
          showLoginView(error && error.message ? error.message : '登录状态已失效，请重新登录');
        }
      });
  }

  init();
})();
