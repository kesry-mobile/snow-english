# 浏览器扩展设计（extension/）

## 1. 目标与约束

- Chrome Manifest V3；兼容 Chrome/Edge（Chromium 120+）。
- 功能：划词翻译、整页翻译（双语对照 / 仅译文）、右键菜单、翻译结果保存到单词本、离线暂存与同步。
- 翻译免费、无需 API Key：必应免费接口 → 有道免费接口 → MyMemory → Chrome 内置翻译 API（138+，可用时）。
- 技术：TypeScript + esbuild + vitest，无 UI 框架。
- 版本：`manifest.json` 的 `version` 为唯一来源；`package.json` 保持一致。

## 2. 目录结构

```
extension/
├── manifest.json
├── package.json
├── package-lock.json
├── tsconfig.json
├── vitest.config.ts
├── scripts/
│   ├── build.mjs            # esbuild 打包 + 复制 manifest/html/css/icons + 生成 dist/
│   └── gen-icons.mjs        # 生成 16/32/48/128 PNG 图标（纯 Node，无外部依赖）
├── src/
│   ├── background.ts        # Service Worker：消息路由、翻译源调度、同步、alarms、右键菜单
│   ├── content.ts           # 划词悬浮按钮/译文卡片、整页翻译
│   ├── content.css          # 内容脚本样式（以字符串注入或通过 manifest css）
│   ├── popup/
│   │   ├── popup.html / popup.css / popup.ts
│   ├── options/
│   │   ├── options.html / options.css / options.ts
│   └── shared/
│       ├── types.ts         # 消息、存储、API 类型
│       ├── storage.ts       # chrome.storage.local 封装（settings/auth/queue/cache）
│       ├── queue.ts         # 离线队列：入队、去重、分批、出队
│       ├── api.ts           # 服务端 API 客户端
│       ├── translate.ts     # 翻译调度与回退
│       ├── providers/
│       │   ├── bing.ts
│       │   ├── youdao.ts
│       │   ├── mymemory.ts
│       │   └── chromeBuiltin.ts
│       └── constants.ts
├── tests/
│   ├── queue.test.ts
│   ├── translate.test.ts
│   └── providers.test.ts
└── icons/ (生成到 dist/icons)
```

## 3. manifest.json 要点

```json
{
  "manifest_version": 3,
  "name": "雪英语 · 划词翻译与生词本",
  "version": "0.1.0",
  "description": "免费划词翻译、整页翻译（双语对照/仅译文），一键收藏生词并同步到雪英语服务端。",
  "permissions": ["storage", "contextMenus", "alarms", "activeTab", "scripting"],
  "host_permissions": ["<all_urls>"],
  "background": { "service_worker": "background.js", "type": "module" },
  "content_scripts": [
    { "matches": ["<all_urls>"], "js": ["content.js"], "css": ["content.css"], "run_at": "document_idle" }
  ],
  "action": { "default_popup": "popup.html", "default_title": "雪英语", "default_icon": { "16": "icons/icon16.png", "32": "icons/icon32.png", "48": "icons/icon48.png", "128": "icons/icon128.png" } },
  "options_page": "options.html",
  "icons": { "16": "icons/icon16.png", "32": "icons/icon32.png", "48": "icons/icon48.png", "128": "icons/icon128.png" }
}
```

## 4. 存储（chrome.storage.local）

| Key | 类型 | 说明 |
| --- | --- | --- |
| `settings` | `Settings` | `serverUrl`、`targetLang`（默认 `zh-Hans`）、`provider`（`auto`/`bing`/`youdao`/`mymemory`/`chrome`）、`bilingualStyle`（`below`/`inline`）、`autoSaveWord`（bool）、`syncIntervalMin`（默认 5）、`selectionButton`（bool，默认 true） |
| `auth` | `{ token, username, userId, loginAt }` | 登录信息；未登录时无此 key |
| `wordQueue` | `QueueItem[]` | 待同步单词；`clientId` 唯一 |
| `translateCache` | `Record<string, {t: string, ts: number}>` | 文本翻译缓存（最多 500 条，TTL 7 天） |
| `lastSync` | `{ at, ok, error? }` | 最近同步状态 |

