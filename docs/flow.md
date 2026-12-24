# 雪英语需求流程图

> 本文档使用 Mermaid 描述核心业务流程。GitHub 与多数 Markdown 预览器可直接渲染；也可在 <https://mermaid.live> 粘贴查看。

## 1. 总体业务流程

```mermaid
flowchart LR
    subgraph 浏览器
        EXT["Chrome 扩展<br/>划词翻译 / 整页翻译（双语/仅译文）"]
    end
    subgraph 服务端
        API["Go 服务端 API"]
        DB[("SQLite")]
        SEED["内置种子内容<br/>小学/初中/高中/CET-4/短语/语法"]
    end
    subgraph 手机
        APP["Android App<br/>学习 / 复习 / 测验 / 打卡"]
    end

    EXT -- "1. 采集单词<br/>(离线暂存→同步)" --> API
    SEED --> DB
    API <--> DB
    API -- "2. 下发词库/语法<br/>(增量同步)" --> APP
    APP -- "3. 上传进度/打卡/单词本状态" --> API
    APP -- "4. 拉取扩展采集的单词本" --> API
```

## 2. Android 学习闭环

```mermaid
flowchart TD
    A[打开 App] --> B{已登录?}
    B -- 否 --> C[配置服务器地址<br/>登录 / 注册]
    C --> D[首页]
    B -- 是 --> D
    D --> E{有到期复习词?}
    E -- 是 --> F[开始复习]
    E -- 否 --> G{今日新词未达标?}
    G -- 是 --> H[开始学习新词]
    G -- 否 --> I[语法 / 单词本 / 统计]
    H --> J[学习卡片<br/>音标·发音·释义·例句·短语]
    J --> K{自评}
    K -- 忘记 --> L[加入本轮重学<br/>遗忘计数+1]
    K -- 模糊 --> M[短间隔复习]
    K -- 记得 --> N[按 SRS 计算下次到期]
    L --> J
    M --> J
    N --> O{本轮结束?}
    O -- 否 --> J
    O -- 是 --> P[更新本地进度<br/>写入待同步队列]
    F --> J
    P --> Q[自动打卡<br/>上传训练量]
    Q --> R[首页 / 统计刷新]
    I --> D
```

## 3. 单词记忆状态机（SRS）

```mermaid
stateDiagram-v2
    [*] --> new: 加入学习
    new --> learning: 首次学习（忘记/模糊/记得）
    learning --> learning: 忘记 / 模糊 / 记得（短间隔）
    learning --> review: 连续记得且间隔 ≥ 1 天
    review --> review: 记得（间隔 × 难度因子）
    review --> relearning: 忘记（间隔重置，遗忘+1）
    relearning --> review: 重新记得
    review --> mastered: 间隔 ≥ 21 天且重复 ≥ 4 次
    mastered --> review: 复习时忘记
    mastered --> [*]: 长期不再到期
```

## 4. 扩展划词翻译流程

```mermaid
flowchart TD
    A[用户在网页选中文本] --> B[内容脚本显示悬浮按钮]
    B --> C{点击按钮 / 右键菜单}
    C --> D[发送翻译请求到后台 Service Worker]
    D --> E{本地缓存命中?}
    E -- 是 --> F[返回译文]
    E -- 否 --> G[按设置顺序选择翻译源]
    G --> H[必应免费接口]
    H -- 失败 --> I[有道免费接口]
    I -- 失败 --> J[MyMemory]
    J -- 失败 --> K[Chrome 内置翻译 API<br/>(138+, 可用时)]
    K -- 失败 --> L[提示翻译失败<br/>可切换翻译源]
    H -- 成功 --> F
    I -- 成功 --> F
    J -- 成功 --> F
    K -- 成功 --> F
    F --> M[展示译文卡片]
    M --> N{加入单词本?}
    N -- 手动 --> O[生成 clientId<br/>写入本地队列]
    N -- 自动保存且为单个单词 --> O
    O --> P{已登录且服务端可达?}
    P -- 是 --> Q[立即同步]
    P -- 否 --> R[保留在本地队列]
    Q -- 成功 --> S[移除队列项]
    Q -- 失败 --> R
```

## 5. 扩展离线队列同步流程

