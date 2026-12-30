# Verification / 验证：monolith-convergence

最后修改时间: 2026-12-30 17:06:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **意图与计划基线**：`docs/intent/20261230-monolith-convergence.md`（`A01`–`A04`）、`docs/plan/20261230-monolith-convergence.md`（Rev 1），起始基线 `develop` `d4229804`。
- **Phase 1 铁律与文件边界核对**：
  - `*_test.go`、`*.test.ts`、`sql/**`、`proto/**`、`internal/gen/**`、`web/src/gen/**`、`web/src/i18n/**` 均为 **0 改动**。
  - 后端变更严格限定于 5 个目标包目录（`internal/api/cli/`、`internal/api/mcp/orbit/`、`internal/application/application/usecase/`、`internal/application/service/usecase/`、`internal/repository/impl/sqlc/environment/`），6 个原文件 + 8 个同包新文件。
  - 前端变更严格限定于 8 个目标视图目录（`application/`、`artifact_registry/`、`credential/`、`deployment/`、`pipeline/`、`repository/`、`service/`、`settings/`），8 个宿主组件 + 21 个同域新文件。
- **子任务交付审查与量化收敛**：
  - **`T01`（`T20` 后端 6 文件拆解）**：
    - `internal/api/mcp/orbit/http.go`（577 → `210` + `http_origin_guard.go` `213` / `http_keepalive.go` `168`）
    - `internal/api/mcp/orbit/cd_ingress_tools.go`（520 → `274` + `cd_gateway_tools.go` `79` / `cd_dns_tools.go` `181`）
    - `internal/application/service/usecase/service.go`（559 → `330` + `service_view.go` `241`）
    - `internal/repository/impl/sqlc/environment/repository.go`（549 → `268` + `access.go` `295`）
    - `internal/application/application/usecase/version_component.go`（546 → `303` + `version_component_binding.go` `255`）
    - `internal/api/cli/dns.go`（539 → `255` + `dns_records.go` `294`）
    - Go AST 逐顶层声明比对结果：6 组共 **150 项顶层声明 `0` 差异（100% 逐字等价）**；全仓非测试、非生成生产 Go 文件 `>500` 行数量归 **`0`**。
  - **`T02`（`T21` 前端 8 组件拆解）**：
    - `RepositoryDetail.vue`（639 → `161` + 3 文件 `86/243/256`）
    - `ServiceComponentDetail.vue`（627 → `122` + 3 文件 `143/227/248`）
    - `PipelineInstantiateDialog.vue`（613 → `195` + 2 文件 `268/285`）
    - `DeploymentDetail.vue`（607 → `131` + 3 文件 `104/190/300`）
    - `CredentialPage.vue`（607 → `143` + 4 文件 `121/142/152/266`）
    - `Settings.vue`（605 → `122` + 2 文件 `257/321`）
    - `ComponentBasicDialog.vue`（597 → `250` + 2 文件 `184/267`）
    - `ArtifactRegistryDetail.vue`（573 → `160` + 2 文件 `189/313`）
    - 8 宿主均 `≤300` 行（`122–250`），21 新增文件均 `≤350` 行（`86–321`）；逐组件复核 `reactive(...)` 解包、模板 `ref`（`operationLogView`、`fileInput`）、`v-model`、`defineProps`/`defineEmits`、`kebab-case` 事件、`watch(..., { immediate: true })`、`onMounted`/`onUnmounted` 与 `<form novalidate>` 均 100% 等价；既有 `ComponentBasicDialog.test.ts` 与 `PipelineInstantiateDialog.test.ts` 零修改全绿。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | 后端 6 个目标文件与 8 个新增同包文件全部 `≤350` 行（`79–330` 行）；全仓非测试、非生成生产 Go 文件 `>500` 行计数为 **`0`**；Go AST 逐顶层声明比对 150/150 项 `0` 差异；零 Go 测试文件改动。 |
