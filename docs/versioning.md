# 版本管理规范

## 1. 原则

- 三个组件（`android`、`server`、`extension`）**小版本（MINOR / PATCH）各自独立**，可按各自节奏发布。
- **大版本（MAJOR）必须同步**：三个组件的 MAJOR 号始终保持一致（当前均为 `0`；升级到 `1.x` 时三个组件一起升 MAJOR）。CI 的 `version-check.yml` 会校验三者 MAJOR 一致，不一致则失败。
- 采用语义化版本 `MAJOR.MINOR.PATCH`：
  - **第一位（MAJOR）**：重大调整 / 不兼容的接口或数据变更（三个组件一起升）；
  - **第二位（MINOR）**：功能调整 / 新增功能（向后兼容）；
  - **第三位（PATCH）**：Bug 修复（向后兼容）。
- 约定：**修 Bug 只改最后一位；功能调整改第二位；重大调整改第一位**。不要用 PATCH 发布新功能，也不要用 MINOR 只发一个 Bug 修复。
- 版本号的唯一来源（source of truth）：

| 组件 | 版本来源 | 读取方 |
| --- | --- | --- |
| 服务端 | `server/VERSION` | CI 注入 ldflags；`/api/v1/version` 返回 |
| Android | `android/VERSION` | Gradle 读取写入 `versionName`；`versionCode` 由版本号计算 |
| 扩展 | `extension/manifest.json` 的 `version` | 构建脚本；`package.json` 保持一致（CI 校验） |

## 2. 标签命名

| 组件 | 标签格式 | 示例 |
| --- | --- | --- |
| 服务端 | `server-v<version>` | `server-v0.1.0` |
| Android | `android-v<version>` | `android-v0.1.0` |
| 扩展 | `extension-v<version>` | `extension-v0.1.0` |

- 标签一旦推送即触发对应组件的**发布流水线**。
- 标签必须指向 `main` 上的提交。
- CI 会校验标签版本与版本文件一致，不一致则失败。

## 3. 发版步骤

```bash
# 1. 更新版本文件（以服务端为例）
echo "0.2.0" > server/VERSION
# 2. 提交
git add server/VERSION
git commit -m "chore(server): bump version to 0.2.0"
git push origin main
# 3. 等待 main 上的 CI 通过后打标签
git tag -a server-v0.2.0 -m "server v0.2.0"
git push origin server-v0.2.0
```

Android 与扩展同理，只需修改各自版本文件。

## 4. 产物

| 组件 | 产物 | 位置 |
| --- | --- | --- |
| 服务端 | Docker 镜像 | `ghcr.io/kesry-mobile/snow-english-server:vX.Y.Z`、`:latest`、`:sha-<short>`（可选 Docker Hub 同名仓库） |
| Android | APK（配置签名 Secrets 后为固定签名 release，否则 debug） | GitHub Release 附件 `snow-english-android-X.Y.Z-release.apk` 或 `snow-english-android-X.Y.Z-debug.apk` |
| 扩展 | 解压包 zip | GitHub Release 附件 `snow-english-extension-X.Y.Z.zip` |

## 5. 变更记录

- 每个组件维护 `CHANGELOG.md`（Keep a Changelog 风格），发版时更新。
- GitHub Release 正文取自对应组件的 `CHANGELOG.md` 对应段落（或自动生成）。

## 6. 版本兼容矩阵（记录）