```mermaid
flowchart TD
    A[触发同步: 定时/启动/手动/保存时] --> B{已登录?}
    B -- 否 --> C[跳过并显示"待登录"]
    B -- 是 --> D{队列为空?}
    D -- 是 --> E[结束]
    D -- 否 --> F[取出一批 (≤100) 待同步单词]
    F --> G[POST /api/v1/wordbook/sync]
    G --> H{响应结果}
    H -- 200 --> I[移除已接受与重复项<br/>保存服务端 id]
    H -- 401 --> J[标记需要重新登录<br/>保留队列]
    H -- 429/5xx/网络错误 --> K[指数退避重试<br/>保留队列]
    I --> L{还有剩余?}
    L -- 是 --> F
    L -- 否 --> M[更新 UI: 待同步 0]
    K --> E
    J --> E
```

## 6. 服务端数据处理时序（扩展同步）

```mermaid
sequenceDiagram
    participant U as 用户
    participant E as Chrome 扩展
    participant S as Go 服务端
    participant D as SQLite

    U->>E: 选中单词并点击"加入单词本"
    E->>E: 生成 clientId，写入本地队列
    alt 在线且已登录
        E->>S: POST /api/v1/wordbook/sync (Bearer JWT)
    else 离线
        E-->>U: 提示"已暂存，稍后同步"
    end
    S->>S: 校验 JWT / 参数
    S->>D: INSERT OR IGNORE (user_id, client_id)
    D-->>S: 插入/已存在
    S-->>E: 200 {accepted, duplicates, items}
    E->>E: 从队列移除成功项
    Note over U,Android: 之后
    U->>Android: 打开 App → 单词本
    Android->>S: GET /api/v1/wordbook
    S->>D: SELECT ... WHERE user_id=?
    D-->>S: 单词列表
    S-->>Android: 单词本（含来源/上下文）
```

## 7. 服务端学习数据同步时序（Android）

```mermaid
sequenceDiagram
    participant A as Android App
    participant L as Room 本地库
    participant W as WorkManager
    participant S as Go 服务端

    A->>L: 学习/复习 → 写入 progress + pending 队列
    A->>L: 当日统计 → 写入 checkin + pending 队列
    W->>S: 有网络时触发同步
    W->>L: 读取待同步项
    W->>S: POST /api/v1/progress/sync
    S-->>W: 200 {accepted}
    W->>S: POST /api/v1/checkins
    S-->>W: 200 {checkin, streak}
    W->>L: 清除已同步项，保存 streak
    A->>S: 下拉刷新：GET /api/v1/stats/summary
    S-->>A: 统计摘要
```

## 8. 首次使用与账号流程

```mermaid
flowchart TD
    A[安装 App / 扩展] --> B[填写服务器地址]
    B --> C{已有账号?}
    C -- 是 --> D[登录]
    C -- 否 --> E[注册]
    D --> F{成功?}
    E --> F
    F -- 否 --> G[显示错误: 网络/密码/用户名占用]
    G --> D
    F -- 是 --> H[保存 token]
    H --> I[同步内容清单]
    I --> J[进入主界面]
```

## 9. 内容更新与分发流程

```mermaid
flowchart LR
    A[维护者修改 server/internal/seed/*.json] --> B[提交并打标签 server-vX.Y.Z]
    B --> C[CI: 测试 → 构建静态二进制 → 构建镜像]
    C --> D[推送 ghcr.io/kesry-mobile/snow-english-server:vX.Y.Z]
    D --> E[部署/升级容器]
    E --> F[启动时幂等导入种子数据<br/>更新 content_versions]
    F --> G[Android 拉取 /content/manifest]
    G --> H{内容版本变化?}
    H -- 是 --> I[增量拉取词库/语法]
    H -- 否 --> J[跳过]
```

## 10. CI/CD 发布流程

```mermaid
flowchart TD
    P[push / PR] --> F{改动路径}
    F -- server/** --> S1[server workflow]
    F -- android/** --> A1[android workflow]
    F -- extension/** --> E1[extension workflow]
    S1 --> S2[go vet + go test + build]
    A1 --> A2[gradle test + assembleDebug]
    E1 --> E2[npm ci + test + build]
    S2 --> T{是否推送标签?}
    A2 --> T
    E2 --> T
    T -- 否 --> Z[上传构建产物 Artifact]
    T -- server-v* --> R1[推送 GHCR 镜像<br/>可选 Docker Hub<br/>创建 GitHub Release]
    T -- android-v* --> R2[附加 APK 到 Release]
    T -- extension-v* --> R3[附加扩展 zip 到 Release]
```

## 11. 客户端检查更新流程（扩展 / Android）