| A02 | 通过 | 前端 8 个目标页面/弹窗宿主全部 `≤300` 行（`122–250` 行），21 个新增同域 composable/子组件全部 `≤350` 行（`86–321` 行）；外部路径、`defineProps`/`defineEmits` 与响应式/生命周期等价；既有前端单测文件零修改且 136 文件 / 464 用例全绿。 |
| A03 | 通过 | 独立静态扫描 `web/src`（383 个非 `gen/`、非测试源码文件）：`0` 循环依赖（SCC）、`0` `utils -> stores`、`0` 反向分层导入、`0` 跨视图导入、`0` `reka-ui` 外泄、全仓 `58/58` `<form>` 全部含 `novalidate`（`0` 缺失）；新增子组件自定义事件全部 `kebab-case` 且无非代码 `12px`/`text-xs`。 |
| A04 | 通过 | `git diff --check d4229804`、`task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql` 全部 exit 0 通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `git diff --check d4229804` | PASS（exit 0） |
| Go AST 逐顶层声明等价性比对（6 组 14 文件） | PASS（`total_decls=150`, `total_diffs=0`） |
| 全仓行数与前端静态红线扫描 | PASS（生产 Go `>500` 行 = `0`；后端 14 文件 `≤330`；前端 8 宿主 `≤250`、21 新增 `≤321`；`web/src` 383 文件 `CYCLES=0` / `UTILS_TO_STORES=0` / `REV_TO_VIEWS=0` / `CROSS_VIEW=0` / `REKA_LEAKS=0` / `FORMS=58` / `MISSING_NOVALIDATE=0`） |
| `task check` | PASS（exit 0，`66.69s`：`vue-tsc --noEmit`、`eslint src --cache`、`prettier src --check`、`golangci-lint` `0 issues.`） |
| `task test` | PASS（exit 0，`21.62s`：Vitest `136 files / 464 tests` `12.10s` + Go `-tags=unit` 全绿） |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | PASS（exit 0，`60.27s`，含 `internal/test/e2e` `1.269s`，全仓无缓存全绿） |

## Phase 2 observations / 后续二阶段观察项（本波原样保留，未混改）

- **后端观察项（来自 `T01`）**：
  1. `internal/api/mcp/orbit/cd_dns_tools.go`：`orbit_list_dns_records` 拆分 `input.Type` 时未过滤空段（如 `"A,,CNAME"` 会向 `ListRecords` 传入空字符串），与 `internal/api/cli/dns_records.go` 中 `parseRecordTypes` 略有差异；
  2. `internal/application/application/usecase/version_component.go`：`UpdateVersionComponentBasic` 与 `updateVersionComponentGroup` 存在相似的加载/索引/改名重绑依赖/校验骨架；`componentHealthcheckFromInput` 恒返回 `nil` error；
  3. `internal/repository/impl/sqlc/environment/access.go`：`RecordAccessProbe` 与 `RecordAccessHostKey` 直接包装原始数据库错误，未经过 `sqlcommon.TranslateError`。
- **前端观察项（来自 `T02`）**：
  1. `PipelineInstantiateDialog.vue` 与 `ComponentBasicDialog.vue` 的 `<AppDialog>` 均未透传 `:busy="vm.isBusy"`，且 `ComponentBasicDialog.vue` 的 `close()` 仅检查 `!saving.value` 未含 `props.busy`、`submit()` 异步返回后缺 `active`/`open`/`projectId`/`versionId` 守卫；
  2. `useArtifactRegistryDetail.ts` 的 `fetchArtifacts` 未使用 `AbortController.signal`（仅依赖递增 `artifactRequestId` 守卫）。

## Risks and conclusion / 风险与结论

- **结论**：**通过（Accepted）**。`A01`–`A04` 全部达标，零阻断缺陷，Wave S1–S4 四波专项治理至此全线验收闭环，可由主责执行 Wave S4 提交。
- **剩余风险**：本波为 100% Phase 1 纯结构拆解，行为与外部契约零变化，上述 5 条历史观察项已登记待后续 Phase 2 按需排期处理。
