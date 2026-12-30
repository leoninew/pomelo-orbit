# Task / 子任务 T03：frontend-first-class-registry

最后修改时间: 2026-12-30 12:04:00

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261230-artifact-registry-first-class.md`（`Accepted`）、`docs/plan/20261230-artifact-registry-first-class.md`（Rev 1，`Accepted`），对应频道任务 `T4`
- 交付目标与验收：完成 `A01`、`A02`、`A04`、`A05` 的前端 API 升级、制品仓库双凭据 UI、组件显式仓库绑定与跨项目制品选用交互、单测与 `docs/README.md` 更新
- 可写范围与前置依赖：
  - 前置依赖：`T01` 合流通过（依赖 `web/src/gen/proto/**` 与后端新接口契约）
  - 可写文件边界：`web/src/**`（不含 `web/src/gen/**`）、`docs/README.md`
  - **注意保留既有未提交改动**：`web/src/views/pipeline/components/PipelineImagePushCard.vue`（弹窗已移除阶段副标题且推送地址预览为只读 `<AppInput>`）及 `PipelineImagePushCard.test.ts` 为已完成改动，修改该文件时务必完整保留！
  - **禁止修改**：`internal/**`、`sql/**`、`proto/**`
- 实施步骤与检查入口：
  1. API 客户端升级：
     - `web/src/api/artifact_registry/artifactRegistry.ts`：切换至 `/api/artifact-registry`，新增 `listArtifacts(projectId, registryId, params)` 调用 `/api/artifact-registry/:registry_id/artifact`，更新单测。
     - `web/src/api/artifact/artifact.ts`：切换至 `/api/artifact`，支持可选 `scope?: 'project' | 'shared'`，更新单测。
     - `web/src/api/application/`：透传 `artifact_registry_id`、`artifact_id`。
  2. 制品仓库管理 UI（`web/src/views/artifact_registry/`）：
     - `ArtifactRegistryEditorDialog.vue` 与 `artifactRegistryForm.ts`：改为可选「推送凭据（CI 推送用）」与可选「拉取凭据（CD 拉取用）」两个 `type='registry'` 选择器，支持清空，附清晰提示。
     - `ArtifactRegistryPage.vue` 与 `ArtifactRegistryDetail.vue`：列表与详情展示推/拉凭据，详情页调用共享仓库制品接口（展示跨项目推送到该仓库的所有有权限制品）。
  3. 应用版本组件镜像来源一等交互（`web/src/views/application/`）：
     - `ComponentBasicDialog.vue`、新建版本/组件表单与 `componentForm.ts`：
       - 增加「制品仓库」选择（复用共享 `ArtifactRegistrySelect.vue` +「无（公共/外部镜像）」选项）。
       - 选择托管制品仓库后：提供「从仓库制品选择」（加载该仓库共享推送制品列表，选中后自动填充 `artifact_id` 与镜像地址，展示 tag / commit）与手动填写镜像路径两种方式，并校验镜像须匹配所选仓库前缀（支持用户输入相对镜像名自动补全仓库前缀，或粘贴完整匹配地址）。
       - 切换回公开镜像或修改镜像偏离选中制品时，自动清除 `artifact_id`。
     - `VersionComponentDetail.vue` 与 `VersionComponentsCard.vue`：清晰展示绑定的制品仓库（可点击跳转仓库详情）与制品血缘信息（`artifact_image_ref`、`artifact_source_commit_sha`、`artifact_local_image_sha256`）。
  4. `PipelineImagePushCard.vue`：在保留既有只读预览与移除副标题改动的基础上，区分/筛选具备 `push_credential_id` 的仓库（对无推送凭据的只读仓库给出明确禁选或提示）。
  5. `ArtifactPage.vue`：支持切换/筛选共享仓库制品视图，与项目视角清晰区分。
  6. 同步中英文 i18n（`zh-CN.ts`、`en-US.ts`），遵循 `AGENTS.md` 前端规范（共享组件、非代码文本不使用 `12px`、ID 列不截断），补充轻量单测，并更新 `docs/README.md` 核心模型表加入 `Artifact Registry` 与 `Artifact`。
  7. 运行：`cd web && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，基线 `c4e0f481`（在 `T01` 合流后与 `T02` 并行推进；严格隔离仅修改 `web/src/**`（不含 `web/src/gen/**`）与 `docs/README.md`，完整保留既有 `PipelineImagePushCard.vue` 移除副标题及只读 `<AppInput id="archive-preview" />` 改动）
- 实际变更与偏差：
  - API 与共享工具：`web/src/api/artifact_registry/artifactRegistry.ts`（切换至 `/api/artifact-registry` 并新增 `listArtifacts` 调用 `/:registry_id/artifact`）、`web/src/api/artifact/artifact.ts`（切换至 `/api/artifact`，支持 `scope=project|shared`）、新增 `web/src/utils/artifactRegistry.ts`（Host 归一化、前缀拼装与镜像匹配校验）及对应单测。
  - 制品仓库 UI：`artifactRegistryForm.ts`、`ArtifactRegistryEditorDialog.vue` 拆分为可选「推送凭据（CI）」与可选「拉取凭据（CD）」并支持显式传 `""` 清空；`ArtifactRegistryPage.vue`、`ArtifactRegistryDetail.vue` 展示推/拉双凭据，详情页改用 `/api/artifact-registry/:registry_id/artifact` 展示跨项目共享已推送制品（对跨项目记录标注徽章并避免错误拼装同项目链接）。
  - 组件镜像一等绑定 UI：`componentForm.ts`、`ComponentBasicDialog.vue` 新增「制品仓库」选择（复用 `ArtifactRegistrySelect`，支持清空回退公开/外部镜像），选择托管仓库后支持从共享推送制品下拉选用（自动回填 `artifact_id` 与镜像地址，展示 tag/commit）或填写相对/完整路径并校验前缀匹配，编辑偏离或切换仓库自动清空 `artifact_id`；`VersionComponentDetail.vue`、`VersionComponentsCard.vue`、`ApplicationNodeDetails.vue` 展示归属制品仓库链接与制品血缘（`artifact_image_ref`、`artifact_source_commit_sha`、`artifact_local_image_sha256`）。
  - CI 推送与制品页：`PipelineImagePushCard.vue` 在保留既有未提交改动的基础上禁用并提示无 `push_credential_id` 的只读仓库，且保存时拦截无推送凭据仓库；`ArtifactPage.vue` & `artifactFilter.ts` 新增 `scope` 分段切换（当前项目 / 共享仓库）；`ArtifactDetail.vue` 支持 `?scope=shared` 拉取跨项目共享制品。
  - 国际化与文档：同步更新 `zh-CN.ts` 与 `en-US.ts`；更新 `docs/README.md` 核心模型表，补齐 `Artifact Registry` 与 `Artifact` 一级对象职责说明。
- 检查结果：
  - `cd web && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test`：全部通过（ESLint 0 error、`vue-tsc --noEmit` 0 error、`vitest run --passWithNoTests` 134 passed / 455 tests passed）。
  - `rg -n "/api/ci/artifact|\.credential_id|\.credential_name" web/src --glob "!web/src/gen/**"`：0 残留。
  - `git diff --check web/src docs/README.md`：通过。
- 风险与阻塞：无
