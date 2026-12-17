# Intent / 意图：project-entropy

最后修改时间: 2026-12-17 10:25:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- 完成 `artifact`、`environment`、`route`、`gateway`、`service`、`application`、`pipeline`、`deployment`、`pipeline_run` 九个领域的熵减收口后，本轮按 `seq: 58` 自主推进节奏切入剩余体量最大的 **`project`** 家族域（`project` + `project_handover` + `project_initialization`，后端 ~2,297 行、前端 ~2,747 行，合计 ~5,044 行，包含 1,060 / 834 / 543 行三大前端巨石页与零单测仓储/HTTP Handler）。
- 基于真实源码逐文件审计，本轮旨在根治后端初始化 `ready` 守卫绕过、`RemoveMember` 移除最后成员致项目永久孤立、`CreateProject`/`AddProjectMember` 非原子与唯一冲突返回 500、`ImportDocument` 先解密后鉴权、缺失 `TransactionRunner`、上传超限误报、就绪项目仍下发 `DNSApiToken` 明文与日志未脱敏、slice 就地篡改及零仓储/Handler 测试问题；同时根治前端全停用项目清空 `projects` 列表锁死恢复、`ProjectDetail` 不监听 `props.id` 致跨项目误改、非管理员 `userApi.list` 403 破坏成员表、`ProjectInitializationPage` 跨项目覆写/路由劫持/脏表单探测覆盖、`ProjectPage` 未捕获 rejection 与 8 个 Busy 弹窗可 Esc 关等缺陷，并拆解三大巨石页、补齐轻量零警告单测。

## Scope / 范围