```mermaid
flowchart TD
    A[用户点击"检查更新"] --> B{扩展: chrome.runtime.requestUpdateCheck<br/>Android: 请求 GitHub Releases}
    B -- 扩展商店更新可用 --> C[记录待更新版本<br/>点击"更新"→ chrome.runtime.reload]
    B -- 检查 GitHub Releases --> D[筛选 extension-v* / android-v*<br/>按 semver 取最新稳定版]
    D --> E{latest > current?}
    E -- 否 --> F[显示"已是最新版本"]
    E -- 是 --> G[显示新版本号与更新说明<br/>显示"更新/下载更新"按钮]
    G --> H{安装方式}
    H -- 扩展 unpacked --> I[打开 zip 下载/发布页<br/>解压覆盖同目录后重新加载<br/>chrome.storage.local 配置保留]
    H -- Android --> J[浏览器打开 APK 下载地址<br/>安装覆盖（需同签名）<br/>DataStore/Room 数据保留]
    B -- 网络错误/限流 --> K[显示可读错误提示，可重试]
```

## 12. 整句 / 整篇文章保存与分析流程（v0.2.0）

```mermaid
flowchart TD
    A[扩展：划词翻译 / 整页翻译] --> B{保存内容}
    B -- 保存句子 --> C[savePassage kind=sentence<br/>segments=[text, translation]]
    B -- 保存整篇 --> D[收集已翻译块 segments<br/>savePassage kind=article]
    C --> E{已登录且服务端可达?}
    D --> E
    E -- 否 --> F[写入 passageQueue 本地队列]
    E -- 是 --> G[POST /api/v1/passages/sync]
    F --> G
    G --> H[服务端：切分句子]
    H --> I[识别语法点 DetectGrammar]
    I --> J[提取单词 ExtractWords]
    J --> K[匹配词库 words<br/>命中 wordId]
    K --> L[保存 passages / sentences / sentence_words]
    L --> M{collectWords?}
    M -- 是 --> N[去重写入 wordbook<br/>clientId=auto:lemma]
    M -- 否 --> O[跳过]
    N --> P[返回分析摘要]
    O --> P
    P --> Q[扩展显示：句子数/单词数/语法点数]
    Q --> R[Android：单词卡片<br/>GET /examples?word= 展示更多例句]
```

## 13. 管理后台与多用户流程（v0.3.0）

```mermaid
flowchart TD
    A[管理员打开 /admin/] --> B[POST /api/v1/auth/login]
    B --> C{role=admin?}
    C -- 否 --> D[提示非管理员并清除 token]
    C -- 是 --> E[保存 token 到 localStorage]
    E --> F[概览 GET /admin/overview]
    E --> G[用户管理 /admin/users]
    E --> H[提交内容 /admin/passages /admin/wordbook]
    E --> I[内容管理 /admin/words /admin/grammar]
    E --> J[设置 registrationMode]
    G --> K[创建/批准/禁用/设管理员/重置密码/删除]
    H --> L[按 userId/kind 筛选并删除]
    I --> M[新增/编辑/软删除，source=admin]
    J --> N[open / approval / closed]
    N --> O{注册模式}
    O -- closed --> P[注册接口返回 REGISTRATION_CLOSED]
    O -- approval --> Q[新用户 status=pending，管理员批准后可登录]
    O -- open --> R[新用户 active]
    F --> S[普通用户各自的数据: wordbook/passages/progress/checkins 按 JWT user_id 隔离]
```

## 14. 自动保存、重复统计与优先推送流程（v0.3.0）

```mermaid
flowchart TD
    A[扩展：划词翻译 / 整页翻译完成] --> B[自动生成 passage<br/>确定性 clientId]
    B --> C{服务端已配置且已登录?}
    C -- 否 --> D[写入 passageQueue 本地队列]
    C -- 是 --> E[POST /api/v1/passages/sync]
    D --> E
    E --> F[服务端切句/语法/单词分析<br/>写 sentences.text_hash]
    F --> G[自动收集单词到 wordbook]
    G --> H[GET /api/v1/priority<br/>按重复次数排序，过滤 mastered/snoozed]
    H --> I[Android 学习队列：到期复习 → 优先词 → 新词]
    H --> J[Android 首页：高频句子]
    I --> K{用户点“已记住”}
    K -- 是 --> L[progress state=review, dueAt=+30天<br/>snoozedUntil=+30天<br/>wordbook status=learning]
    L --> M[同步到服务端；30 天内 priority 过滤]
    M --> N[30 天后恢复复习/优先]
```