| 日期 | server | android | extension | 备注 |
| --- | --- | --- | --- | --- |
| 2026-12-22 | 0.1.0 | 0.1.0 | 0.1.0 | 首个 MVP |
| 2026-12-22 | 0.1.0 | 0.1.1 | 0.1.0 | Android 支持 IPv6 字面量服务器地址 |
| 2026-12-22 | 0.2.0 | 0.2.0 | 0.2.0 | 扩展/Android 增加检查更新与更新入口；扩展支持保存整句/整篇，服务端分析语法/句子/单词；Android 展示更多例句；Android 固定签名 |
| 2026-12-22 | 0.3.0 | 0.3.0 | 0.3.0 | 服务端管理后台、多用户角色/状态、注册控制；自动保存翻译内容、重复统计与 priority；Android 优先推送与已记住 |
| 2026-12-22 | 0.4.0 | 0.3.0 | 0.3.0 | 首次启动自动创建随机管理员；服务端单词释义/音标补全（单词本释义） |
| 2026-12-22 | 0.4.0 | 0.4.0 | 0.3.0 | Android：TTS 修复、上一个/下一个导航、已记住/下一个触发默写弹窗 |
| 2026-12-22 | 0.4.0 | 0.4.0 | 0.3.1 | 扩展：单词翻译改走有道词典、单词链跳过 MyMemory、缓存 v2 清理旧错误译文 |
| 2026-12-22 | 0.4.0 | 0.4.0 | 0.3.2 | 扩展：改为必应网页免费翻译修复单词译文（configuration→配置），缓存 v3；移除直连有道（CORS 403） |
| 2026-12-22 | 0.4.0 | 0.4.0 | 0.3.3 | 扩展：移除有道 CORS 报错；百度词典优先并展示多语境释义（configuration→配置/布局/构造/组态）；缓存 v4 |
| 2026-12-23 | 0.4.0 | 0.4.0 | 0.3.4 | 扩展：翻译缓存按实际 provider 存储；auto 仅信任首选 provider 缓存，后备缓存仅在首选失败后使用；缓存 v5 清除旧兜底结果 |
| 2026-12-23 | 0.4.0 | 0.5.0 | 0.3.4 | Android：TTS 音色/音调可调，接入有道/百度免费在线 TTS，失败自动回退系统 TTS |
| 2026-12-23 | 0.4.0 | 0.6.0 | 0.3.4 | Android：在线 TTS 增加 Edge 神经男/女声（美音/英音），有道/百度保留为备用 |
| 2026-12-23 | 0.4.0 | 0.7.0 | 0.3.4 | Android：Edge TTS 英文音色扩展到 46 个（美/英/澳/加/印等，男/女可筛选），默认 Edge 美音女声 |
| 2026-12-23 | 0.4.0 | 0.8.0 | 0.3.4 | Android：做题支持选择/默写/填写（例句填空）/综合/听力，先选题型，结果页错题回顾 |
| 2026-12-24 | 0.4.0 | 0.8.0 | 0.4.0 | 扩展：整页翻译新增“仅译文（保留译文）”显示方式，弹窗/设置可切换，恢复原文可还原 |
| 2026-12-24 | 0.5.0 | 0.9.0 | 0.4.0 | 服务端/Android：管理后台知识导入（PDF/Word/文本自动分析短句/长句/长难句/单词，级别+领域，发布给用户）；Android「资料」列表、下载单词与句子浏览 |
| 2026-12-24 | 0.5.0 | 0.9.0 | 0.4.1 | 扩展：整页翻译按句子/短语翻译，不再对单个单词返回带词性的词典释义（划词/快速翻译仍保留词典模式） |
| 2026-12-24 | 0.5.1 | 0.9.1 | 0.4.2 | 修复：管理后台的单词/语法修改同步到 Android；Android 单条坏数据不再中断同步、“已记住”可撤销；扩展同步队列不再被单条数据卡死、approval 注册模式提示 |
| 2026-12-29 | 0.5.1 | 0.9.1 | 0.4.3 | 扩展：整页翻译不再破坏页面样式（跳过视觉隐藏文本与布局容器、译文不再作为兄弟节点插入、仅译文模式保留链接与样式） |

## 7. 分支与提交

- 主分支：`main`，保护策略建议：要求 CI 通过。
- 提交信息：Conventional Commits，例如 `feat(server): add wordbook sync`、`fix(extension): handle 401`。
- 提交者：`kesry-mobile <kesry@139.com>`（仓库级配置）。
