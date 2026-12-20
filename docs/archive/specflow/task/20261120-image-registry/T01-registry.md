# T01 全局制品仓库资源
最后修改时间: 2026-11-20 18:35:26

联合审查：前后端交付已接受。主责复验短主机名修复、6 项表单测试、相关 Go 测试及 `git diff --check`。共享差异标识：Proto blob `a6cc49eecb545b61f3f3dbad620257be0b5a96ca`，生成 TS `7feb795f7dcc3a5ba044c6bfabd05a2766743fda`。额外 `buf lint` 因既有包命名规则未通过；数据库实例迁移、浏览器和真实 Registry/SSH 未验证，不作为本次通过项。下游引入实际仓库引用时须验证删除冲突。

## Review status / 方案状态

Accepted，方案修订 2。阶段授权及当前分配以[总计划](../../plan/20261120-image-registry.md)为准。

## Goal and acceptance / 目标与验收

交付 A01：管理员在“持续集成 → 制品仓库”新增、编辑、查看和删除外部 OCI Registry 目标。资源字段为名称、Registry host（不含 scheme）、默认 namespace、全局共享 `registry_token` 凭据 ID。页面与代码仓库、凭据并列，职责仍分开。

- 列表和详情只返回凭据 ID/名称，不返回秘密；删除被流水线输出或 Environment 引用的 Registry 应拒绝并说明引用冲突。
- 复用当前全局代码仓库和凭据的跨项目模型，不新增 project ACL 或复制凭据密文。
- 支持 host 带端口；namespace 可为空，非空时是镜像名前缀。登录目标为 host，不含 namespace。
- 受管凭据类型限 `registry_token`，其数据约定为 `username:password`；更新仍经凭据现有加密服务。

## Inputs and eligibility / 输入与可开始条件

无前置 task。代码基线 `77df7bf5996b9896dea84f115952be3230ca2425`，计划修订 2；T01 分配编号 `90c1259f-9384-4e73-8e30-1a0da2391008`，由后端成员和前端成员联合完成，用户授权来源 `0S9KZ1T0C00RV`。开始修改前两位执行者分别写入接收记录。

## Scope and ownership / 范围与文件

- 后端：新增 Registry model / SQL migration / sqlc query / repository / usecase / Proto / HTTP route-handler / bootstrap wiring 与相关测试；资源端点使用单数形式 `/api/ci/artifact-registry`。
- 前端：新增 API/service、全局资源列表与表单页面、导航入口及轻量单测；同步更新凭据页面 `registry_token` 的 `username:password` 输入提示。
- 后端维护 Proto 与生成文件；前端只改 `web/src` 非生成文件。字段契约先固定为 `id,name,host,namespace,credential_id,credential_name`，秘密不出 API。
- 不接触流水线输出编辑、runner 推送、环境拉取、真实 Registry 运维。

## Technical decisions / 技术设计

沿用持续集成下全局仓库/凭据 API 的权限和错误模式。Registry 与源码 Repository 使用不同模型；不把 OCI Registry URL 伪装成 Git Repository。删除保护以实际引用为准，若下游表暂未创建，应在后续迁移中补引用约束或检查，不在本任务增加无调用方抽象。

## Implementation outline / 实施安排

1. 后端先提交资源字段/API contract 和生成客户端；不得暴露解密值。
2. 前端按上述 contract 接入全局 CRUD 页面，与后端协调生成代码时点。
3. 覆盖全局唯一名称、字段校验、凭据类型限制、删除引用保护和前端表单主流程。
4. 运行目标 package 测试、Proto/sqlc 生成检查及前端相关轻量测试。

## Checks and delivery / 检查与交付

交付前在本文记录实际文件、验收结果、检查命令/结果、未运行项、风险和可核对工作区版本。交付摘要由执行者在 Conflua 当前会话提供；主责审查实际代码及证据后才接受并放行 T02。

## Risks / 风险

- 现有 `registry_token` 仅可保存，尚无凭据格式文档；本任务把值契约明确为 username/password 组合，并同步输入提示和凭据文档。
- 当前仓库无真实 Registry 联调条件；本任务不声称完成推送验证。

## Reception and progress / 接收与进展

接收前：无。执行者各自核对分配、计划修订、授权及基线后填写一行。

| 时间 | 分配编号 / 执行者 | 接收、进展或阻塞 | 证据 / 回报位置 |
|---|---|---|---|
| 2026-11-20 18:10:52 +08:00 | `90c1259f-9384-4e73-8e30-1a0da2391008` / 前端（`0S9KVMSM800BE`） | 接收方案修订 2；负责 `web/src` 非生成代码，复用全局共享凭据，不新增项目 ACL | 分配 `0S9M23JN002EH`，用户授权 `0S9KZ1T0C00RV`；基线 `77df7bf5996b9896dea84f115952be3230ca2425`，交付于共享工作区 |
| 2026-11-20 18:10:30 | `90c1259f-9384-4e73-8e30-1a0da2391008` / 后端（`0S9KVKNA403D1`） | 已接收方案修订 2；负责 Proto、Go、SQL、API、bootstrap 与生成文件。 | 分配 `0S9M23JN002EH`；用户授权 `0S9KZ1T0C00RV`；已核对基线 `77df7bf5996b9896dea84f115952be3230ca2425`。 |

## Delivery and review / 交付与审查

### 后端交付待审查

