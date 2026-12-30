# Plan / 计划：20261230-monolith-convergence

最后修改时间: 2026-12-30 15:28:30

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261230-monolith-convergence.md`（状态 `Accepted`）
- 验收编号：`A01`、`A02`、`A03`、`A04`
- 前置依赖：Wave S3（`T10` / `20261230-backend-n1-elimination`）

## Technical decisions / 技术设计与决策

1. **后端 6 文件同包纯结构拆解（`T01`）**：
   - `internal/api/mcp/orbit/http.go`（577 行）→ 按路由注册/中间件鉴权/会话与工具调用辅助拆为 `http.go` + 1–2 个同包文件（均 `≤350` 行）。
   - `internal/api/mcp/orbit/cd_ingress_tools.go`（520 行）→ 按网关工具与路由/DNS 工具拆为 2 个同包文件（均 `≤350` 行）。
   - `internal/application/service/usecase/service.go`（559 行）→ 按服务 CRUD/查询与配置预览/覆盖辅助拆为 `service.go` + 1–2 个同包文件（均 `≤350` 行）。
   - `internal/repository/impl/sqlc/environment/repository.go`（549 行，Wave S3 新增批量查询后超 500 行）→ 按环境读写与接入/批量目标查询拆为 `repository.go` + 1 个同包文件（均 `≤350` 行）。
   - `internal/application/application/usecase/version_component.go`（546 行）→ 按组件 CRUD 与基础配置/制品绑定解析拆为 `version_component.go` + 1–2 个同包文件（均 `≤350` 行）。
   - `internal/api/cli/dns.go`（539 行）→ 按命令注册与子命令处理/输出格式化拆为 `dns.go` + 1 个同包文件（均 `≤350` 行）。
   - **约束**：原包内纯函数/方法搬移，**零逻辑/文案/常量/导出签名/测试文件修改**。
2. **前端 8 组件同域纯结构拆解（`T02`）**：
   - 页面视图（6 个，宿主 `≤300` 行，新增文件 `≤350` 行）：
     - `web/src/views/repository/RepositoryDetail.vue`（639）→ 抽离加载/操作 composable + 子卡片/弹窗组件；
     - `web/src/views/service/ServiceComponentDetail.vue`（627）→ 抽离状态/覆盖操作 composable + 子展示/编辑区块；
     - `web/src/views/deployment/DeploymentDetail.vue`（607）→ 抽离详情轮询/日志流/取消操作 composable + 顶部/信息卡片；
     - `web/src/views/credential/CredentialPage.vue`（607）→ 抽离列表/筛选/增删改 composable + 表格/筛选栏子组件；
     - `web/src/views/settings/Settings.vue`（605）→ 抽离设置加载/保存 composable + 独立配置分区组件；
     - `web/src/views/artifact_registry/ArtifactRegistryDetail.vue`（573）→ 抽离详情/制品列表/编辑删除 composable + 信息/制品表组件。
   - 重型弹窗（2 个，主弹窗 `≤300` 行，保持原路径、`defineProps`、`defineEmits`、字段 `id`/`aria-*` 与 `<form novalidate>` 100% 不变）：
     - `web/src/views/pipeline/components/PipelineInstantiateDialog.vue`（613）→ 抽离表单状态/校验/提交 composable + 子区块；
     - `web/src/views/application/components/ComponentBasicDialog.vue`（597）→ 抽离模式切换/仓库制品分页选择/校验提交 composable + 子区块（确保 `ComponentBasicDialog.test.ts` 零修改通过）。
   - **约束**：子组件自定义事件严格使用 `kebab-case`；所有新增文件停留在各自同视图域目录下，零跨视图导入、零 `components -> views` 反向导入。
3. **验证与回退策略**：Phase 1 拆解保持 100% 行为等价；若某组件在拆解中发现难以保持无副作用，优先调整拆解边界而非改动业务逻辑；全部以单一清晰 commit 落地，支持一键回滚。

## Implementation steps / 实施步骤

1. **T01（后端 5 文件拆解）**：完成 5 个 Go 大文件同包拆解，实测行数 `≤350`、全仓 `>500` 行生产 Go 文件归 `0`，通过 `./bin/golangci-lint` 与相关包 `go test -count=1`。
2. **T02（前端 8 组件拆解，与 T01 并行）**：完成 8 个 Vue 组件同域拆解，实测宿主 `≤300`、新增文件 `≤350`，通过 Prettier/ESLint/Typecheck/Vitest 与静态依赖扫描。
3. **T03（独立验收，依赖 T01 与 T02）**：执行逐声明等价性核查、响应式/生命周期核查、行数与静态红线复扫及全量只读门禁，产出 `docs/verification/20261230-monolith-convergence.md`。

## Tasks and dependencies / 任务拆解与依赖

- 方案修订与授权依据：Rev 1，工作目录 `d:/sourcecodes/mywork/pomelo-orbit`，Conflua 频道 `0SM6GTQ4G0A1R` 父任务 `T13`（`0SPEVMCEW08QB`，前置依赖 Wave S3 `T10`），意图授权消息 `messageSeq: 104`（已由用户 messageSeq: 106 批准实施、验收与逐波提交）。

| ID | 频道任务 | 任务文档 | 直接前置依赖 | 预期交付与验收归属 |
| --- | --- | --- | --- | --- |
| T01 | T20 | `docs/task/20261230-monolith-convergence/T01-backend-monolith-split.md` | Wave S3 (`T10`) | 后端 5 个 `>500` 行 Go 文件同包纯拆解至 `≤350` 行（`A01`） |
| T02 | T21 | `docs/task/20261230-monolith-convergence/T02-frontend-monolith-split.md` | 无（与 T01 前后端隔离） | 前端 8 个重型组件同域纯拆解至宿主 `≤300` / 子文件 `≤350`（`A02`, `A03`） |
| T03 | T22 | `docs/task/20261230-monolith-convergence/T03-verification.md` | T01 (`T20`), T02 (`T21`) | 独立等价性核查、静态红线与全量只读门禁验收（`A01`–`A04`） |

- 集成顺序与责任：待 Wave S3 验收提交后，主责（`产品`）并行派发 `T01`（后端）与 `T02`（前端），二者文件边界零重叠；全部完成后由 `验收` 执行 `T03`。

## Checks and review / 检查与审查记录

- 必跑检查入口：
  - `task check`
  - `task test`
  - `go test -count=1 ./cmd/... ./internal/... ./sql`
  - `git diff --check`
  - 静态行数与前端依赖/红线扫描脚本
- 审查状态：待用户确认计划后置为 `Accepted` 并排入执行序列。
