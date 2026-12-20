# Task / 子任务 T02：frontend-route-ux-and-status-check

最后修改时间: 2026-12-13 18:38:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- 总意图与权威总计划：`docs/intent/20261213-custom-route-config-and-sync.md`、`docs/plan/20261213-custom-route-config-and-sync.md`（`T02`、`rev-1`）
- 交付与验收：完成自定义路由前端一体化表单、单条主路径与显式批量兜底、持久化待同步展示、外部修改强制覆盖确认、「路由状态检查」弹窗及轻量前端单测，覆盖 `A01`–`A06` 前端部分。
- 工作范围与直接依赖：
  - **可写范围**：严格限定在 `web/src/`（不含 `web/src/gen/`）及本任务文档 `Progress and submission` 章节。
  - **直接依赖**：等待 `T01` 验收通过并产出 `web/src/gen/proto/orbit/v1/route/`。
- 技术方案与检查：
  1. 更新 `web/src/api/route/route.ts`：移除 4 个独立证书 API，新增 `enable`、`disable`、`checkStatus` 方法，对齐最新 Proto 类型。
  2. 新建共享 `web/src/components/route/RouteFormDialog.vue`（创建/编辑统一表单，删除 `web/src/views/route/components/RouteCertificateDialog.vue` 及对应旧测试）：
     - 整合规则、启用状态开关、HTTP/HTTPS 证书方式（`http` / `letsencrypt_http` / `letsencrypt_dns` / `mkcert` / `manual`）、PEM 文件读取（`File.text()`）；
     - 从 `traefikRouteApi.getConfig` 读取 `http01_available` / `dns01_available` / `acme_challenge_hint` 控制 ACME 选项禁用态与提示；
     - 编辑已有 `manual` / `mkcert` 时保留原证书、展示静态摘要、改域名时给出明确警告/重签提示；
     - 底部提供「保存」与「保存并同步」双按钮（后者保存后直接拉起仅含本路由的 `RouteSyncDialog`）；表单校验错误贴字段展示，提交失败不关闭弹窗。
  3. 改造 `RoutePage.vue`：移除 `pendingEnabled` 内存草稿与 URL query 传递；展示期望启停与持久同步状态（`synced`/`pending`/`not_synced`）；行内操作补「同步」（单条 `scope="selected"`）、「编辑」、直接落库「启用/停用」；工具栏依次提供「状态检查」、「全部同步」、「创建路由」。
  4. 改造 `RouteDetail.vue`：移除内存草稿；展示同步状态、上次同步时间（`formatTime`）；HTTPS 卡片展示 `cert_summary`（覆盖域名、有效期至、过期/域名不匹配提示）并通过按钮打开 `RouteFormDialog`。
  5. 改造 `RouteSyncDialog.vue`：移除 `changes` prop；若预览存在 `external_file_changed`，在行内明确标注并提供「强制覆盖被外部修改的网关文件」显式复选框（默认不勾选），勾选后传 `force_overwrite: true`；支持失败后重新预览并勾选强制覆盖重试。
  6. 新建 `web/src/views/route/components/RouteStatusCheckDialog.vue`：视觉与布局对齐 `ServiceStatusCheckDialog.vue`，单次拉取 `checkStatus` 展示全项目路由与远端孤儿的期望/运行态比对，支持行内单条同步修复与底部同步全部异常项。
  7. 更新 `web/src/i18n/locales/{zh-CN,en-US}.ts` 双语文案，并遵循 `frontend-unit-testing` 补齐轻量纯逻辑/API 单测（不做重型整页或集成测试），在 `web/` 运行 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test`。

## Handoff and reception / 交接与接收

- 分配与授权：权威计划 `docs/plan/20261213-custom-route-config-and-sync.md`（`rev-1`），分配编号 `A-T02-1`，执行者 `前端开发（0SH11F0JR017V）`，授权依据频道 `0SH0SE6H002CP` `messageSeq: 7`。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`，基于 `T01` 已验收工作区快照（含 `web/src/gen/proto/orbit/v1/route/{route,traefik}.ts`）。
- 回报位置与渠道：本文件 `Progress and submission` 章节 + Conflua 频道 `0SH0SE6H002CP` 调 `message_publish` `@产品`。
- 接收记录：前端开发（0SH11F0JR017V）于 2026-12-13 18:37 接收任务 `A-T02-1`，确认频道任务 `T3` 已置为 `in_progress`，开始实施。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `A-T02-1` 全部前端改造与轻量单测，无阻塞。
- 交付：
  - `web/src/api/route/route.ts`：移除 `uploadCert` / `disableHTTPS` / `enableLetsEncrypt` / `enableMkcert`，新增 `enable`、`disable`、`checkStatus`，对齐最新 Proto 契约。
  - `web/src/components/route/routeForm.ts` & `web/src/components/route/RouteFormDialog.vue`：新建统一创建/编辑表单弹窗，整合基础规则、启用开关、HTTP/HTTPS 证书方式（`http` / `letsencrypt_http` / `letsencrypt_dns` / `mkcert` / `manual`）、`.pem` 文本读取（`File.text()`）、`traefikRouteApi.getConfig` ACME 能力控制与提示、改域名 `manual`/`mkcert` 提示、`mkcert` 域名未变时可选 `regenerate_cert`、`cert_summary` 摘要展示及「保存」/「保存并同步」双动作；删除 `web/src/views/route/components/RouteCertificateDialog.vue`。
  - `web/src/views/route/RoutePage.vue`：移除 `pendingEnabled`、`hasPendingRouteChanges`、`hasPendingCertificateChanges` 与 URL query 传递；新增持久化 `sync_status` 列（`synced` / `pending` / `not_synced`）、行内单条「同步」与直接落库「启用/停用」、工具栏「状态检查」/「全部同步」/「创建路由」。
  - `web/src/views/route/RouteDetail.vue`：移除内存草稿与旧 `RouteCertificateDialog`；启停直接落库刷新，基础信息展示 `sync_status` 与 `synced_at`（`formatTime`），HTTPS 卡片展示 `cert_summary`（覆盖域名 `dns_names`、到期时间 `not_after`、签发机构及过期/域名不匹配徽章）并复用 `RouteFormDialog`。
  - `web/src/components/route/RouteSyncDialog.vue`：移除 `changes` prop；预览项 `external_file_changed === true` 时在行内标出警告徽章并在表格下方提供默认不勾选的「强制覆盖外部修改的网关文件」复选框（传 `force_overwrite: true`）。
  - `web/src/views/route/components/routeStatusCheck.ts` & `web/src/views/route/components/RouteStatusCheckDialog.vue`：新建路由状态检查弹窗（对齐 `ServiceStatusCheckDialog` 与 960px 固定列宽布局），展示期望/实态规则与差异，支持行内单条同步与底部「重新检查」/「同步异常项」（含孤儿走 `scope="project"`，仅已知异常项走 `scope="selected"`）。
  - `web/src/i18n/locales/zh-CN.ts` & `web/src/i18n/locales/en-US.ts`：补全双语文案。
  - 单测：`web/src/api/route/route.test.ts`、`web/src/components/route/routeForm.test.ts`、`web/src/views/route/components/routeStatusCheck.test.ts`。
- 版本和证据：工作区 `d:/sourcecodes/mywork/pomelo-orbit`（严格限定 `web/src/` 与本任务文档）。
- 检查和验收（2026-12-13 在 `web/` 与仓库根目录实跑）：
  - `corepack pnpm lint:fix`：通过。
  - `corepack pnpm typecheck`：通过。
  - `corepack pnpm format`：通过。
  - `corepack pnpm test --reporter=default --silent=false --no-color`：54 个测试文件、244 条用例全部通过，无警告。
  - `git diff --check`：通过，无空白/换行问题。
- 风险与未完成项：本任务仅包含前端代码与轻量 Vitest 单测（使用 mock/纯函数边界），完整端到端交互与浏览器实机渲染需在合流后联调验证。
