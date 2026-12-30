# Plan / 计划：artifact-registry-first-class

最后修改时间: 2026-12-30 12:04:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：[docs/intent/20261230-artifact-registry-first-class.md](../intent/20261230-artifact-registry-first-class.md)（`Accepted`）
- 覆盖验收标准：`A01`、`A02`、`A03`、`A04`、`A05`、`A06`
- 起始代码基线：`c4e0f481`（当前工作区保留既有未提交改动 `web/src/views/pipeline/components/PipelineImagePushCard.vue` 与 `PipelineImagePushCard.test.ts`，所有并行任务须保留该改动不覆盖）

## Technical decisions / 技术设计与决策

### 1. 数据库三库正向迁移（`000077_artifact_registry_first_class`）

- 在 `sql/migration/{sqlite,mysql,postgres}/` 新增 `000077_artifact_registry_first_class.{up,down}.sql` 并同步更新 `sql/schema/mysql.sql`、`sqlc.yaml`（添加 `push_credential_id: PushCredentialId`、`pull_credential_id: PullCredentialId` 重命名映射）。
- **`artifact_registry`**：
  - 新增 `push_credential_id VARCHAR(26) NULL` 与 `pull_credential_id VARCHAR(26) NULL`，均外键指向 `repository_credential(id)`（`ON DELETE RESTRICT`），分别建立索引 `idx_artifact_registry_push_credential`、`idx_artifact_registry_pull_credential`。
  - 正向回填：`SET push_credential_id = credential_id, pull_credential_id = credential_id`。
  - 删除旧列 `credential_id` 及旧索引/外键（SQLite 因表定义含列级外键引用，采用标准重建表 `artifact_registry_new` + 迁移数据 + 重建索引 + 注意处理被外键引用表时的安全写法，务必通过 `go test ./sql` 迁移测试验证！）。
- **`version_component`**：
  - 新增 `artifact_registry_id VARCHAR(26) NULL`（外键指向 `artifact_registry(id)`，`ON DELETE RESTRICT`），建立索引 `idx_version_component_artifact_registry` 与 `idx_version_component_artifact_id`。
  - 正向回填：仅回填 `artifact_id` 对应 `registry_artifact` 满足 `storage_type = 'registry' AND artifact_registry_id IS NOT NULL AND image_ref = version_component.image` 的行，避免为脏血缘组件误绑仓库。
- **SQLC 查询**：
  - `sql/query/artifact_registry/artifact_registry.sql`：查询改用双 `LEFT JOIN repository_credential` 返回 `push_credential_id/name`、`pull_credential_id/name`；新增 `ArtifactRegistriesByIds`（`sqlc.slice('ids')`）消除 N+1。
  - `sql/query/artifact_registry/registry_artifact.sql`：新增按成员权限跨项目查询共享制品仓库已推送制品（`CountSharedRegistryArtifacts` / `ListSharedRegistryArtifacts` / `SharedRegistryArtifactById`），严格过滤 `ra.storage_type = 'registry'` 且 `EXISTS (SELECT 1 FROM project_member pm WHERE pm.project_id = ra.project_id AND pm.user_id = sqlc.arg(user_id))`。
  - `sql/query/application/version.sql`：`VersionComponentsByVersion` / `VersionComponentsByVersions` / `VersionComponentById` 通过 `LEFT JOIN artifact_registry` 补全 `artifact_registry_name`/`host`/`namespace`；`InsertVersionComponent` 写入 `artifact_registry_id`；`UpdateVersionComponentBasic` 一并更新 `artifact_registry_id`、`artifact_id`、`artifact_name`、`artifact_image_ref`、`artifact_local_image_sha256`、`artifact_source_commit_sha`。

### 2. 领域模型、镜像校验与血缘一致性

