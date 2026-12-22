# 雪英语文档

| 文档 | 内容 |
| --- | --- |
| [requirements.md](requirements.md) | 需求文档：背景、范围、功能/非功能需求、验收标准、里程碑、风险 |
| [flow.md](flow.md) | 需求流程图（Mermaid）：总体流程、学习闭环、SRS 状态机、划词翻译、离线同步、CI/CD |
| [architecture.md](architecture.md) | 系统架构、技术选型、目录结构、核心设计决策、部署形态 |
| [api.md](api.md) | REST API 规范（v1） |
| [data-model.md](data-model.md) | 服务端 SQLite 数据模型与一致性约定 |
| [versioning.md](versioning.md) | 三端独立版本管理与发版流程 |
| [ci-cd.md](ci-cd.md) | GitHub Actions 工作流、Secrets、镜像与发布 |
| [design/server.md](design/server.md) | 服务端详细设计 |
| [design/android.md](design/android.md) | Android 端详细设计 |
| [design/extension.md](design/extension.md) | 浏览器扩展详细设计 |
| [design/passage-analysis.md](design/passage-analysis.md) | 整句/整篇文章分析：语法、句子、单词与例句（v0.2.0） |
| [design/admin-ui.md](design/admin-ui.md) | 管理后台：多用户、角色状态、注册控制、内容与提交管理（v0.3.0） |
| [design/enrichment-bootstrap.md](design/enrichment-bootstrap.md) | 首次启动管理员与单词释义补全（v0.4.0） |
| [design/auto-save-priority.md](design/auto-save-priority.md) | 自动保存、重复统计、priority 与"已记住"（v0.3.0） |

## 阅读顺序

1. [requirements.md](requirements.md) —— 了解要做什么
2. [flow.md](flow.md) —— 了解业务怎么流转
3. [architecture.md](architecture.md) —— 了解怎么实现
4. 各组件 `design/*.md` 与 [api.md](api.md)、[data-model.md](data-model.md) —— 开发依据
5. [versioning.md](versioning.md)、[ci-cd.md](ci-cd.md) —— 发布与运维

> 所有文档中的域名、账号、密码、密钥均为虚构占位内容，真实凭据只存在于本地 `.security/`（不入库）与 GitHub Secrets。