- **纳入本轮（P0 + P1）**：
  - **P0-1（后端：初始化 `ready` 守卫与冲突语义）**：
    - `project_initialization/usecase/service.go`：`PrepareSSHEnvironment` 补 `Status` 检查，对 `StatusReady` 项目返回 `apperror.KindConflict`；`CreateGateway` 在 `StatusReady` 时返回 `apperror.KindConflict`（而非误报 400“需先配置环境”），并移除冗余第二次 `LoadForUser`；同步修正 `service_test.go` fake 与真实 `environmentsvc` 一致性。
  - **P0-2（后端：成员孤立保护、仓储原子性与错误翻译）**：
    - `project/usecase/service.go`：`RemoveMember` 在移除前校验成员数（单测+持久化保护），禁止移除项目最后一名成员（返回 `KindValidation`/`KindConflict`），避免项目永久孤立。
    - `projectrepo/repository.go`：`CreateProject` 与 `AddProjectMember` 包裹 `tx.RunInTx(ctx, r.db, ...)`；`CreateProject` 翻译唯一冲突为 `repository.ErrDuplicate`（用例映射 `KindConflict`）；`AddProjectMember` 对唯一冲突幂等返回 `nil`；`Update` 映射 `repository.ErrNotFound` 为 `KindNotFound`。
  - **P0-3（后端：`project_handover` 鉴权先于解密、事务边界、上传错码与防就地篡改）**：
    - `project_handover/usecase/service.go`：`ImportDocument` 改为先校验包结构与（`ImportModeReplace` 时）成员鉴权，再解密凭据，消除未经授权的 `Jwt.SecretKey` 解密探测；为 `handoversvc.Service` 注入 `TransactionRunner`（`bootstrap/http.go` 接线）并在 `Import` 内部包裹事务；`remapServiceDefinition` 克隆 `Components` 切片不再就地篡改调用方入参；`Import` 消除重复 `sourceDefinitionIds`；`ExportHandover` 消除 handler+usecase 双次 `LoadForUser`。
    - `handler/project/handover.go`：正确识别 `*http.MaxBytesError`（返回 413/明确超限提示而非“缺少文件”）；校验路由与 `mode` 一致性（`/api/project/handover` 拒绝 `mode=replace`，`/api/project/:project_id/handover` 拒绝 `mode=new`）。
  - **P0-4（后端：敏感默认项收敛与 HTTP 日志脱敏）**：
    - `project_initialization/usecase/service.go`：当项目已为 `StatusReady` 时不再下发 `Defaults`（尤其服务端全局明文 `DNSApiToken`）；未完成初始化时保持向导所需默认项契约不变。
    - `internal/api/http/middleware/logging.go`：`privateKeyJSONField` 增加 `dns_api_token`、`cert_key` 脱敏（补单测）。
  - **P0-5（前端：`useProjectStore` 与 `useProjectInitializationStore` 状态与竞态修复）**：
    - `web/src/stores/project.ts`：`selectFallbackProject` 在无活跃项目时仅清理 `activeProjectId`/`activeProjectSummary` 与持久化键，**不再清空 `projects.value`**（修复停用最后一个项目后无法查看/恢复/删除）；`fetchProjects()` 引入递增请求序号，防止旧请求覆盖新结果或误改 `activeProjectId`。
    - `web/src/stores/projectInitialization.ts`：修复全局 `loading` 在并发切项目时提前置 `false`、为 `clear()` 与并发请求引入版本/序号失效守卫（避免清缓存后在途请求回写陈旧状态、避免过期 `fetchStatus` 覆盖刚提交的写结果）；在 `AppUserMenu.vue` 登出及 `ProjectPage` 删除/handover replace 后调用 `clear()`。
  - **P0-6（前端：`ProjectDetail.vue` 路由响应、非管理员成员表与竞态修复）**：
    - 补 `watch(() => props.id, ...)` 监听，切换 `/project/A`→`/project/B` 时同步重置全部状态与弹窗并重新加载，杜绝跨项目误改。
    - 解耦 `fetchMembers()` 与 `userApi.list()`（不绑在同一个 `Promise.all`）：成员列表独立展示，`userApi.list` 仅在打开添加成员弹窗（或有 `user:read` 权限）时加载且失败不破坏成员表。
    - 补齐递增序号/卸载守卫、加载失败错误态与重试按钮（失败时禁用写操作）、客户端搜索不再重拉、表单提交加 `operating` 防重入。
  - **P0-7（前端：`ProjectInitializationPage.vue` 跨项目覆写/路由劫持、脏表单与操作锁修复）**：
    - 统一以路由 `projectId` 为单一真源（同步冷加载缺失 `activeProjectName` 时拉取项目信息避免 SSH 注释生成 `project=null`）。
    - `loadStatus`/`openSshCommand`/`saveEnvironment`/`probeEnvironment`/`createGateway` 全量补递增序号、`projectId` 核对与 `onUnmounted` 守卫，杜绝切项目覆写与卸载后 `router.replace` 劫持；`resetWorkspace` 同步清空 `gatewayErrors`/`environmentSubmitError`/`gatewaySubmitError`/`activeOperation`。
    - `probeEnvironment` 正确检查 `saveEnvironment` 布尔返回值（验证失败时不继续探测并覆盖用户编辑）；Step 3 全部输入/选择与 Stepper 在 `operating` 时锁定并补防重入；修复 `probeCheckState` 错误态显示、ACME 切换清关联错、必需 Select `resetValue` 与 `SshInitializationCommandDialog` 空态文案。
  - **P0-8（前端：`ProjectPage.vue` 未捕获异常、Busy 弹窗、参数漂移与表单细节修复）**：
    - `fetchProjects` 补 `try/catch` 与错误态重试，消除未捕获 promise rejection（保证 `?handover=import` 正常打开且监听路由/清理参数）；修复 `redirect`→`returnTo` 跳转参数漂移。
    - `ProjectPage` 与 `ProjectDetail` 全部 `AppDialog` 改受控 `@update:open`，Busy 时禁止 Esc/遮罩关闭、关闭时清错；所有触发/提交入口补 `:disabled="operating"` 与重入守卫；修复 `code` 校验 trim、name `maxlength="100"`、`!overrideEnvironment` 不发 `decryptionKey`、拖拽 JSON 文件校验、列表空/错/加载隐藏分页、客户端搜索不重拉、`exportHandover` `finally` 延迟释放 blob URL；`projectApi` 路径参数补 `encodeURIComponent`、`importHandover` 补 60s 超时。
  - **P1-1（后端：死代码/冗余清理、拆解 `project_handover` 与补齐测试）**：
    - 删除零引用 `model.ProjectMember`、未用 `project_initialization.Handler.logger`（保留 `New` 签名）、`ensureCodeAvailable` 冗余第 3 参、`normalizeProjectDefinition`、零外部调用 `ErrInvalidProjectFields`、`project/handler.go` 重复 `h.logger.Error`、`Create`/`CreateFromDefinition` 重复逻辑；`UpdateProject` SQL 仅更新 `name, updated_at`（重跑 `task sqlc`）；修复 `utf8.RuneCountInString(name)`、`AddMember`/`RemoveMember`/`DecryptionKey` `TrimSpace` 与 `remapRouteDefinition` 空 `ServiceId`。
    - 按职责拆分 559 行 `project_handover/usecase/service.go`（如 `service.go`/`export.go`/`import.go`/`validate.go`/`crypto.go`）。
    - 新增 `projectrepo/repository_test.go`、`handler/project/handler_test.go`、`handler/project_initialization/handler_test.go`，扩展 `project`/`project_handover`/`project_initialization` usecase 单测。
  - **P1-2（前端：拆解三大巨石页、清理死 i18n 键与轻量零警告单测）**：
    - 抽离 `ProjectPage`/`ProjectDetail` 共享的 `ProjectFormDialog.vue`、`ProjectLifecycleDialogs.vue` + `projectForm.ts`，及 `ProjectHandoverImportDialog.vue`、`ProjectMembersCard.vue`；拆解 `ProjectInitializationPage.vue`（1,060 行）抽离 `InitializationStepProbe.vue`、`InitializationStepGateway.vue` 等子组件；清理 `zh-CN`/`en-US` 中 `project.*` 未用死键。
    - 新增/扩展轻量零警告单测：`api/project/project.test.ts`、`api/project/initialization.test.ts`、`components/project/SshInitializationCommandDialog.test.ts`、`stores/project.test.ts`、`stores/projectInitialization.test.ts`、`views/project/ProjectPage.test.ts`、`ProjectDetail.test.ts`、`ProjectInitializationPage.test.ts`。
