# Intent / 意图：gateway-entropy

最后修改时间: 2026-12-16 20:49:30

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- 继 `artifact`、`environment`、`route` 三个领域完成单点熵减并回归 `develop` 后，本轮单点聚焦 `gateway`（托管 Traefik 网关配置、生命周期与活跃暴露聚合）领域，打通并收口**执行环境 → 网关 → 路由**基础设施与网络入口主链路。
- 基于真实源码摸底，本轮旨在消除分页静默截断、先写库后校验的一致性风险、事务内文件 I/O、非必需路径重复全项目 N+1 扫描、不可达死分支与废弃 Proto/SQL 契约、前端跨视图导入与加载竞态，同时拆解前后端千行巨石文件并补齐关键单测。

## Scope / 范围

- **纳入本轮（P0 + P1）**：
  - **P0-1（后端）**：修复 `listActiveGatewayExposures` 单页 `perPage=10000` 被 `NormalizePage` 截断为 `100` 的缺陷（改为分页遍历全量页）；拆分内部视图加载入口，消除 `UpdateGateway` 写前读取、`GatewayDefinitionForUser`、`RemoveGateway` 与 `ProvisionGateway` 等非必需路径的全项目 N+1 exposures 扫描。
  - **P0-2（后端）**：修复 `UpdateGateway` 在校验配置字段前先调用 `UpdateApplication` 持久化改名的一致性缺陷，将全部入参规范化与校验前移后再执行写操作。
  - **P0-3（后端）**：将 `CreateGateway` 中的 `os.ReadFile(s.staticConfigPath)` 与 Traefik 静态配置 YAML 渲染移出 `RunInTransaction` 数据库事务（保留未配置环境优先返回 `KindValidation` 及模板无效 0 DB 行写入语义，事务内继续通过条件 `BindGatewayApplication` 防并发重绑）；`buildGatewayEffectivePlan` 复用 `model.MergeServiceComponentEndpoints`，消除手工重复合并与无用空字符串返回值。
  - **P0-4（后端）**：清除死代码、废弃契约与装配错位：删除 `validateGatewayVersionBindings` 不可达重复判重分支、`hasGatewayEndpoint` 死函数、`validImagePullPolicy` 死校验、`dto.GatewayCreateInput.ProjectId` 未使用字段、`Service.DeleteGateway` 单行转发别名（HTTP handler 直调 `RemoveGateway`）；删除全仓零引用的 `GatewayCreateReq`（含 `initial_component_pull_policy`）并重跑 `task proto`；删除全仓零调用的 `ListGatewayApplications`（SQL/Repository/Port）并重跑 `task sqlc`；修复 `gateway/port/port.go` 贴错位置的注释并将含写方法的 `ServiceReader` 正名为 `ServiceStore`，收敛 `Service` 重复持有的两份 `servicesvc.Service` 及具体用例依赖为明确窄端口。
  - **P0-5（前端）**：消除 `ProjectInitializationPage.vue` 对 `@/views/gateway/gatewayConfigForm` 的跨视图导入，将 `gatewayConfigForm.ts`（含单测）迁至 `web/src/components/gateway/` 并删除旧路径（无兼容 re-export）；删除死函数 `gatewayUpdateRequestFromForm`；收敛两页重复的 `entrypointOptions` / `tlsModeOptions` / `acmeProfileOptions` / `noAcmeProfileValue`；移除 `GatewayDetail.vue` 手写重复的 `usesDNSProfile` 与 `as GatewayAcmeProfile` 强转。
  - **P0-6（前端）**：修复 `GatewayDetail.vue` `loadGateway` 切换项目时的异步加载竞态（增加请求序号防护，丢弃过期响应）。
  - **P1-1（后端）**：统一 `CreateGateway` / `UpdateGateway` / `normalizeGatewayConfig` 三处重复配置校验链；将 1065 行 `service.go` 按内聚职责拆分为 `service.go`、`config.go`、`definition.go`、`exposure.go`，去除重复环境加载与绑定检查样板。
  - **P1-2（后端）**：精简 `sql/query/gateway/gateway.sql`（`GatewayRuntimeServiceCode` 删去未消费 2 列；`UpdateGatewayConfig` 改为 `:execrows`），`UpsertGatewayConfig` 改为先更新后插入并统一经 `sqlcommon.TranslateError` 映射错误，对齐 `GatewayConfig` 与 `GatewayConfigByProject` 的 `NetworkName` 赋值口径；补齐 `repository_test.go`、`handler/gateway/mapper_test.go` 与 `gateway/usecase` 关键纯单测。
  - **P1-3（前端）**：拆解 1090 行巨石页 `GatewayDetail.vue`，将 4 套重复配置编辑弹窗与部署/停止运维弹窗提取为 `web/src/components/gateway/` 下的内聚组件，抽离统一的 section 校验与提交逻辑，并补齐 `GatewayDetail.vue` 与新拆组件的轻量前端单测（零警告）。
