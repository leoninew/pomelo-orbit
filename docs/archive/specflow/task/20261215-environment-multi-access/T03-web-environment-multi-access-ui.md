# Task / 子任务 T03：web-environment-multi-access-ui

最后修改时间: 2026-12-15 17:23:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- 总意图与权威总计划：`docs/intent/20261215-environment-multi-access.md`、`docs/plan/20261215-environment-multi-access.md`（`T03`，`rev-1`）。
- 交付与验收：基于 `T02` 生成的 TS Proto 与后端 API，完成前端项目环境页多接入方式管理、项目初始化向导适配、终端抽屉与轻量单测；覆盖 `A05` 与 `A07` 前端部分。
- 工作范围与直接依赖：
  - **直接前置任务**：`T02`（已审查接受，`web/src/gen/proto/` 已生成；与 `T04` 写入完全隔离可并行）。
  - **可写文件**：
    - `web/src/api/project/{environment,initialization}.ts`
    - `web/src/components/environment/**`
    - `web/src/views/environment/**`
    - `web/src/views/project/ProjectInitializationPage.vue`
    - `web/src/composables/useDeploymentDirectory.ts`
    - `web/src/locales/**`
    - 相关 `web/src/**/*.test.ts`（如有其它页面引用 `EnvironmentResp` 字段则按 `typecheck` 一并适配）
  - **禁止修改**：`web/src/gen/**`、后端 Go 代码、`sql/**`、`proto/**`、`scripts/**`、`docs/**`。
- 技术方案与检查：
  1. **API 客户端（`web/src/api/project/environment.ts`）**：对接 `GET/PUT /api/environment` 与 `POST/PUT/DELETE /api/environment/access`、`activate`、`ssh-command`、`probe` 及终端 ticket 端点。
  2. **环境本体与多接入 UI（`EnvironmentPage.vue` + `components/environment/`）**：
     - 顶部展示标题、当前控制面节点标识（`current_node_id`）及操作按钮（「新增接入方式」、「终端」——无当前节点启用接入时禁用并提示原因）；
     - 卡片 1（环境本体）：展示 `platform`、`workspace_root`、`gateway` 链接，点击编辑弹窗仅修改 `platform` 与 `workspace_root`；
     - 卡片 2（接入方式列表）：展示全部已配置接入（完整展示 ID 不截断、名称、类型 `local`/`ssh`、本机归属节点或 SSH `user@host:port`、当前节点启用徽章、Probe 状态与时间使用 `web/src/utils/time.ts`、主机指纹与策略、共用目标警告）；每条行内提供：
       - 「在此节点启用」（存量未绑定 `local` 文案为「绑定当前节点并启用」；他机 `local` 禁用并给出清晰原因说明）；
       - 「探测」（仅允许本机归属节点探测 `local`，SSH 可直接探测）；
       - 「初始化命令」（SSH 接入）；
       - 「编辑」/「删除」（带二次确认）。
     - 弹窗组件拆分清晰：环境本体编辑弹窗、接入方式新增/编辑弹窗（含完整表单本地校验反馈与错误聚焦），不散落底层 Reka primitives；代码/命令/终端外不使用 12px 字号。
  3. **初始化向导与下游页面适配**：更新 `ProjectInitializationPage.vue`、`useDeploymentDirectory.ts`、`EnvironmentTerminalDrawer.vue`（基于当前启用接入传入 `targetType`/`host`/`username`/`accessId`/`revision` 作为 key），补齐中英双语文案。
  4. **轻量前端单测**：遵循全局 `frontend-unit-testing` 规范，覆盖表单校验、多接入状态展示/启用按钮守卫（含他机 `local` 禁用与未绑定 `local` 认领）与 API 映射。
  5. **检查入口**：在 `web/` 运行 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test`。
  6. **风险**：核查所有引用旧 `EnvironmentResp.target_type` / `local` / `ssh` 顶层字段的前端文件（如 `useDeploymentDirectory.ts`、`ServiceCopy` 等），确保 `typecheck` 零遗漏。

## Handoff and reception / 交接与接收

- 分配与授权：登记于 `docs/plan/20261215-environment-multi-access.md` 与频道任务 `T3`（`0SHMCTC5W0325`），分配编号 `A-T03-1`，执行者 `前端开发（0SHMWWMSM02DG）`，授权依据 Conflua 频道 `0SHM41RT800EW` `messageSeq: 11`。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`，前置 `T02`（`A-T02-1`）已在当前共享工作区审查验收（最新 TS Proto 已生成至 `web/src/gen/proto/orbit/v1/{environment,project_initialization}/`）。
- 回报位置与渠道：执行者在本任务文档 `Progress and submission` 写入接收、进展与证据，并在 Conflua 频道 `0SHM41RT800EW` 定向回报主责 `架构（0SHM44VBC0333）`。
- 接收记录：2026-12-15 16:41，执行者 `前端开发（0SHMWWMSM02DG）` 已接收 `A-T03-1`（频道 `0SHM41RT800EW` `messageSeq: 16`，授权 `messageSeq: 11`），基线承接 `T02` 已生成 TS Proto，状态已更新为 `in_progress`。

## Progress and submission / 进展与交付

