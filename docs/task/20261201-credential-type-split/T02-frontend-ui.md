# Task / 子任务 T02：frontend-ui

最后修改时间: 2026-12-01 23:25:30

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- 总意图与权威总计划：[意图](../../intent/20261201-credential-type-split.md)、[总计划](../../plan/20261201-credential-type-split.md)，任务 `T02`，方案修订 `1`。
- 交付与验收：完成前端凭据 API、表单校验、凭据列表/详情/导入、代码仓库凭据选择器、制品仓库推送凭据选择器改造及轻量单测（覆盖 A03）。
- 工作范围与直接依赖：
  - 可写范围：`web/src/api/credential/credential.ts`、`web/src/views/credential/*`、`web/src/components/repository/RepositoryCredentialSelect.vue`、`web/src/views/artifact_registry/ArtifactRegistryPage.vue` 及对应前端轻量单测。
  - 禁止修改：`web/src/gen/` 生成文件、后端 Go/SQL/Proto 文件。
  - 直接前置：`T01` accepted（生成的 `web/src/gen/proto/orbit/v1/credential/credential.ts` 就绪）。
- 技术方案与检查：
  - `credentialApi.list` 查询参数由 `usage` 改为 `type?: 'git' | 'registry'`。
  - `credentialForm.ts` 改为以 `type`（`git` / `registry`）和 `subtype`（`github_token` / `gitee_token` / `gitea_token` / `git_ssh`；`registry` 为 `""`）为核心，移除 `usage` 反查表。
  - 列表/详情展示「类型」和「子类」（`registry` 展示 `-`）；创建/导入选 `git` 展示必填「子类」，选 `registry` 隐藏子类框并提示 `格式：用户名:密码或令牌`；编辑页只读展示类型（与 `git` 子类）。
  - `RepositoryCredentialSelect.vue` 改传 `type: 'git'` 并展示可读子类标签；`ArtifactRegistryPage.vue` 改传 `type: 'registry'` 并更新空凭据提示文案。
  - 局部检查：`web/` 下 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test`。

## Handoff and reception / 交接与接收

- 分配与授权：总计划登记 `T02-r1-20261201-2229`，执行者 `高级开发2（0SD73E72M03MX）`，授权依据频道 `0SD6XX17003XK` 消息 `seq: 7`。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`，基线为 `T01` accepted 共享工作区（TS Proto `web/src/gen/proto/orbit/v1/credential/credential.ts` 已就绪）。
- 回报位置与渠道：Conflua 频道 `0SD6XX17003XK` 定向回报 `架构（0SD6XYT6R002F）`，交付摘要写入本文「进展与交付」。
- 接收记录：
  - `T02-r1-20261201-2229`：已于 `2026-12-01 22:31` 由 `高级开发2（0SD73E72M03MX）` 接收（依据频道 `0SD6XX17003XK` 消息 `seq: 15` 引用 `seq: 7`），核对工作区 `d:/sourcecodes/mywork/pomelo-orbit` 及 `web/src/gen/proto/orbit/v1/credential/credential.ts`（已含 `subtype`）后开始实施。
  - `T02-r2-20261201-2238`：已于 `2026-12-01 22:39` 由 `高级开发2（0SD73E72M03MX）` 接收增量调整（方案修订 `2`，依据频道 `0SD6XX17003XK` 消息 `seq: 20` 引用 `seq: 19`），范围为 `web/src/views/credential/CredentialDetail.vue`。
  - `T02-r3-20261201-2243`：已于 `2026-12-01 22:44` 由 `高级开发2（0SD73E72M03MX）` 接收文案调整（方案修订 `3`，依据频道 `0SD6XX17003XK` 消息 `seq: 23` 引用 `seq: 22`），范围为 `web/src/views/credential/credentialForm.ts` 与 `web/src/views/credential/credentialForm.test.ts`。
  - `T02-r4-20261201-2251`：已于 `2026-12-01 22:52` 由 `高级开发2（0SD73E72M03MX）` 接收增量任务（方案修订 `4`，依据频道 `0SD6XX17003XK` 消息 `seq: 28` 引用 `seq: 27`），范围为制品仓库详情路由/导航、列表跳转、详情页与复用编辑弹窗抽出。
  - `T02-r5-20261201-2322`：已于 `2026-12-01 23:24` 由 `高级开发2（0SD73E72M03MX）` 接收测试精简任务（方案修订 `5`，依据频道 `0SD6XX17003XK` 消息 `seq: 37` 引用 `seq: 36`），范围为 `web/src/views/credential/credentialForm.test.ts`、`web/src/views/artifact_registry/artifactRegistryForm.test.ts`、`web/src/views/pipeline/archiveBindings.test.ts`。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `T02-r1` 至 `T02-r5` 全部前端代码改造、测试精简与复验，无阻塞，等待 `@架构` 审查。