默认设置：

```ts
const DEFAULT_SETTINGS: Settings = {
  serverUrl: 'https://api.snow-english.example',
  targetLang: 'zh-Hans',
  provider: 'auto',
  bilingualStyle: 'below',
  autoSaveWord: true,
  syncIntervalMin: 5,
  selectionButton: true,
};
```

## 5. 消息协议（content/popup/options ↔ background）

```ts
type Message =
  | { type: 'translate'; text: string; from?: string; to?: string; provider?: ProviderId }
  | { type: 'translatePage'; tabId: number }            // 由 popup 发给 background 再转发 content
  | { type: 'pageState'; tabId: number }                 // 查询当前页翻译状态
  | { type: 'saveWord'; word: string; translation: string; context?: string; sourceUrl?: string; phonetic?: string }
  | { type: 'syncNow' }
  | { type: 'getStatus' }                                // 登录状态、队列长度、服务端可达性
  | { type: 'login'; username: string; password: string; serverUrl: string }
  | { type: 'register'; username: string; password: string; serverUrl: string }
  | { type: 'logout' }
  | { type: 'testServer'; serverUrl: string };
```

- 响应统一 `{ ok: true, data } | { ok: false, error: { code, message } }`。
- 所有 `chrome.runtime.onMessage` 处理需 `return true` 以支持异步响应。
- 内容脚本与 background 之间使用 `chrome.tabs.sendMessage` / `chrome.runtime.sendMessage`。

## 6. 翻译实现

### 6.1 必应（`bing`）

1. `GET https://edge.microsoft.com/translate/auth` → 返回 JWT 字符串（有效期约 10 分钟，缓存）。
2. `POST https://api-edge.cognitive.microsofttranslator.com/translate?api-version=3.0&to=<to>`，头 `Authorization: Bearer <jwt>`、`Content-Type: application/json`，体 `[{"Text": "..."}]`。
3. 响应 `[{"translations":[{"text":"...","to":"..."}]}]`。
4. `to` 参数：`zh-Hans`、`en`、`ja` 等（设置中可选）。

### 6.2 有道（`youdao`）

- `POST https://fanyi.youdao.com/translate?&doctype=json&type=AUTO&i=<encodeURIComponent(text)>`
- 响应：`{ errorCode: 0, translateResult: [[{ src, tgt }]] }` → 拼接 `tgt`。
- 失败条件：非 200、`errorCode !== 0`、`translateResult` 为空。

### 6.3 MyMemory（`mymemory`）

- `GET https://api.mymemory.translated.net/get?q=<text>&langpair=<from>|<to>`
- `from` 默认 `en`（自动检测不可靠，可传 `autodetect`）；`to` 用 `zh-CN`。
- 响应：`{ responseStatus: 200, responseData: { translatedText } }`。

### 6.4 Chrome 内置（`chrome`）

- 仅在内容脚本环境可用：`globalThis.Translator`（`await Translator.create({ sourceLanguage, targetLanguage })`，再 `translator.translate(text)`）。
- background 收到 `chrome` 源请求时，转发给当前 tab 的内容脚本执行；不可用则报 `PROVIDER_UNAVAILABLE`。
- `auto` 顺序：`bing → youdao → mymemory → chrome`。

### 6.5 缓存与批量

- `translate` 对相同 `(text, to, provider)` 结果缓存（`translateCache`）。
- 整页翻译按文本块逐个翻译，并发上限 3；每块失败时保留原文并在控制台/状态中计数。
- 长文本（> 2000 字符）按句子/段落切分后翻译再拼接。

## 7. 划词翻译 UI（content.ts）

- `mouseup` 后若选区非空且长度 ≤ 2000，显示小按钮（定位在选区右下角，样式使用 Shadow DOM 或独立 class 避免页面样式污染）。
- 点击按钮：`chrome.runtime.sendMessage({type:'translate', text})` → 展示译文卡片：原文、译文、复制、加入单词本、关闭。
- 右键菜单：`contextMenus.create({ id: 'snow-translate-selection', contexts: ['selection'] })`、`snow-save-selection`。
- 卡片支持 Esc 关闭、点击外部关闭、深色页面自适应（CSS `prefers-color-scheme`）。
- 加入单词本：发送 `saveWord`；返回"已保存/已暂存"提示。