- 进展与阻塞：实施与自验完成，提交主责验收（当前无阻塞）。
- 交付：
  1. **API 客户端（`web/src/api/project/environment.ts` + `web/src/api/project/environment.test.ts`）**：完整对接后端单数路由：`GET/PUT /api/environment`、`POST /api/environment/access`、`PUT/DELETE /api/environment/access/:access_id`、`POST /api/environment/access/:access_id/{activate,ssh-command,probe}` 及 `/api/environment/terminal/ticket`；`probeAccess` 沿用 `remoteRequestConfig`。
  2. **表单模型、校验与多接入 UI 组件（`web/src/components/environment/`）**：
     - `environmentForm.ts`：拆分环境本体编辑表单（`EnvironmentBaseForm`）、接入方式新增/编辑表单（`EnvironmentAccessForm`，含名称 1–100 字符、防重名、SSH 字段校验与本地/SSH 请求构造）、初始化向导表单（`EnvironmentForm` 透明输出 `platform`/`workspace_root`/`access_name`/`ssh`）及多节点守卫助手（`findActiveEnvironmentAccess`、`canCreateLocalAccess`、`accessActivationDisabledReason`、`canProbeEnvironmentAccess`、`accessProbeDisabledReason`）；
     - `EnvironmentBaseDialog.vue`：环境本体编辑弹窗，仅修改 `platform` 与 `workspace_root`，含内联字段校验与错误自动聚焦；
     - `EnvironmentAccessDialog.vue`：接入方式新增/编辑弹窗，支持 `ssh`/`local` 创建（已有 `local` 或平台不匹配时禁用并提示）、创建后立即启用勾选、编辑存量未绑定 `local` 时支持勾选绑定当前节点，含完整内联字段校验、重复名称提示与错误自动聚焦；
     - `EnvironmentAccessTable.vue`：基于 `.app-data-table` 与共享组件渲染多接入列表，ID 列完整展示不截断，呈现名称、类型、本机归属节点或 SSH `user@host:port`、当前节点启用徽章、待绑定节点与共用目标警告徽章、主机指纹与身份策略、Probe 状态/诊断与时间（`web/src/utils/time.ts`）；行内提供「在此节点启用 / 绑定当前节点并启用」（他机 `local` 或平台不匹配时禁用并提示原因）、「探测」（`local` 仅限归属当前节点探测）、「初始化命令」（SSH）、「编辑」、「删除」。
     - `EnvironmentTargetFields.vue`：更新 `EnvironmentLocalDisplayResp` 类型引用。
  3. **页面、终端与下游适配**：
     - `web/src/views/environment/EnvironmentPage.vue`：顶部展示标题、当前控制面节点标识（`current_node_id`）、「新增接入方式」与「终端」（当前节点无启用接入时禁用并提示原因）；页面拆分为「环境本体」卡片与「接入方式」卡片，集成新增/编辑/删除确认弹窗、逐条探测、逐条 SSH 初始化命令弹窗及终端抽屉；
     - `web/src/views/environment/components/EnvironmentTerminalDrawer.vue`：增加 `accessName` 展示，抽屉 `key` 包含 `projectId:environmentId:accessId:targetRevision:accessRevision`，目标或启用接入变化时自动关闭会话；
     - `web/src/views/project/ProjectInitializationPage.vue`：保持三步向导体验，透明适配 `ProjectInitializationEnvironmentReq`、新 `local_display` 及按当前启用接入读取 `last_probe_*` 与 `target_may_be_shared`；
     - `web/src/composables/useDeploymentDirectory.ts`：适配 `EnvironmentResp.workspace_root` 与 `EnvironmentResp.platform`；
     - `web/src/i18n/locales/{zh-CN,en-US}.ts`：补齐全部中英双语文案。
  4. **轻量前端单测**：
     - 新增：`web/src/api/project/environment.test.ts`、`web/src/components/environment/EnvironmentAccessTable.test.ts`、`web/src/components/environment/EnvironmentAccessDialog.test.ts`；
     - 更新：`web/src/components/environment/environmentForm.test.ts`、`web/src/composables/useDeploymentDirectory.test.ts`、`web/src/router/projectReadiness.test.ts`。
- 版本和证据：
  - 严格限定在 `T03` 可写范围（`web/src/` 非生成源码与本任务文档），未修改 `web/src/gen/**`、已存在的 2 个无关暂存前端文件（`ComboboxSelect.vue`、`fieldControls.test.ts`）、后端 Go/`proto/`/`sql/`/`scripts/` 及其他 `docs/`。
  - 样式与组件核查：`rg -n "text-xs|reka-ui|12px" web/src/components/environment web/src/views/environment` 结果为空（未散落底层 Reka primitives，代码/命令/终端外无 12px 字号）。
- 检查和验收：
  - `cd web && corepack pnpm lint:fix`：PASS（exit 0）。
  - `cd web && corepack pnpm format`：PASS（All matched files use Prettier code style!）。
  - `cd web && corepack pnpm typecheck`：PASS（`vue-tsc --noEmit` exit 0）。
  - `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：PASS（62 test files passed, 259 tests passed，零 Vue/Vitest 警告）。
  - `git diff --check`：PASS（exit 0）。
- 风险与未完成项：
  - 2026-12-15 17:23 补充对齐：按用户针对 UI 语言一致性的反馈，对照 `docs/frontend-design.md` 与原 `EnvironmentPage.vue` 重构 `EnvironmentPage.vue`、`EnvironmentAccessTable.vue`、`EnvironmentAccessDialog.vue`、`EnvironmentBaseDialog.vue`、中英双语文案与 `EnvironmentAccessTable.test.ts`（恢复纯 `DetailPageHeader` 顶栏与页面级 `生成初始化命令`/`终端` 按钮、恢复「基本信息」与「部署就绪」卡片、「接入方式」卡片 `#actions` `+ 添加` 与单行 52px `.app-data-table`、`<AppTableTime />`、无底色 `<AppBadge variant="status">` 及 `AppActionMenu`），已复跑 `lint`/`format`/`typecheck`/`vitest`（62 文件 / 259 用例，0 警告）全绿。