- 分配 `90c1259f-9384-4e73-8e30-1a0da2391008`，修订 2，授权 `0S9KZ1T0C00RV`。无前置 task；交付为共享工作区 `D:/SourceCodes/mywork/pomelo-orbit` 基于 `77df7bf5996b9896dea84f115952be3230ca2425` 的未提交变更。生成客户端已通过 `0S9M31E4W03W9` 通知前端；主机校验返工未改 Proto 或生成契约。
- 实际文件：`proto/orbit/v1/artifact_registry/`、`internal/gen/proto/orbit/v1/artifact_registry/`、`web/src/gen/proto/orbit/v1/artifact_registry/`、`sql/migration/{sqlite,mysql,postgres}/000058_artifact_registry.{up,down}.sql`、`sql/schema/{mysql,sqlite}.sql`、`sql/query/artifact_registry/`、`sqlc.yaml` 与 `internal/gen/sqlc/`。应用、仓储和路由在 `internal/application/artifact_registry/`、`internal/model/artifact_registry.go`、`internal/repository/artifact_registry.go`、`internal/repository/impl/sqlc/artifact_registry/`、`internal/api/http/handler/artifact_registry/`、`internal/api/http/routes/` 与 `internal/bootstrap/{http,stores}.go`；另更新凭据用例、仓储、日志测试与 `docs/handbook/guides/repository-credentials.md`。
- A01 后端：`/api/ci/artifact-registry` 提供 CRUD、分页和搜索，按现有项目成员身份鉴权，资源全局共享，不创建项目 ACL。名称有数据库唯一约束；仅允许全局 `registry_token`，仓库列表和详情只取凭据 ID/名称。凭据创建、导入及更新校验 `username:password`，仍通过现有加密服务保存；共享凭据接口日志只记请求元数据，不采集正文。删除被制品仓库引用的凭据返回冲突；仓库删除可映射实际 FK 冲突，流水线输出和 Environment 引用及其持久化验证待 T02/T04 加入，不创建占位表。
- 返工 `0S9M5Y4H402KF`：`fields.go` 拒绝不带端口的单标签 `registry`，避免镜像引用被解释为 Docker Hub 命名空间。`TestRegistryHostRequiresUnambiguousDockerDomain` 覆盖拒绝路径和 `localhost`、`registry:5000`、完整域名及 IP 放行；校验文件 `git hash-object` 为 `b55a40738bf6713051b7bd9664b5be36eb136cdf`。
- 已通过：`task proto`、`task sqlc`、Registry/凭据/仓储目标包非缓存 Go 测试、HTTP 与 bootstrap 目标包测试、返工后的 `go test ./cmd/... ./internal/... ./sql`、`task check`（Go lint 0 项）及 `git diff --check`。SQLite 使用实际迁移验证分页绑定、凭据筛选、唯一名称和删除引用保护。
- 未通过：额外运行的 `./bin/buf lint` 报告包名须以版本结尾；本域沿用仓库既有 `orbit.v1.<domain>` 约定，未改全局规则。未运行 MySQL/PostgreSQL 实例迁移、浏览器或真实 Registry/SSH 联调；旧的裸令牌使用前须更新为 `用户名:密码`。未提交 Git commit，无后端实施待办；请主责审查交付及 Buf 命名差异后决定是否放行 T02。

### 前端交付待审查

- 分配 `90c1259f-9384-4e73-8e30-1a0da2391008`，修订 2，授权 `0S9KZ1T0C00RV`。交付位置：共享工作区 `D:/SourceCodes/mywork/pomelo-orbit`，基线 `77df7bf5996b9896dea84f115952be3230ca2425` 的未提交变更；无前置 task。采用后端回报 `0S9M31E4W03W9` 的生成客户端和接口契约，未修改生成文件。
- 实际文件：`web/src/api/artifact_registry/{artifactRegistry.ts,artifactRegistry.test.ts}`、`web/src/views/artifact_registry/{ArtifactRegistryPage.vue,artifactRegistryForm.ts,artifactRegistryForm.test.ts}`、`web/src/{navigation.ts,navigation.test.ts,router/index.ts,i18n/locales/en-US.ts,i18n/locales/zh-CN.ts}`、`web/src/views/credential/{CredentialPage.vue,CredentialDetail.vue}`。无范围偏差。
- A01 前端：持续集成下新增独立制品仓库入口，支持搜索、分页、创建、详情、编辑和删除；选择器只读取 `registry_token` 凭据元数据，表单仅发送凭据 ID。允许主机带端口，默认命名空间可清空；删除失败在确认框保留后端错误。凭据创建、编辑和导入提示 `username:password`。`project_id` 仅提供现有成员检查上下文；没有新增 ACL。
- 局部检查：`web/` 的 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test --reporter=default --silent=false --no-color` 通过（46 文件、203 项测试）；修改文件 Prettier 检查通过。根目录 `git diff --check -- web/src` 通过。
- 未验证：未启动开发服务器或做浏览器及真实 Registry 联调；删除引用冲突的服务端验收依赖后端与后续引用路径。无前端未完成项或额外仲裁请求。T02 仍需等待主责接受 T01。

#### 前端审查返工复验

- 针对审查消息 `0S9M5Y4H402KF`，`artifactRegistryForm.ts` 拒绝无端口的单标签主机名（`localhost` 除外），提示使用完整域名或显式端口。`artifactRegistryForm.test.ts` 新增回归用例，拒绝 `registry`，保留 `localhost`、`registry:5000`、完整域名与 IPv6；未改 Proto、生成文件、后端或下游任务。
- 同一分配和共享工作区基线：`corepack pnpm test src/views/artifact_registry/artifactRegistryForm.test.ts --reporter=default --silent=false --no-color`（6 项）、全量前端单测（46 文件、204 项）、`corepack pnpm lint:fix`、`corepack pnpm typecheck` 及修改文件 Prettier 均通过。未新增浏览器或真实 Registry 联调。待主责复审。

主责在读取完整交付证据后更新总计划状态。