## 8. 整页翻译（content.ts）

- 入口：popup 按钮、右键菜单"翻译整页"、快捷键（可选）。
- 收集可翻译块：`p, li, h1..h6, td, th, blockquote, figcaption, div`（仅含直接文本子节点且文本非空、非纯数字/符号、长度 ≥ 2），跳过 `script/style/code/pre/textarea/[contenteditable]` 与已翻译元素。
- 每块：记录原文（`data-snow-orig`）与译文（`data-snow-trans-text`），按显示方式渲染：
  - 双语对照 `pageDisplay=bilingual`：保留原文并插入译文节点（`bilingualStyle` 决定位置）
    - `below`：在块元素后插入 `<div class="snow-trans-block" data-snow-trans="1">译文</div>`。
    - `inline`：在块内末尾追加 `<span class="snow-trans-inline">（译文）</span>`。
  - 仅译文 `pageDisplay=translationOnly`：把块内文本替换为译文（`data-snow-display="translationOnly"`），原 HTML 存入 `data-snow-orig-html`；含图片/媒体/表单控件的块自动回退为双语对照。
- 状态：`translated` / `idle`；再次触发或点击"恢复原文"时移除译文节点、按 `data-snow-orig-html` 还原原文、清除标记。
- 显示方式在 popup 与设置页切换（`pageDisplay`），切换时自动恢复并重译；`translatePage` 消息可携带 `display` 覆盖当前设置。
- 页面进度：向 popup 广播 `{type:'pageProgress', done, total, failed}`（`chrome.runtime.sendMessage`）。
- 使用 `AbortController` 支持"停止翻译"。
- 动态内容不自动翻译；提供"重新扫描"按钮。

## 9. 同步逻辑（background.ts + shared/queue.ts）

- 入队：`enqueue(item)`：若 `wordQueue` 已存在相同 `clientId` 则忽略；相同 `word+sourceUrl` 且未同步时也可去重（按需）。
- 同步：`syncNow()`：
  1. 读取 `auth`，无 token → 返回 `NEED_LOGIN`。
  2. 读取队列，空 → 结束。
  3. 取前 100 条 → `POST {serverUrl}/api/v1/wordbook/sync`。
  4. 200：根据响应的 `items`（`clientId`）移除队列中已成功/重复项；记录 `lastSync`。
  5. 401：返回 `NEED_LOGIN`，保留队列。
  6. 其他/网络错误：保留队列，返回错误；不做自动重试循环，交给 alarms 下次触发。
- 触发：`chrome.alarms.create('snow-sync', { periodInMinutes: settings.syncIntervalMin })`；`chrome.runtime.onStartup`；保存单词时立即尝试（若已登录）。
- 队列上限 2000 条；超出时丢弃最旧并提示。
- 状态查询：`getStatus` 返回 `{ loggedIn, username, serverUrl, pending, lastSync }`。

## 10. 登录/设置页

- 登录/注册：服务器地址、用户名、密码；调用 `POST /auth/login|register`；成功后保存 `auth` 与 `serverUrl`，触发同步。
- 设置：目标语言（简体中文/繁体中文/英文/日文/韩文）、翻译源、双语样式、自动保存单词、划词按钮开关、同步间隔、服务器地址、测试连接（`GET /healthz`）。
- 修改服务器地址后清空 `translateCache` 不必要；保留队列（队列与服务端账号绑定，切换账号时提示）。

## 11. 构建

- `npm run build`：`node scripts/build.mjs` → 输出 `dist/`（manifest.json、background.js、content.js、content.css、popup.html/css/js、options.html/css/js、icons/）。
- esbuild：`background.ts` → ESM；`content.ts` → IIFE；`popup.ts`/`options.ts` → IIFE。
- `npm test`：`vitest run`。
- `npm run typecheck`：`tsc --noEmit`。
- `dist/` 可直接"加载已解压的扩展程序"。

## 12. 测试要点