- **明确不做（控制边界）**：
  - 严禁修改 `sql/migration/`、`sql/schema/`、`proto/*`、`web/src/gen/*`、`web/src/components/ui/`、`web/src/router/` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
  - 保留全部活契约：`repository.ProjectReader`/`ProjectStore` 15 个方法与 33 条 SQL、`mcp/orbit` `ProjectService`、`usersvc` `RemoveUserFromAllProjects`、`handover` v3 协议格式与加密规则、`MutatingUnitOfWork` 跳过 `"/api/project-initialization/probe"`；前端 `useProjectStore`/`useProjectInitializationStore`/`projectEnvironmentApi`/`projectInitializationApi`/`SshInitializationCommandDialog` 对外契约 100% 兼容。
  - 不加兼容层与别名兜底；不新开分支，不推送。

## Acceptance criteria / 验收标准

- A01：`PrepareSSHEnvironment` 与 `CreateGateway` 对 `StatusReady` 正确返回 `KindConflict` 且无冗余 `LoadForUser`；`StatusReady` 时不再下发 `Defaults.DNSApiToken`；`middleware/logging.go` 脱敏 `dns_api_token` 与 `cert_key`；单测覆盖。
- A02：`RemoveMember` 禁止移除最后一名成员；`CreateProject`/`AddProjectMember` 具备 `tx.RunInTx` 与唯一冲突翻译/幂等处理；`Update` 映射 `ErrNotFound`→404；`utf8.RuneCountInString` 与参数 `TrimSpace` 对齐；`projectrepo` 与 `project` 用例/Handler 测试覆盖。
- A03：`ImportDocument` 先校验包结构与成员鉴权再解密；`handoversvc.Import` 接入 `TransactionRunner` 且 `remapServiceDefinition` 不就地篡改切片；`handover.go` 正确识别 `*http.MaxBytesError` 与校验路由/`mode` 一致性；消除重复 `LoadForUser`/`sourceDefinitionIds`；清理死代码与拆分 `project_handover/usecase/service.go`；`task sqlc` 刷新且零死符号残留。
- A04：`useProjectStore` 停用最后活跃项目不再清空 `projects.value` 且 `fetchProjects` 防并发乱序；`useProjectInitializationStore` 消除并发 `loading` 竞态与 `clear()` 回写并在登出/删除/replace 时清理；`ProjectDetail` 监听 `props.id`、解耦 `userApi.list` 403、补齐竞态/错误态与 Busy 弹窗守卫。
- A05：`ProjectInitializationPage` 统一路由 `projectId` 真源、修复冷加载项目名、全量异步加序号/卸载守卫、`resetWorkspace` 清全错、`probeEnvironment` 尊重 step-1 校验、操作中锁表单与步进器；`ProjectPage` 补 `fetchProjects` 捕获、Busy 弹窗与参数修复；拆解三大巨石页、清理死 i18n 键并补齐全部轻量零警告单测。
- A06：主目录 `D:/SourceCodes/mywork/pomelo-orbit` 跨端合流后独立复跑 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、全量零警告前端单测与 `git diff --check` 全部通过。

## Workload and decomposition / 工作量与拆分

- 本轮不修改 `.proto` 与 `web/src/gen/*`，`T01`（后端）与 `T02`（前端）写范围 100% 正交并行实施；合流后由主责执行 `T03` 审查与全量门禁验收。

## Questions and decisions / 未决问题与决定

- **授权来源**：Conflua 频道 `0SJ0T1CXC0381` `seq: 58`（用户 `0SJ0T1D1C03RM` 明确授权「按此提交，然后继续挑下一个高价值领域 / 后续自主按此节奏推进」）。
- **工作区与基线**：直接在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 当前分支 `develop`（基线 `238b5ae7`）实施，不新开分支。

## Risks and review / 风险与审查记录

- **风险**：
  - `useProjectStore` 被 30+ 页面复用，`T02` 必须严格保持所有导出状态、getter、action 与 localStorage 键 100% 向后兼容；
  - `SshInitializationCommandDialog.vue` 与 `projectEnvironmentApi` 被 `environment`/`service`/`gateway` 复用，props/emits/签名不可破坏；
  - `project_initialization` 在非 `ready` 状态下仍需保持 `Defaults` 给向导初始化表单使用，仅在 `ready` 状态下收敛敏感默认值。
