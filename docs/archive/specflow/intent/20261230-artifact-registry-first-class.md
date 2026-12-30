# Intent / 意图：制品仓库（Artifact Registry）一级公民架构升级

最后修改时间: 2026-12-30 12:03:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

### 现状与结构性断点

基于基线 `c4e0f481` 全仓核查，`artifact_registry` 因后期引入，目前仅作为 CI 推送附属功能存在，在模型、执行与交互层存在五处结构性割裂：

1. **拉取侧完全无鉴权**：CI 推送已具备本机与 SSH（Linux/Windows）临时隔离 `docker --config` 登录与清理机制（`internal/infrastructure/runner/pipeline/docker.go`、`internal/infrastructure/runner/ssh/pipeline.go`）；但 CD 部署、重启、网关部署（`deployment_execution.go` → `docker/lifecycle.go`）及 CI 阶段拉取均无任何 Registry 鉴权上下文，跨环境拉取私有镜像直接失败（如 `unauthorized: reqPackageAccess`）。
2. **组件镜像仍是裸字符串且存在血缘脏数据**：`version_component` 仅有自由文本 `image` 与反范式 `artifact_*` 快照列，既没有 `artifact_registry_id` 外键，也没有引用保护。`ForkVersion` 复制旧 `artifact_*` 后，`UpdateVersionComponentBasic` 仅改 `image` 不清理旧 `artifact_*`，导致组件 `image` 与 `artifact` 血缘错位。
3. **跨项目制品选用缺失**：CI 在项目 A 推送到共享制品仓库（`storage_type='registry'`）的制品，在项目 B 的应用版本组件中既无法浏览也无法直接选用，只能手工拼接镜像字符串，丢失仓库绑定与制品血缘。
4. **旧方案存在补丁倾向**：原未实施草案 `docs/intent/20261215-cd-registry-pull-auth.md`（现已归档至 `docs/archive/specflow/intent/20261215-cd-registry-pull-auth.md`）将拉取凭据挂在每个 `environment` 下并依赖按 `host` 隐式猜测，导致每新增或切换项目环境必须重复绑定凭据，且同 `host` 多仓库有歧义。
5. **平台定位与信息架构错位**：制品仓库与制品 API 挂在 `/api/ci/artifact-registry` 与 `/api/ci/artifact`（区别于 `/api/repository`、`/api/repository-credential`），`docs/README.md` 核心模型亦未将其列为一等对象。

### 目标与原则

- **目标**：将 **Artifact Registry** 升级为横跨 CI 与 CD 的平台级一级公民，建立「制品仓库本体 → 显式组件/制品绑定 → 统一临时隔离 Docker Auth 底座 → 全链路（CI 推 / CD 署 / 重启 / 网关）消费」的单一事实源架构，彻底取代补丁式环境重复绑定与隐式字符串猜测。
- **原则**：
  - 直接实现目标设计，不保留新旧双轨兼容层、路由别名或运行时隐式按 `host` 兜底猜测。
  - 不修改已执行的历史数据库迁移，仅新增三库（SQLite / MySQL / PostgreSQL）正向迁移。
  - 明文凭据绝不进入命令行参数、部署记录（`command_text` / `options_json`）、日志或宿主机全局 `~/.docker/config.json`。

## Scope / 范围

### 本轮范围（Phase 1：制品仓库一等化与 CD 全链路闭环）

1. **Artifact Registry 本体模型与路由升级**：
   - 凭据拆分为可空 `push_credential_id`（CI 推送用）与可空 `pull_credential_id`（CD/CI 拉取用），均外键引用全局共享 `repository_credential(id)`（`type='registry'`，`ON DELETE RESTRICT`）。既有数据正向回填两列为原 `credential_id` 后移除旧列。
   - 规范化 `host`（小写）与镜像前缀校验（`model.ValidateImageMatchesRegistry`）；删除制品仓库时统一受 `pipeline_stage_registry` 与 `version_component.artifact_registry_id` 外键保护（409 Conflict）。
   - HTTP 路由一次性升级为中性路径 `/api/artifact-registry`（含 `/api/artifact-registry/:registry_id/artifact`）与 `/api/artifact`（不留 `/api/ci/*` 别名）；更新 `docs/README.md` 核心模型。
