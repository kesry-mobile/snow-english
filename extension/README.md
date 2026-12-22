# 雪英语浏览器扩展

## 安装（本地加载 / unpacked）

1. 下载 Release 的 `snow-english-extension-<version>.zip` 并解压到一个**固定目录**（目录根下必须有 `manifest.json`）。
   - 或者从源码构建：`npm ci && npm run build`，然后加载 `extension/dist`。
2. 打开 `chrome://extensions` → 右上角开启“开发者模式” → “加载已解压的扩展程序” → 选择上述目录。

## 升级（本地加载方式）

> Chrome 不允许未打包扩展自动更新，需要手动替换文件并“重新加载”。

1. 在扩展的 popup 或设置页点击“检查更新”（或直接到 GitHub Releases 下载最新 `snow-english-extension-*.zip`）。
2. 解压新版本，**覆盖到原来加载的那个目录**（保持 `manifest.json` 在目录根下；不要新建子目录）。
3. 打开 `chrome://extensions`，点击该扩展卡片上的“重新加载”（圆形箭头图标）。
4. 打开 popup / 设置页确认版本号已更新。

### 配置会保留吗？

会。设置、登录状态、待同步的单词/句子/文章队列都保存在 `chrome.storage.local`，与扩展 ID 绑定：

- 覆盖**同一个目录**并点击“重新加载”：扩展 ID 不变，配置和队列保留；
- 换一个目录加载、或“移除”扩展再重新加载：扩展 ID 变化/存储被清除，配置会丢失；
- 卸载扩展会清除本地数据（包括未同步队列）。

### 检查更新按钮说明

- 商店（CRX）安装：调用 `chrome.runtime.requestUpdateCheck()`，有更新时可“更新”直接重新加载完成升级。
- 未打包（unpacked）安装：点击“更新”会打开 zip 下载/发布页，之后按上面的步骤覆盖目录并重新加载即可。
