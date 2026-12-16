# Task / 子任务 T04：集成复核、全量质量验证与验证报告

最后修改时间: 2026-12-16 13:10:00

## Review status / 审查状态

Accepted（由主责统筹，待 `T02`、`T03` 均验收后执行）

## Parent and scope / 父任务与范围

- 总意图与权威总计划：
  - 总意图：[docs/intent/20261216-local-image-artifacts.md](../../intent/20261216-local-image-artifacts.md)
  - 权威总计划：[docs/plan/20261216-local-image-artifacts.md](../../plan/20261216-local-image-artifacts.md)（任务 ID：`T04`，方案修订：`r1`）
- 交付与验收：基于真实 `git diff` 完成全链路跨端复核，独立运行项目全部质量与测试门禁，产出 [docs/verification/20261216-local-image-artifacts.md](../../verification/20261216-local-image-artifacts.md)，并向频道用户汇报交付结果与待确认项；覆盖 `A01`–`A05`。
- 工作范围与直接依赖：
  - **直接前置**：`T02`、`T03`（均 `accepted`）。
  - **可写文件**：
    - `docs/verification/20261216-local-image-artifacts.md`（新建）
    - `docs/plan/20261216-local-image-artifacts.md`（更新状态与审查结论）
    - 必要的跨端胶水修补（如有）
    - 本文档的「Progress and submission / 进展与交付」章节
- 技术方案与检查：
  1. 审查最终 `git status` 与 `git diff`，确认无遗留旧逻辑、无 `000001`–`000067` 历史迁移改动、无兼容层/隐式兜底、前后端三态展示与 `storage_type` 契约完全一致。
  2. 独立执行全量门禁：
     - `task check`
     - `task test`
     - `go test -count=1 ./cmd/... ./internal/... ./sql`
     - `cd web && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test`
     - `git diff --check`
  3. 生成并填写 `docs/verification/20261216-local-image-artifacts.md`，如实记录逐项验收证据（`A01`–`A05`）与未在实时外部环境运行的范围（如真实 MySQL/PostgreSQL/Docker 守护进程）。
  4. 在频道 `0SHXCV9H8036B` 向 `用户（0SHXCVD7000CA）` 汇报结果、建议的 commit message（不擅自提交/推送）以及本轮新增的临时成员会话清单，征询去留。

## Handoff and reception / 交接与接收

- 分配与授权：主责 `产品（0SHXCXVQM00W5）` 自领执行，分配编号 `T04-r1-20261216-1307`，频道任务 `0SHXK38AC01N1`，依据频道 `0SHXCV9H8036B` `seq: 5`。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit-1216`，分支 `conflua/1216`（基线 `a6497946` + 已验收的 `T01`、`T02`、`T03` 全部工作区改动）。
- 回报位置与渠道：更新验证报告并在频道 `0SHXCV9H8036B` `@用户（0SHXCVD7000CA）` 汇报。
- 接收记录：`2026-12-16 13:07` / `产品（0SHXCXVQM00W5）` / `T04-r1-20261216-1307` / 已核对 `T02`、`T03` 真实 diff 与定向测试全部验收。

## Progress and submission / 进展与交付

- 进展与阻塞：`2026-12-16 13:07`–`13:10` 完成跨端一致性复查（确认 `ArtifactRegistryDetail.vue` 仍按 `artifact_registry_id` 隔离、无旧文案或 `docker_image` 运行输出逻辑残留），独立执行全量质量门禁并全部通过，无阻塞。
- 交付：`2026-12-16 13:10` / `T04-r1-20261216-1307` / 产出 [docs/verification/20261216-local-image-artifacts.md](../../verification/20261216-local-image-artifacts.md)，更新权威总计划与本任务文档；无范围偏差。
- 版本和证据：工作区 `d:/sourcecodes/mywork/pomelo-orbit-1216`（分支 `conflua/1216`，基线 `a6497946`，非生成修改 33 个文件 `+555/-210`，另含 19 个 SQLC/Proto 生成文件与 9 个新增代码/迁移文件及 SpecFlow 文档），待用户确认提交。
- 检查和验收：`task check`（exit 0，`golangci-lint` 0 issues）、`task test`（exit 0，前端 66 files / 279 tests + Go unit 全过）、`go test -count=1 ./cmd/... ./internal/... ./sql`（exit 0，35s 全过）、`cd web && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test`（exit 0）、`git diff --check`（exit 0）。未运行项（真实 MySQL/PostgreSQL、真实 Docker/SSH 环境、浏览器手工联调）已在验证报告如实标注。
- 风险与未完成项：无阻塞项；等待用户确认是否提交、归档 SpecFlow 文档以及处理本轮新增的临时成员会话。
