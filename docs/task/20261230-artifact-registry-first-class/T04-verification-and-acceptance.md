# Task / 子任务 T04：verification-and-acceptance

最后修改时间: 2026-12-30 12:04:00

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261230-artifact-registry-first-class.md`（`Accepted`）、`docs/plan/20261230-artifact-registry-first-class.md`（Rev 1，`Accepted`），对应频道任务 `T5`
- 交付目标与验收：独立审查全部真实 diff，对照 `A01`–`A06` 逐项验证，运行全量质量门禁并产出 `docs/verification/20261230-artifact-registry-first-class.md`
- 可写范围与前置依赖：
  - 前置依赖：`T02`、`T03` 合流完成
  - 可写文件边界：`docs/verification/20261230-artifact-registry-first-class.md`（审查发现缺陷时汇报主责由主责或开发修复后复验）
- 实施步骤与检查入口：
  1. 审查全仓 `git status --short`、`git diff` 与关键源码，重点核验：
     - 三库迁移 `000077`（SQLite/MySQL/Postgres）结构与外键一致性、正向回填安全性、不修改历史迁移。
     - 零兼容层/零路由别名（`/api/ci/artifact-registry`、`/api/ci/artifact` 及旧单列 `credential_id` 无残留）/零运行时按 host 隐式猜测。
     - 凭据与秘密安全：无明文进命令行参数、`command_text`、`options_json`、日志或宿主机 `~/.docker/config.json`；本机与 SSH（Linux/Windows）成功/失败/取消路径均清理临时配置目录。
     - 血缘一致性：`UpdateVersionComponentBasic` 更改 `image` 或 `artifact_registry_id` 时必清脏 `artifact_*`；`EffectiveServicePlanHash` 含 `ArtifactRegistryId`；跨项目 `storage_type='local'` 不可越权选用。
     - 后端架构边界（`.agents/skills/backend-architecture-governance/SKILL.md`）与前端规范（`AGENTS.md`：共享组件、非代码文本不用 12px、ID 不截断、保留 `PipelineImagePushCard` 弹窗既有改动）。
  2. 独立运行全量验证命令并记录真实结果（不凭缓存推断）：
     - `task check`
     - `task test`
     - `go test -count=1 ./cmd/... ./internal/... ./sql`
     - `cd web && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test`
     - `git diff --check`
  3. 使用 Flow 脚本生成并填写 `docs/verification/20261230-artifact-registry-first-class.md`，如实记录每条 `A01`–`A06` 证据、未运行项（如无缓存远端真机拉取）与剩余风险。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：待执行
- 实际变更与偏差：待执行
- 检查结果：待执行
- 风险与阻塞：无
