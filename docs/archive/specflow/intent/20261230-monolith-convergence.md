# Intent / 意图：20261230-monolith-convergence

最后修改时间: 2026-12-30 15:24:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- 经过前 5 轮架构熵减（截至基线 `c43be05b`），全仓最重的 `700–1030` 行巨型文件均已拆解，但后端仍有 5 个超过 500 行的生产 Go 文件、前端仍有 8 个 `573–639` 行的重型视图与弹窗组件集中承载多段独立职责，影响后续维护与审查效率。
- 目标：在 Wave S1–S3 完成数据层与 N+1 改造后，按 Phase 1 纯结构拆解铁律（**零业务逻辑变更、零 Schema 变更、零对外契约变更、零错误文案/常量/样式变更、零测试断言修改**），将上述 5 个后端大文件与 8 个前端重型组件全部收敛至 `≤350` 行（前端页面/弹窗宿主 `≤300` 行），实现全仓后端 0 个 >500 行生产文件与前端重型页面显著收敛。

## Scope / 范围

- 纳入范围：
  - **后端 6 个 >500 行生产 Go 文件（全部拆至 ≤350 行；含 Wave S3 新增批量查询后超过 500 行的 `sqlc/environment/repository.go`）**：
    1. `internal/api/mcp/orbit/http.go`（577 行）
    2. `internal/application/service/usecase/service.go`（559 行）
    3. `internal/repository/impl/sqlc/environment/repository.go`（549 行）
    4. `internal/application/application/usecase/version_component.go`（546 行）
    5. `internal/api/cli/dns.go`（539 行）
    6. `internal/api/mcp/orbit/cd_ingress_tools.go`（520 行）
  - **前端 8 个最重视图与弹窗组件（宿主 ≤300 行，新增子模块 ≤350 行）**：
    1. `web/src/views/repository/RepositoryDetail.vue`（639 行）
    2. `web/src/views/service/ServiceComponentDetail.vue`（627 行）
    3. `web/src/views/pipeline/components/PipelineInstantiateDialog.vue`（613 行）
    4. `web/src/views/deployment/DeploymentDetail.vue`（607 行）
    5. `web/src/views/credential/CredentialPage.vue`（607 行）
    6. `web/src/views/settings/Settings.vue`（605 行）
    7. `web/src/views/application/components/ComponentBasicDialog.vue`（597 行）
    8. `web/src/views/artifact_registry/ArtifactRegistryDetail.vue`（573 行）
- 明确不纳入：
  - 严禁在拆解过程中顺手修改业务逻辑、错误码/错误文案、校验顺序、样式类名、i18n 文案或对外路由/Proto/MCP 工具签名。
  - 严禁修改任何 SQL、迁移、生成代码（`internal/gen/**`、`web/src/gen/**`）或既有测试断言。
  - 拆解中发现的逻辑异味或潜在优化仅记录到观察项清单，不得在本波混改。

## Acceptance criteria / 验收标准

- A01：后端 5 个目标文件及对应同包拆分新增文件全部 `≤350` 行，全仓非测试、非生成生产 Go 文件中 `>500` 行数量归 `0`；逐顶层声明比对与拆解前 100% 逐字等价，零 Go 测试文件改动。
- A02：前端 8 个目标页面/弹窗组件宿主全部 `≤300` 行、所有新增 composable 与子组件全部 `≤350` 行，外部调用方零破坏，既有前端单测文件（含 `ComponentBasicDialog.test.ts` 等）零修改且全绿。
- A03：前端维持 `0` 循环依赖、`0` `utils -> stores`、`0` 反向分层导入、`0` 跨视图导入、`0` `reka-ui` 外泄，且全仓 `<form>` 100% 保留 `novalidate`（0 缺失）。
- A04：全量质量门禁 `task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql` 与 `git diff --check` 全部通过。

## Workload and decomposition / 工作量与拆分

- 后端 5 文件与前端 8 组件可写范围 100% 隔离，拆为 3 个子任务：`T01`（后端 5 文件纯结构拆解）、`T02`（前端 8 组件纯结构拆解，与 `T01` 完全并行）、`T03`（独立逐声明等价性核查与全量只读门禁验收，依赖 `T01` 与 `T02`）。

## Questions and decisions / 未决问题与决定

- 已决：严格执行 Phase 1 纯结构拆解铁律，避免与业务变更混杂导致审查失真。
- 已决：后端拆解全部在各自原包内按职责分文件组织，不改变导出符号、包名或方法接收者；前端拆解遵循既有 `use*` composable + 同域 `components/*`（自定义事件 `kebab-case`，保留原有 `defineProps`/`defineEmits`/`aria-*`/`id`/表单 `novalidate`）范式。

## Risks and review / 风险与审查记录

- 风险：Vue 组件拆出 composable 时若将顶层 `Ref` 解构不当或破坏 `v-model` / `watch(..., { immediate: true })` / `onUnmounted` 清理时序，可能引发隐性回归；缓解：延续前 4 轮已验证的 `reactive(...)` 包装与显式无参事件处理器模式，并由 `验收` 逐组件核对响应式与生命周期等价性。
- 用户授权来源：Conflua 频道 `0SM6GTQ4G0A1R` 消息 `messageSeq: 104`（人类成员 `用户 0SM6GTQPM0B47` 接受 4 波规划并要求建立意图与任务拆解）。