- `queue.ts`：入队去重、分批（100）、成功出队、失败保留、上限裁剪。
- `translate.ts`：源顺序回退、全部失败错误、缓存命中。
- `providers`：模拟 fetch 响应解析（必应、有道、MyMemory），异常响应报错。
- 不依赖真实网络。

## 13. CI（extension.yml）

1. 校验 `manifest.json` 版本与 `package.json` 版本一致；标签 `extension-v*` 时与标签一致。
2. `npm ci` → `npm run typecheck` → `npm test` → `npm run build`。
3. 打包 `dist/` 为 `snow-english-extension-<version>.zip` 并上传 Artifact。
4. 标签时创建 Release 并附加 zip。

## 14. 权限与隐私

- 仅使用：`storage`、`contextMenus`、`alarms`、`activeTab`、`scripting`、`<all_urls>`（整页翻译）。
- 不读取浏览历史、不注入广告、不上传页面内容；仅上传用户主动保存的单词与上下文。
- 翻译请求直接发往所选翻译源；服务端请求仅发往用户配置的地址。

## 15. 检查更新（v0.1.1+）

- 数据源：GitHub Releases API `https://api.github.com/repos/kesry-mobile/snow-english/releases?per_page=30`，筛选 `extension-v*` 稳定版，按 semver 取最新，取 `.zip` 资源与 `html_url`。
- `background` 消息：
  - `checkUpdate`：返回当前版本（`chrome.runtime.getManifest().version`）、最新版本、是否有更新、下载/发布页 URL、`chrome.runtime.requestUpdateCheck()` 状态（商店/CRX 安装可用；unpacked 可能为 `no_update`/`throttled`/报错，需容错）。
  - `applyUpdate`：商店更新可用时 `chrome.runtime.reload()`；否则 `chrome.tabs.create` 打开下载/发布页。
- 监听 `chrome.runtime.onUpdateAvailable` 记录待更新版本。
- popup 与 options 均显示当前版本、检查更新按钮、发现新版本提示与更新按钮；options 中说明更新不会清除 `chrome.storage.local`（设置、登录态、待同步队列）。
- 配置持久化：`chrome.storage.local` 在扩展更新/重新加载后保留（同一扩展 ID）；卸载重装或从不同目录加载 unpacked 扩展会生成新 ID，配置丢失。unpacked 更新方式：下载 zip 解压覆盖同一目录 → `chrome://extensions` 点击"重新加载"（不要移除扩展）。

## 16. 单词翻译质量、多语境释义与缓存版本（v0.3.3）

- **问题**：直连有道接口会对扩展 origin 触发 CORS（`fanyi.youdao.com` 跳转 `error.html` 且无 ACAO），并在控制台报错；Bing/Chrome 对单词只给单一译法（如 `configuration` → “组态”）。
- **百度词典（单词优先）**：`GET https://fanyi.baidu.com/sug?kw=<word>`，解析 `{errno:0,data:[{k,v}]}`，优先选 `k` 与查询词忽略大小写完全匹配的条目，否则第一条；返回 `v` 多语境释义（`configuration` → `n. 配置; 布局，构造; [化]...; [物]位形，组态`）。仅用于中文目标；短语无词条时回退下一源。
- **Bing 免费网页版**：`GET https://www.bing.com/translator` 取最终 origin 并解析 `IG`/`data-iid`/`params_AbusePreventionHelper`，`POST {origin}/ttranslatev3?...`；页面 token 缓存约 10 分钟，失败/过期重拉重试一次；用于短语/句子（如 `XML configuration` → `XML 配置`）。
- **自动链**：单词 `baiduDict → bing → chrome`（跳过 MyMemory）；句子/短语 `bing → chrome → mymemory`。**完全移除有道 provider**（不再请求任何有道域名），消除 CORS 控制台报错。
- **缓存（v0.3.4）**：缓存键版本升 `v5`，并按**实际 provider** 存储，不再生成 `auto` 键；auto 模式只信任当前首选 provider（单词百度词典、句子必应）的缓存，首选无缓存时先请求首选，首选失败后才使用后备 provider 的缓存/请求；缓存命中返回实际 provider（卡片显示“百度词典 · 缓存”等）。旧 v1–v4（尤其 `auto` 的“和/组态”）不再命中并在安装/启动/写入时清理。