2. **VersionComponent 显式绑定与血缘修正**：
   - 为 `version_component` 新增可空外键 `artifact_registry_id`（`ON DELETE RESTRICT`）及索引，并在查询中通过 `LEFT JOIN artifact_registry` 补全 `artifact_registry_name`/`host`/`namespace`；透传至 `EffectiveServiceComponent` 与 `EffectiveServicePlanHash`。
   - 正向迁移：仅对 `artifact_id` 指向 `storage_type='registry'`、对应 `artifact_registry_id` 非空且 `ra.image_ref = version_component.image` 的历史组件回填 `artifact_registry_id`；其余手工镜像保持 `NULL`。
   - 组件支持两种清晰状态：
     - 公开/外部镜像：`artifact_registry_id = NULL`，自由填写 `image`。
     - 托管制品仓库镜像：`artifact_registry_id = <id>`，后端强校验 `image` 前缀匹配所选仓库的 `host[/namespace]`；支持传入 `artifact_id` 直接绑定可访问的制品并同步回填 `image`、`artifact_registry_id` 与 `artifact_*` 快照。
   - 修复脏血缘：编辑组件基础信息更改 `image` 或 `artifact_registry_id` 且偏离原 `artifact_image_ref` 时，自动清空旧 `artifact_id` 与 `artifact_*`；`ForkVersionForBuild` 自动写入 `artifact_registry_id`；跨项目复制（`planDefinitionVersions`）清空 `ArtifactId`/`Artifact` 但保留全局共享的 `ArtifactRegistryId`。
3. **跨项目共享制品选用**：
   - 保留 `registry_artifact.project_id` 为产出项目审计字段；新增共享仓库制品查询（`GET /api/artifact-registry/:registry_id/artifact` 及 `GET /api/artifact?scope=shared` / MCP `orbit_list_artifacts` `scope`），按 `project_member` 成员权限跨项目返回 `storage_type='registry'` 制品；`storage_type='local'` 仍严格限定在原项目内。
4. **统一 Docker Registry Auth 执行底座与 CD 鉴权部署**：
   - 抽离临时 `docker --config <dir>` + `FileStoreConfig` + `docker login --password-stdin` + `context.WithoutCancel` 全路径清理为共享底座 `internal/infrastructure/runner/dockerauth`，供 CI 推送与 CD 拉取复用。
   - 在 `Deployment` 受理期（覆盖 `deploy`、`restart` 与 `gateway`）收集组件显式绑定的 `artifact_registry_id`，Fail-Fast 校验仓库存在、凭据有效且同次部署不存在“同 `host` 不同 `credential_id`”冲突，冻结非敏感 `registry_auth_targets` 到 `deployment.options_json`。
   - 在 `ExecutionService.executeUp` 解密冻结凭据，通过本机/SSH（Linux & Windows）Runner 执行 `docker --config <dir> compose ... up -d --remove-orphans --pull <policy>` 并在全路径彻底清理临时配置目录。
5. **前端与 MCP 一等体验**：
   - `ArtifactRegistryEditorDialog` / `ArtifactRegistryPage` / `ArtifactRegistryDetail` 完整支持推/拉双凭据与跨项目共享制品列表。
   - `ComponentBasicDialog` / `VersionComponentDetail` / `VersionComponentsCard` / 创建版本与创建组件表单支持选择托管制品仓库、直接选用该仓库已推送制品或填写相对镜像路径，并展示归属仓库与血缘。
   - `PipelineImagePushCard` 清晰标识/过滤仅含推送凭据的仓库（保留既有 seq 14 弹窗样式调整）。
   - MCP 工具同步支持 `push_credential_id`、`pull_credential_id`、`artifact_registry_id`、`artifact_id` 与 `scope`。

### 非目标（Phase 2 延后）

- CI 阶段运行镜像及 `Dockerfile FROM` 私有基础镜像拉取鉴权（Phase 2 复用 `dockerauth` 底座推进）。
- 托管自建 Registry 服务、跨仓库镜像同步或环境级覆盖凭据。

## Acceptance criteria / 验收标准