- **明确不做（控制边界）**：
  - 严禁修改 `sql/migration/`（`000001`–`000068`）及 `sql/schema/`。
  - 保留 `/api/gateway`、`/api/gateway/:gateway_id`（`GET`/`PUT`/`DELETE`）HTTP 路由及 `GatewayResp` / `GatewayUpdateReq` / `GatewayPaginatedResp` 既有字段编号与语义；保留 MCP 4 个 gateway 工具名与输出键结构；保留 `gatewayhandler.New(logger, service, authenticator)` 构造器签名以符合全站路由装配约定。
  - 保留 `deployment` 侧调用的 `GatewayForDeployment` / `SelectGatewayDeploymentVersion` 语义，不扩展重构 `deployment`、`route` 或 `project_initialization` 业务流程（`ProjectInitializationPage.vue` 仅切共享 import 并去除重复选项常量）。
  - 不留旧路径 re-export 或冗余别名；不触碰 `web/src/components/ui/` 与其他 worktree（如 `D:/SourceCodes/mywork/pomelo-orbit-1216`）；不在未经授权下执行 `git commit` / `git push`。

## Acceptance criteria / 验收标准

- A01：`listActiveGatewayExposures` 按分页循环遍历所有标准应用页（单测覆盖超百应用多页场景）并复用 `model.MergeServiceComponentEndpoints`；`UpdateGateway` 写前读取、`GatewayDefinitionForUser`、`RemoveGateway` 与 `ProvisionGateway` 不触发全项目 exposures 扫描。
- A02：`UpdateGateway` 先完成全部输入与配置校验再写库（配置校验失败时 `UpdateApplication` 零写入）；`CreateGateway` 在短事务外完成静态模板读取与 YAML 渲染，同时保留未配置环境返回 `KindValidation` 与模板非法 0 DB 行写入行为。
- A03：全仓不存在 `GatewayCreateReq`、`initial_component_pull_policy`、`ListGatewayApplications`、`hasGatewayEndpoint`、`validImagePullPolicy`、`Service.DeleteGateway` 及不可达重复判重分支；`gateway/port/port.go` 注释、命名与 `Service` 窄端口装配清晰无重复字段；Go/TS Proto 与 SQLC 生成产物同步刷新。
- A04：`service.go` 校验链收敛并按职责拆分为内聚文件；`gateway.sql` 与 `gatewayrepo` 完成 `:execrows` upsert、精简列、`TranslateError` 与 `NetworkName` 口径统一；补齐 `repository_test.go`、`mapper_test.go` 及 `gateway/usecase` 纯单测且全部通过。
- A05：前端 `gatewayConfigForm.ts`/`.test.ts` 已迁至 `web/src/components/gateway/`，旧路径已删除且无跨视图导入或兼容 re-export；死函数 `gatewayUpdateRequestFromForm`、重复选项常量、重复 `usesDNSProfile` 与强转已清理；`GatewayDetail.vue` 具备切项目加载竞态防护。
- A06：`GatewayDetail.vue` 已拆解配置编辑弹窗与运维弹窗至 `web/src/components/gateway/`，去重 4 套弹窗状态/校验样板，且补齐页面与新组件轻量单测，全量前端单测零警告通过。
- A07：主目录 `D:/SourceCodes/mywork/pomelo-orbit` 全量门禁 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `format` / `lint:fix` / `typecheck` / `test` 与 `git diff --check` 全部通过。

## Workload and decomposition / 工作量与拆分

- 后端（Proto/SQLC/Repository/Usecase/Handler/Bootstrap 微调与 Go 测试）与前端（`web/src/` 非生成共享模块、页面、组件与单测）写范围正交，拆分为 `T01`（后端）与 `T02`（前端）并行执行，完成后由主责执行 `T03` 跨端真实 diff 审查与全量门禁验收。

## Questions and decisions / 未决问题与决定

- **范围与分支确认**：频道 `0SJ0T1CXC0381` `seq: 2` 给出 `gateway` P0 + P1 与控制边界清单；用户在 `seq: 3` 明确确认「采纳建议，不新开分支，记录任务 `$conflua:specflow`，派发工作，统筹验收」。
- **目标分支与基线**：直接在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 当前分支 `develop`（基线 `262fe13a`）实施，不新开分支。

## Risks and review / 风险与审查记录

- **风险**：
  - `T01` 删除 `GatewayCreateReq` 后需运行 `task proto` 刷新 `web/src/gen/proto/orbit/v1/gateway/gateway.ts`，`T02` 严禁触碰 `web/src/gen/` 以免并行冲突；
  - `CreateGateway` 将文件读取移出事务时，必须先校验 `EnvironmentByProject` 再读 `s.staticConfigPath`，避免单测使用相对默认路径时改变未配置环境的错误优先级；
  - `UpsertGatewayConfig` 改为 `:execrows` 先更新后插入，在 MySQL 依赖 `ClientFoundRows=true`（已由 `internal/infrastructure/database/database.go:166` 保证）；
  - `GatewayDetail.vue` 拆解弹窗组件时需完整保留各表单的 `aria-invalid` / `role="alert"` / 敏感值显隐 / `DeploymentDirectoryField` 与日志抽屉联动行为。
- **授权来源**：Conflua 频道 `0SJ0T1CXC0381` `seq: 3`（用户 `0SJ0T1D1C03RM`）。
