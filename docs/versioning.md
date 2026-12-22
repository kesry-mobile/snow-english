# 版本管理规范

## 1. 原则

- 三个组件（`android`、`server`、`extension`）**独立版本**，互不绑定。
- 采用语义化版本 `MAJOR.MINOR.PATCH`：
  - MAJOR：不兼容的接口/数据变更
  - MINOR：向后兼容的新功能
  - PATCH：向后兼容的修复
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
| Android | Debug APK | GitHub Release 附件 `snow-english-android-vX.Y.Z-debug.apk` |
| 扩展 | 解压包 zip | GitHub Release 附件 `snow-english-extension-vX.Y.Z.zip` |

## 5. 变更记录

- 每个组件维护 `CHANGELOG.md`（Keep a Changelog 风格），发版时更新。
- GitHub Release 正文取自对应组件的 `CHANGELOG.md` 对应段落（或自动生成）。

## 6. 版本兼容矩阵（记录）

| 日期 | server | android | extension | 备注 |
| --- | --- | --- | --- | --- |
| 2026-12-22 | 0.1.0 | 0.1.0 | 0.1.0 | 首个 MVP |
| 2026-12-22 | 0.1.0 | 0.1.1 | 0.1.0 | Android 支持 IPv6 字面量服务器地址 |

## 7. 分支与提交

- 主分支：`main`，保护策略建议：要求 CI 通过。
- 提交信息：Conventional Commits，例如 `feat(server): add wordbook sync`、`fix(extension): handle 401`。
- 提交者：`kesry-mobile <kesry@139.com>`（仓库级配置）。