- `internal/model/artifact_registry.go`：
  - `ArtifactRegistry` 持有 `PushCredentialId *string`、`PushCredentialName string`、`PullCredentialId *string`、`PullCredentialName string`。
  - 纯函数 `NormalizedRegistryHost(host string) string`（去空白小写、`index.docker.io` → `docker.io`）、`RegistryImagePrefix(host, namespace string) string`、`ValidateImageMatchesRegistry(image string, registry ArtifactRegistry) error`（校验 `image` 去掉 tag/digest 后的路径以规范化 `<host>/` 或 `<host>/<namespace>/` 开头且后面有合法非空镜像路径，避免拼错或张冠李戴）。
- `internal/model/application.go` & `internal/model/effective_service_plan.go`：
  - `VersionComponent` 增加 `ArtifactRegistryId *string`、`ArtifactRegistryName string`、`ArtifactRegistryHost string`、`ArtifactRegistryNamespace string`。
  - `EffectiveServiceComponent` 增加 `ArtifactRegistryId *string` 并纳入 `EffectiveServicePlanHash`。
- **组件创建/编辑绑定规则（`applicationsvc`）**：
  - 注入只读端口 `ArtifactRegistryReader`（加载 `ArtifactRegistry`）与 `RegistryArtifactReader`（按 `userId` + `projectId` + `artifactId` 加载允许绑定的制品：`storage_type='registry'` 校验用户为其产出项目成员，`storage_type='local'` 校验与当前 `projectId` 一致）。
  - 若传入非空 `ArtifactId`：解析对应制品，强制对齐 `Image = artifact.ImageRef`、`ArtifactRegistryId = artifact.ArtifactRegistryId`、`ArtifactId = &artifact.Id`、`Artifact = &VersionComponentArtifact{...}`（若同时显式传了不一致的 `ArtifactRegistryId` 返回校验错误）。
  - 若未传 `ArtifactId`：
    - `ArtifactRegistryId` 非空时：校验仓库存在并调用 `model.ValidateImageMatchesRegistry(image, registry)`。
    - `UpdateVersionComponentBasic` 中：若新 `Image` 或新 `ArtifactRegistryId` 与组件原有值不一致（或原 `Artifact` 的 `ImageRef` 与新 `Image` 不一致），自动清空 `ArtifactId = nil` 与 `Artifact = nil`；若均未变，保留原有 `ArtifactId` 与 `Artifact`。
  - `ForkVersionForBuild` 写入 `ArtifactRegistryId`；`planDefinitionVersions`（跨项目复制）保留 `ArtifactRegistryId`、清空 `ArtifactId` 与 `Artifact`。
- **CI 推镜像规则（`pipelinesvc` & `pipelinerunsvc`）**：
  - 阶段绑定 `archive_bindings` 与运行期 `freezeArchiveTargets` 校验 `registry.PushCredentialId != nil && *registry.PushCredentialId != ""`，否则返回明确校验错误；推送使用 `*registry.PushCredentialId`。

### 3. 统一 Docker Auth 执行底座与 CD 鉴权冻结

- 新增共享包 `internal/infrastructure/runner/dockerauth`：
  - `Credential{RegistryId, RegistryName, Host, Username, Password}`
  - `FileStoreConfig(hosts ...string) []byte`（生成 `{"auths":{"h1":{},"h2":{}}}`，禁用宿主机 `credsStore`）
  - `LoginAll(ctx, configDir, credentials, logWriter, runDocker)`（按 host 排序去重，输出非敏感日志 `Authenticating registry <name> (<host>)`，通过 stdin 执行 `docker --config <dir> login --username <user> --password-stdin <host>`）。
  - 重构 `internal/infrastructure/runner/pipeline/docker.go` 与 `internal/infrastructure/runner/ssh/pipeline.go` 复用 `dockerauth.FileStoreConfig`。