- **A01 制品仓库一等模型与引用保护**：三库正向迁移 `000077`、SQLC、Proto、HTTP（`/api/artifact-registry`、`/api/artifact`）与 MCP 契约一致通过；支持可选 `push_credential_id` / `pull_credential_id`；CI 归档绑定强制要求 `push_credential_id`；删除仍被 CI 阶段或 CD `version_component` 引用的制品仓库返回 409 Conflict，删除仍被 `push_credential_id`/`pull_credential_id` 引用的凭据返回 409 Conflict。
- **A02 组件显式绑定与血缘一致性**：创建/编辑版本组件（Web 与 MCP）可选择公开镜像或托管制品仓库（含跨项目直接选用共享仓库已推送制品）；托管仓库模式下强校验镜像前缀与仓库 `host[/namespace]` 一致；CI 自动派生版本正确写入 `artifact_registry_id`；修改 `image` 或 `artifact_registry_id` 偏离原制品时自动清空脏 `artifact_*`；`artifact_registry_id` 变更纳入 `EffectiveServicePlanHash`。
- **A03 CD 全链路隔离鉴权与清理**：`deploy`、`restart` 与 `gateway` 在受理期校验并冻结 `registry_auth_targets`（缺失凭据或同 `host` 不同凭据冲突时 Fail-Fast）；执行期在本机与 SSH（Linux/Windows）通过共享临时 `docker --config` 底座经 stdin 完成单/多仓库登录并执行 `docker compose up`；成功/失败/取消全路径清理临时目录，不修改宿主机 `~/.docker/config.json`，命令文本、快照与日志零明文凭据。
- **A04 跨项目交付闭环**：项目 A 推送到共享制品仓库的 `storage_type='registry'` 制品，可在用户有权限的项目 B 仓库详情与组件编辑器中浏览并选用绑定；`storage_type='local'` 仍严格不可跨项目选用。
- **A05 信息架构与文档对齐**：前端接口与视图、`docs/README.md` 核心模型更新完成；旧草案归档至 `docs/archive/specflow/intent/20261215-cd-registry-pull-auth.md`。
- **A06 质量门禁**：后端 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql` 与前端 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test` 全部通过。

## Workload and decomposition / 工作量与拆分

按写入边界拆分为 4 个清晰子任务（`T01` 完成后 `T02` 与 `T03` 严格文件隔离并行，合流后由 `T04` 独立验收）：

- `T01`（Schema 三库迁移、SQLC/Proto 代码生成、核心 Domain/Usecase/HTTP/MCP 契约升级）
- `T02`（共享 `dockerauth` 底座抽离 + CD Deployment 冻结与本机/SSH 隔离鉴权执行）
- `T03`（前端制品仓库双凭据、组件仓库/制品选用交互、路由切换与 `docs/README.md`）
- `T04`（独立 Diff 审查、全量质量门禁与验收报告）

## Questions and decisions / 未决问题与决定

主责（Lead）依据用户授权（频道 `0SM6GTQ4G0A1R` `seq: 20`）拍板全部 4 项决策并定稿：

- **Q1 → 选项 A**：HTTP 路由一次性升级为 `/api/artifact-registry`（含 `/:registry_id/artifact`）与 `/api/artifact`，不留 `/api/ci/*` 别名，与 `/api/repository`、`/api/repository-credential` 保持统一；前端保留清晰导航结构并在 CD 组件编辑/详情及共享制品仓库详情间打通双向跳转。
- **Q2 → 选项 A**：`artifact_registry` 显式拆分 `push_credential_id`（可空）与 `pull_credential_id`（可空），支持同凭据显式复用、读写/只读最小权限隔离、只读私有源与公开镜像站。
- **Q3 → 选项 A**：`storage_type='registry'` 制品允许按 `project_member` 权限跨项目浏览与选入版本组件；`storage_type='local'` 仍严格限定在原项目。
- **Q4 → 选项 A**：Phase 1 完成制品仓库一等化 + VersionComponent 显式绑定 + CD 全链路拉取鉴权；CI Stage 私有基础镜像拉取作为 Phase 2 复用同一 `dockerauth` 底座推进。

## Risks and review / 风险与审查记录

- **授权来源**：Conflua 频道 `0SM6GTQ4G0A1R` 用户消息 `seq: 18`（发起 `/conflua:flow` 整体评估）与 `seq: 20`（授权主责接手分析并按需拉起 `agy + helium` 开发与 `agy + neon xhigh` 验收）。
- **已核实技术假设**：实测本机（Docker Compose v5.2.0）与远端 Windows 节点 `WIN-QRO2M48AF7N`（Docker Compose v5.8.1）均原生支持 `docker --config <dir> compose ...` 读取隔离 `config.json`。
- **剩余风险**：
  - 同一次 Compose 部署中若不同组件绑定了同 `host` 但不同 `credential_id` 的仓库，将在受理期直接报错拦截。
  - 无缓存 SSH 远端真机私有镜像拉取验收依赖外部环境，若本轮未直接触发远端真机部署需在验收文档如实注明。
