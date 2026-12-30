# Task / 子任务 T03：web-cross-view-decouple

最后修改时间: 2026-12-30 15:31:00

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261230-schema-cleanup-fk-indexes.md`、`docs/plan/20261230-schema-cleanup-fk-indexes.md`（Rev 1，父任务 `T6`，本任务 `T9`）
- 交付目标与验收：清零前端 `web/src/views/**` 最后 1 处跨视图域导入（`PipelineRunStagesCard.vue -> views/pipeline/archiveBindings`），保持行为与展示 100% 等价，覆盖 `A04`。
- 可写范围与前置依赖：
  - 可写范围：`web/src/utils/archiveImageRef.ts`（新增）、`web/src/utils/archiveImageRef.test.ts`（如适用）、`web/src/views/pipeline/archiveBindings.ts`、`web/src/views/pipeline_run/components/PipelineRunStagesCard.vue`（严禁触碰后端与 `web/src/gen/**`）。
  - 前置依赖：无（可与 `T01` 并行执行）。
- 实施步骤与检查入口：
  1. 检查 `web/src/views/pipeline/archiveBindings.ts` 中 `archiveImageRef` 及关联类型/辅助函数，将其无副作用纯函数部分下沉至 `web/src/utils/archiveImageRef.ts`。
  2. 在 `web/src/views/pipeline/archiveBindings.ts` 保留同名重导出，保证 `views/pipeline/**` 内部调用与单测零破坏。
  3. 修改 `web/src/views/pipeline_run/components/PipelineRunStagesCard.vue` 改从 `@/utils/archiveImageRef` 导入。
  4. 执行静态依赖复扫，确认 `web/src/views/<domainA>` 导入 `views/<domainB>` 计数为 `0`，同时 `0` 循环依赖、`0` 反向导入、`0` `utils -> stores`。
  5. 检查命令：`cd web && corepack pnpm format && corepack pnpm lint && corepack pnpm typecheck && corepack pnpm test`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，起始基线 `develop` `c43be05b`（未执行 `git commit`）。
- 实际变更与偏差：无偏差，全部落在 `T03` 可写范围内：
  - 新增 `web/src/utils/archiveImageRef.ts`（下沉纯函数 `archiveImageRef`，零外部依赖）。
  - 新增 `web/src/utils/archiveImageRef.test.ts`（6 条轻量单测，覆盖小写 host、命名空间省略、`docker.io` / `Index.Docker.IO` 默认 `library/` 及已限定路径）。
  - 修改 `web/src/views/pipeline/archiveBindings.ts`：保留 `export { archiveImageRef } from '@/utils/archiveImageRef'` 同名重导出，现有 `views/pipeline/**` 消费与 `archiveBindings.test.ts`（12 条用例）零破坏。
  - 修改 `web/src/views/pipeline_run/components/PipelineRunStagesCard.vue`：改从 `@/utils/archiveImageRef` 导入 `archiveImageRef`。
- 检查结果：
  - `cd web && corepack pnpm format:fix && corepack pnpm format && corepack pnpm lint && corepack pnpm typecheck && corepack pnpm test`：全部通过（exit 0；Prettier 全绿，ESLint 0 error / 0 warning，vue-tsc 通过，Vitest `136 passed (136)` / `464 passed (464)`）。
  - `git diff --check web/src`：通过（exit 0）。
  - 静态依赖复扫（`web/src`，排除 `gen/` 与 `*.test.ts`）：跨视图导入 `0`、循环依赖 SCC `0`、反向分层导入 `0`、`utils -> stores` `0`、`reka-ui` 外泄（`components/ui/` 外）`0`。
- 风险与阻塞：无。