- **Deployment 受理冻结（`internal/application/deployment/`）**：
  - `DeployOptionsJSON` 新增 `RegistryAuthTargets []RegistryAuthTarget`（`{registry_id, registry_name, host, credential_id, credential_revision}`，不含任何密钥）。
  - `deployService` 与 `restartApplication`（涵盖网关）调用统一的 `resolveRegistryAuthTargets(ctx, plan)`：
    - 收集所有非空 `component.ArtifactRegistryId`（去重排序）→ 批量加载 `ArtifactRegistry` → 跳过 `PullCredentialId == nil`（无鉴权仓库）→ 加载共享 `registry` 凭据记录其 `Id` 与 `Revision` → 检查规范化 `host` 冲突（同 `host` 对应不同 `credential_id` 直接 Fail-Fast 报错）→ 写入 `opts.RegistryAuthTargets`。
- **Worker 执行与清理（`deployment_execution.go` + `localrunner` + `sshrunner` + `targetrunner` + `dockerrunner`）**：
  - `ExecutionService` 注入 `CredentialStore`（读取 `RegistryCredential`）与 `secretKey`。
  - `executeUp` 解密冻结的 `opts.RegistryAuthTargets` 得到 `[]deploymentport.RegistryCredential` 传入 `DeploySettings.RegistryCredentials`。
  - `dockerrunner.Lifecycle.Deploy`：若 `len(settings.RegistryCredentials) == 0` 沿用现有 `Run`；若非空则调用 `RunWithDockerAuth(ctx, target, location, credentials, output, deployArgs...)`。
  - `localrunner.Runtime.RunWithDockerAuth`：创建临时目录 `os.MkdirTemp("", "pomelo-orbit-docker-config-*")` + `defer os.RemoveAll` → 写 `0600` `config.json` → `dockerauth.LoginAll` → 执行 `docker --config <dir> compose ...`。
  - `sshrunner.Runtime.RunWithDockerAuth`：在环境 `WorkspaceRoot` 下创建 `.orbit-docker-config-<ulid>`（Linux `Chmod 0700`）+ `defer` 使用 `context.WithoutCancel(ctx)`（30s 超时）执行 `client.RemoveAll` → SFTP 写 `0600` `config.json` → 逐个经 SSH stdin 执行 `docker --config <dir> login` → 在 `serviceDir` 执行 `docker --config <dir> compose ...`（Linux `sh -lc` / Windows `powershell.exe -EncodedCommand`）。日志中展示的命令与错误输出不得包含密码或泄露临时凭据。

### 4. API、Proto、MCP 与前端契约

- **HTTP 路由**（一次性切换，无兼容别名）：
  - `GET/POST /api/artifact-registry`、`GET/PUT/DELETE /api/artifact-registry/:registry_id`、`GET /api/artifact-registry/:registry_id/artifact`
  - `GET /api/artifact`（支持 `scope=project|shared`，默认 `project`）、`GET /api/artifact/:artifact_id`
- **Proto**（修改后运行 `task proto` 同步生成 Go 与 TS）：
  - `artifact_registry.proto`：`push_credential_id` / `push_credential_name` / `pull_credential_id` / `pull_credential_name`（均为 optional/string）。
  - `application/version.proto`：`VersionComponentReq` / `VersionComponentCreateReq` / `VersionComponentBasicUpdateReq` 新增 `optional string artifact_registry_id`、`optional string artifact_id`；`VersionComponentResp` 新增 `optional string artifact_registry_id`、`string artifact_registry_name`、`string artifact_registry_host`、`string artifact_registry_namespace`。
- **MCP**：更新 `artifact_registry` 工具、`orbit_list_artifacts`（支持 `scope`）、`orbit_create_version` / `orbit_create_version_component` / `orbit_update_version_component_basic`（支持 `artifact_registry_id`、`artifact_id`）及组件输出映射。
- **前端**：
  - API 切换至 `/api/artifact-registry` 与 `/api/artifact`。
  - 制品仓库编辑与详情页展示推/拉双凭据，仓库详情展示跨项目共享推送制品。
  - 组件创建/编辑表单（`ComponentBasicDialog` 与新建版本/组件页）支持选择「公开镜像 / 托管制品仓库」，选托管仓库后可快捷从该仓库制品列表选中（自动回填 `artifact_id` 与镜像地址）或输入相对路径；组件详情页展示归属制品仓库链接与制品血缘。
  - `PipelineImagePushCard` 仅允许/提示绑定含 `push_credential_id` 的仓库，保留既有 `archive-preview` 只读文本框改动。
  - 更新 `docs/README.md` 核心模型表。

