# 文档

Pomelo Orbit 管理 CI 流水线、Docker Compose 应用部署与 Traefik 网关，支持本机和 SSH 执行环境。

[使用手册](handbook/index.md)面向平台使用者和实例维护者，提供项目配置、构建部署、网络入口及日常维护说明；在线入口为 [GitHub Pages](https://leoninew.github.io/pomelo-orbit/)。

首次使用从[自托管运行](handbook/getting-started/installation.md)和[部署首个应用](handbook/getting-started/first-deployment.md)开始；实例维护参阅[备份与恢复](handbook/operations/backup.md)、[升级](handbook/operations/upgrade.md)及[故障定位](handbook/operations/troubleshooting.md)。

参与源码开发见[本地开发](handbook/getting-started/development.md)。本目录其余内容为工程资料。

## 核心模型

| 对象 | 职责与关系 |
| --- | --- |
| Project / Environment | Project 隔离成员和业务资源；初始化后拥有一个 1:1 物理执行环境本体，保存目标平台、工作区与网关绑定。 |
| Environment Access / Node Activation | 每个环境支持配置多条本机或 SSH 接入方式（单环境至多 1 条 `local`），不同 Orbit 节点按 `node_id` 独立启用接入；切换启用接入不清空其他接入的 SSH 凭据。 |
| Environment Credential | 具体 SSH 接入的受管凭据，通过唯一的 `access_id` 归属 `environment_access`；先保存接入，再显式初始化凭据。 |
| Repository / Credential | 所有 Project 共用的代码仓库与仓库凭据（含 `git` 与 `registry` 类型），与环境 SSH 凭据分开管理。 |
| Artifact Registry | 平台级全局共享容器制品仓库（`/api/artifact-registry`），独立维护可选的 `push_credential_id`（CI 推送用）与 `pull_credential_id`（CD 拉取用），横跨 CI 推送归档与 CD 部署/重启/网关拉取鉴权，并受引用外键保护。 |
| Artifact | 不可变的镜像制品记录（`/api/artifact`），区分 `storage_type='registry'`（按成员权限支持跨项目浏览与选入版本组件）与 `storage_type='local'`（仅限产出项目）；`project_id` 保留为产出项目审计字段。 |
| Pipeline / Stage | 全局模板与阶段用于复用；Project 内的应用流水线绑定代码仓库，镜像推送目标绑定含推送凭据的 Artifact Registry，通过快照固定执行定义。 |
| Run | 流水线执行记录；运行产物沉淀为 Artifact，已映射组件的镜像可自动派生新的应用版本并写入仓库绑定与血缘快照。 |
| Application / Version / Component | Project 内的应用及其版本化 Compose 拓扑声明；Component 支持公开镜像或显式绑定 Artifact Registry（可选绑定 Artifact 血缘）。 |
| Service / Deployment | Service 绑定版本、运行覆盖和部署目录；Deployment 冻结一次异步操作的输入。 |
| Gateway / Route | 环境绑定一个 Traefik Gateway；自定义 Route 管理 HTTP/TCP 入口及目标。 |

环境 Probe 仅用于诊断；部署与流水线执行校验环境本体、当前节点启用接入、凭据与主机指纹，后台任务按 `target_node_id` 由发起节点认领。历史流水线日志读取与清理仅校验 `environment_id` 与 `target_revision`，走当前节点启用接入。SSH 失败不回退本机。Service 以最新受理的操作为准，旧任务结果不能覆盖新状态。

开发与常用命令见 [项目 README](../README.md)，工程约定见 [AGENTS.md](../AGENTS.md)。具体业务规则以对应实现、测试及进行中的变更规格为准。

Cloudflare DNS API Token 归属于当前项目级 DNS 配置（Fernet 加密保存），在网络接入“DNS 解析 → 域名管理”页内模态窗中统一查看（默认遮罩可显隐）、配置、更换与清空（需为目标 Zone 授予 Zone Read 和 DNS Edit 权限）；网关启用 `dns` / `http-dns` ACME 时只读消费该凭据（切换网关 ACME 不会清空项目 Token，更换 Token 后需重新部署网关生效）。域名管理页同时按项目维护可用域名白名单并支持跳转 Cloudflare 控制台；DNS 解析页、CLI 与 MCP 仅列出和操作当前项目已启用的域名下的记录（新增、编辑和删除限于 A 与 CNAME），操作直接写入 Cloudflare，无需网关容器运行。

前端布局、文字、表格及共享控件遵循[前端界面规范](frontend-design.md)。

访问令牌（PAT）用于 HTTP MCP（`/api/mcp`，Streamable HTTP，`mcp.http.enabled` 默认开启）、本地 stdio MCP（`pomelo-orbit mcp`，`mcp.stdio.enabled` 默认开启）及本地 CLI，与普通 `/api/*` 使用的 Web JWT 严格隔离。令牌使用 `POMELO_ORBIT_JWT__SECRET_KEY` 进行 Fernet 加密存储，列表默认遮罩，可显隐及复制；认证仍使用令牌哈希。迁移前仅保存哈希的记录，其可查看令牌值为空，需要重新创建才能查看或复制。更换该密钥会影响已有令牌密文及其他加密凭据的解密。

本次现代云原生 DevOps 前端设计语言升级（方案 A）的[意图](archive/specflow/intent/20261215-cloud-native-devops-design-language.md)、[计划](archive/specflow/plan/20261215-cloud-native-devops-design-language.md)和[验证结果](archive/specflow/verification/20261215-cloud-native-devops-design-language.md)已归档至 `archive/specflow/`。

## 变更记录

进行中的 SpecFlow 文档位于 `intent/`、`spec/`、`plan/`、`verification/`。

[archive/](archive/README.md) 保存历史材料，不作为当前实现或验收依据。