- 交付：
  - `web/src/api/credential/credential.ts`：`credentialApi.list` 查询参数改为 `type?: 'git' | 'registry'`，移除 `usage`。
  - `web/src/views/credential/credentialForm.ts`：移除 `credentialUsageLabels`、`CredentialUsage`、`usage` 反查表与 `registry_token`；改为以两级字段 `type`（`git` / `registry`）和 `subtype`（`github_token` / `gitee_token` / `gitea_token` / `git_ssh`；`registry` 为 `""`）为核心，提供 `credentialTypeLabel`、`credentialSubtypeLabel`、`defaultCredentialSubtype`、`normalizeCredentialSubtype`、`credentialSubtypeError`、`credentialDataPlaceholder`、`credentialDataError` 与统一表单校验 `validateCredentialForm`；**`r3` 文案调整**：`credentialTypeLabels.git` 展示文案由 `'Git 仓库'` 改为 `'代码仓库'`（与 `registry: '容器仓库'` 对应）。
  - `web/src/views/credential/CredentialPage.vue`：列表筛选按「类型」（全部类型 / 代码仓库 / 容器仓库）；表格与详情展示「类型」和「子类」（`registry` 显示 `-`）；创建与导入弹窗统一结构（选 `git` 展示必填「子类」下拉，选 `registry` 隐藏子类下拉框并提示 `格式：用户名:密码或令牌`）；编辑弹窗只读展示类型（与 `git` 子类）；创建与导入显式提交 `{ type, subtype }`。
  - `web/src/views/credential/CredentialDetail.vue`：详情与编辑弹窗展示「类型」与「子类」（`registry` 详情子类显示 `-`，编辑弹窗不展示置灰子类输入框并展示格式提示）；**`r2` 增量**：详情中「凭据内容」恢复使用 `web/src/components/ui/SensitiveValue.vue`（`<SensitiveValue :value="credential.data" label="凭据内容" />`），默认遮罩显示，点击眼睛按钮切换原值。
  - `web/src/components/repository/RepositoryCredentialSelect.vue`：改传 `type: 'git'`，`description` 使用 `credentialSubtypeLabel(item.type, item.subtype)` 展示可读子类标签。
  - `web/src/router/index.ts` 与 `web/src/navigation.ts`（**`r4` 增量**）：新增 `/artifact-registry/:id`（`ArtifactRegistryDetail`，`props: true`，`meta: { title: '制品仓库详情', menuKey: 'artifact-registries' }`）；`getNavigationScope` 补充 `path.startsWith('/artifact-registry/')` 返回 `'pipeline'`。
  - `web/src/views/artifact_registry/ArtifactRegistryEditorDialog.vue`、`ArtifactRegistryPage.vue`、`ArtifactRegistryDetail.vue`（**`r1` + `r4` 增量**）：抽出共用 `ArtifactRegistryEditorDialog.vue`（按 `type: 'registry'` 拉取凭据，空凭据提示 `尚无容器仓库类型凭据`）；列表页名称列改为 `<router-link :to="`/artifact-registry/${registry.id}`">`，移除列表详情弹窗，创建后跳转 `/artifact-registry/${created.id}`，行内「编辑」继续复用弹窗；新增 `ArtifactRegistryDetail.vue`（顶部 `DetailPageHeader` + 删除/返回，`DetailInfoCard` 完整展示 ID、名称、Registry 主机、默认命名空间、可跳转至 `/repository-credential/${registry.credential_id}` 的推送凭据，编辑复用 `ArtifactRegistryEditorDialog`，删除后跳回 `/artifact-registry`）。
  - 轻量单测（**`r5` 精简**，仅保留正向核心逻辑，删除全部反向断言）：
    - `web/src/views/credential/credentialForm.test.ts`（5 个正向用例）：保留两级选项、默认值/归一化、标签文案、placeholder 与合法 subtype/data/表单校验通过断言，删除非法 subtype、非法格式、空内容及 `valid: false` 反向断言。
    - `web/src/views/artifact_registry/artifactRegistryForm.test.ts`（3 个正向用例）：保留合法主机/端口/命名空间与清空命名空间正向断言，删除裸主机名、缺失必填、非法 URL/tag 及超范围端口反向用例。
    - `web/src/views/pipeline/archiveBindings.test.ts`（2 个正向用例）：保留镜像归档更新与清空正向断言，删除带 tag 镜像名报错反向用例。
    - `web/src/api/credential/credential.test.ts` 与 `web/src/navigation.test.ts`（正向契约/纯函数断言，未新增任何 UI/组件挂载测试）。
- 版本和证据：
  - 基于 `T01` accepted 共享工作区（未修改 `web/src/gen/`、后端 Go/SQL/Proto 文件及其他文档）。
  - `r5` 复验检查命令（在 `web/` 执行）：
    - `corepack pnpm lint:fix`：通过（exit 0）。
    - `corepack pnpm format`：通过（All matched files use Prettier code style!）。
    - `corepack pnpm typecheck`：通过（exit 0）。
    - `corepack pnpm test --reporter=default --silent=false --no-color`：49 个测试文件、211 个用例全部通过，无警告。
- 检查和验收：待 `@架构` 审查验收。
- 风险与未完成项：组件级（`CredentialPage.vue`、`CredentialDetail.vue`、`RepositoryCredentialSelect.vue`、`ArtifactRegistryPage.vue`）按项目前端测试边界未做整页挂载集成测试，已通过 `vue-tsc`、`eslint`、`prettier` 及表单/API 轻量单测验证；待 `T04` 统一质量门禁复验。