## Implementation steps / 实施步骤

1. **T01（基础契约与数据层）**：完成迁移 `000077`、`sql/schema/mysql.sql`、`sqlc.yaml`、`task sqlc`、Proto 更新与 `task proto`、核心 Model/Repository/Usecase（`artifact_registry`、`application`、`pipeline`、`pipeline_run`、`credential`）、HTTP 路由/Handler 与 MCP 契约升级，确保全后端编译与单元测试通过。
2. **T02 与 T03（严格文件隔离并行）**：
   - `T02`：完成 `dockerauth` 共享底座、CI 复用重构、CD Deployment 冻结与本机/SSH（Linux/Windows）隔离鉴权拉取执行及单测。
   - `T03`：完成前端全部视图、表单、API 客户端、i18n、轻量单测及 `docs/README.md` 更新。
3. **主责合流审查**：主责审查 `T01`、`T02`、`T03` 真实 diff，处理少量跨层胶水/微调，确保无冲突。
4. **T04（独立验收）**：由 `验收`（`agy + neon xhigh`）逐条对照 `A01`–`A06` 审查真实 diff 并独立运行全量门禁，输出 `docs/verification/20261230-artifact-registry-first-class.md`。

## Tasks and dependencies / 任务拆解与依赖

- 方案修订与授权依据：Rev 1，工作目录 `d:/sourcecodes/mywork/pomelo-orbit`（基线 `c4e0f481`），授权来源 Conflua 频道 `0SM6GTQ4G0A1R` 用户消息 `seq: 20`。

| ID | 频道任务 | 任务文档 | 直接前置依赖 | 预期交付与验收归属 |
| --- | --- | --- | --- | --- |
| T01 | T2 | `docs/task/20261230-artifact-registry-first-class/T01-schema-domain-and-proto.md` | 无 | 三库迁移 `000077`、SQLC/Proto 代码生成、核心模型/仓储/用例、HTTP/MCP 契约（`A01`、`A02`、`A04`） |
| T02 | T3 | `docs/task/20261230-artifact-registry-first-class/T02-docker-auth-and-cd-deploy.md` | T01 | 共享 `dockerauth` 底座、CI 复用、CD 冻结与本机/SSH 隔离鉴权部署及单测（`A03`） |
| T03 | T4 | `docs/task/20261230-artifact-registry-first-class/T03-frontend-first-class-registry.md` | T01 | 前端一等制品仓库、双凭据、组件绑定/选制品交互、单测与 `docs/README.md`（`A01`、`A02`、`A04`、`A05`） |
| T04 | T5 | `docs/task/20261230-artifact-registry-first-class/T04-verification-and-acceptance.md` | T02, T03 | 独立 diff 审查、全量检查验证与 `docs/verification/20261230-artifact-registry-first-class.md`（`A01`–`A06`） |

- 集成顺序与责任：`T01` 为共享 Schema/SQLC/Proto/Domain 基础先行合流；主责核验 `T01` 编译与测试通过后同时启动 `T02`（仅写 `internal/infrastructure/runner/**`、`internal/application/deployment/**`、`internal/bootstrap/**`）与 `T03`（仅写 `web/**`、`docs/README.md`）并行；两者交付经主责合流后交由 `T04` 独立验收。

## Checks and review / 检查与审查记录

- 必跑门禁：
  - `task sqlc`、`task proto`（T01 完成后，确认生成产物干净）
  - `task check`
  - `task test`
  - `go test -count=1 ./cmd/... ./internal/... ./sql`
  - `cd web && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test`
  - `git diff --check`
