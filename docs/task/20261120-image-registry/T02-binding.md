# T02 流水线输出绑定与快照
最后修改时间: 2026-11-20 19:02:54

## Review status / 方案状态

Accepted，方案修订 2；T01 已接受。权威依据见[总计划](../../plan/20261120-image-registry.md)。

## Goal and acceptance / 目标与验收

交付 A02：共享阶段模板继续声明本地 `docker_image` 输出引用；项目流水线实例为每个输出单独设置全局 Registry 和目标镜像名。配置与现有 `component_name` 组件映射分开，未设置归档目标时保持当前本地收集语义。

- 复用现有模板 artifact 合并规则，模板不得携带 Registry 或项目目标镜像名；模板更新后保留项目自己的绑定，输出删除或改名冲突需预览/拒绝，不静默丢绑定。
- 运行快照固定 host、namespace、目标镜像名、凭据 ID 与 `run-<runId>` tag，不含凭据明文；配置变更只影响新运行。
- 校验同一运行中的目标 image name 不重复；不关联应用的流水线可以归档。
- 前端在已有应用流水线阶段编辑流程内配置目标；目标组件映射仍独立。

## Inputs and eligibility / 输入与可开始条件

T01 accepted 后，其 API/Go model/Proto generated contract 可访问，至少提供 registry id、host、namespace、credential id/name。运行基线须是主责接受的 T01 交付。

## Scope and ownership / 范围与文件

后端改 `internal/application/pipeline` 的 artifact validation/template merge、pipeline snapshot creation、`model.StageDefinition` 和 Proto/API/SQL（只在现有 JSON 快照无法承载新配置时新增必要存储）。前端改应用流水线阶段编辑页面、API 类型消费和相关轻量测试。T01 生成客户端由后端生成，前端不编辑生成文件。

## Technical decisions / 技术设计

沿用 artifact `name` 跨模板与项目实例映射，Registry 绑定只存在于应用 Pipeline 的私有 stage definition。快照解析 Registry 当前配置为不可变目的地址并保存 Credential ID；不让执行时读取“最新流水线编辑值”。

## Implementation outline / 实施安排

1. 增加项目 stage artifact 的 Registry ID/目标 image name 字段与前端选择控件。
2. 更新 DTO mapper、template update merge/preview 和 pipeline validation，保留仅有本地行为的既有定义。
3. 快照时解析 Registry host/namespace 并派生唯一 tag 输入，供 T03 执行器使用。
4. 补主要规则测试及轻量前端表单测试。

## Checks and delivery / 检查与交付

验证多个输出映射隔离、项目映射跨模板更新保留、运行快照冻结目的地、无应用 Pipeline 可提交、快照不含秘密。交付需列代码基线、前置 T01 版本、检查结果及偏差；主责接受后才放行 T03。

## Risks / 风险

artifact 配置在 template stage、application stage、snapshot 三处复用，校验需明确共享定义和项目私有字段边界，避免模板意外发布目标配置。

## Reception and progress / 接收与进展

- 2026-11-20 18:37:03，后端 `0S9KVKNA403D1` 接收 `T02-r2-20261120-183526`，修订 2，授权 `0S9KZ1T0C00RV`、分配 `0S9M81Q4802NC`；基线 `77df7bf5996b9896dea84f115952be3230ca2425` + T01 已接受共享差异。负责 Go/SQL/Proto 与生成文件。

- 2026-11-20 18:36:39，前端（`0S9KVMSM800BE`）接收 `T02-r2-20261120-183526`，修订 2。授权 `0S9KZ1T0C00RV`，分配 `0S9M81Q4802NC`；基线 `77df7bf5996b9896dea84f115952be3230ca2425` 加 T01 联合接受的共享差异。负责非生成 `web/src` 阶段镜像输出配置和轻量单测。

分配 `T02-r2-20261120-183526`：后端负责 Go、SQL、Proto 和生成文件；前端负责 `web/src` 非生成文件，消费后端落盘契约。以 T01 已接受差异为基线，各自先登记接收，再实施并记录实际验证和未验证项。

运行提交时取得 run ID，解析并单独持久化本次运行的目的地址、凭据 ID 和 tag；不得写入按流水线版本复用的 PipelineSnapshot。验收须覆盖同一版本两次运行之间修改仓库后，旧运行不变、新运行采用新配置；按完整目的地址检查同次运行冲突，并验证删除已绑定仓库被拒绝。

## Delivery and review / 交付与审查

### 后端交付待审查

- 分配 `T02-r2-20261120-183526`，方案修订 2；共享工作区基线为 `77df7bf5996b9896dea84f115952be3230ca2425` 加 T01 已接受差异，无 Git 提交。生成契约通过 `0S9M8R61M019P` 同步前端。
- Go/Proto：阶段更新 `archive_bindings.items` 按输出名整组替换归档绑定，省略保持，空列表解除，不改组件映射。`internal/application/pipeline/usecase/` 在模板更新时保留同名镜像输出绑定，输出删除、改名或改类型时报冲突。`internal/api/http/handler/pipeline/` 和 `proto/orbit/v1/pipeline/pipeline_stage.proto` 提供项目阶段请求和响应，不增加模板写入字段。
- SQL/运行契约：迁移 `000059_pipeline_archive_binding`、schema、SQLC 查询与生成文件增加活动阶段的 Registry 外键，以及单独以 run ID 为键的 `pipeline_run_archive`。提交时解析 Registry 元数据，不读取秘密；共享版本快照不写归档字段。T03 可用 `PipelineRunStore.PipelineRun` 读取 `model.PipelineRun.ArchiveTargets`，按 `StageId` 和 `ArtifactName` 匹配 `Host/Namespace/ImageName/CredentialId/Tag`，无需重新读取 Registry 或阶段编辑值。
- A02 证据：`TestPureCIRunFreezesArchiveTargetsPerSubmission` 使用实际 SQLite 迁移、用例和仓储提交两个相同版本的纯 CI 运行；二者共用同一版本快照，旧、新运行分别保留各自的目的地、写凭据 ID 和 `run-<runId>`。同时验证绑定时删除仓库冲突，解除后可删。`TestFreezeRejectsSameAddressAcrossStagesAndRegistries` 覆盖跨阶段、不同仓库 ID 拼成同一地址；`TestTemplateUpdatePreservesPrivateArchiveBinding` 覆盖同名保留、移除拒绝。
- 检查通过：`task proto`、`task sqlc`、上述三个非缓存 Go 回归、目标包测试、`go test ./cmd/... ./internal/... ./sql`、`task check`（Go lint 0 项）、`git diff --check`。可核对 blob：运行冻结 `a69f098d7a9f36267a1b0e1612b28f9c54eb276c`，SQLite 回归 `fc8c9cbfac0f4f7dc8bcd113c389d33be36eb787`。
- 未验证 MySQL/PostgreSQL 实例迁移、浏览器和真实 Registry/SSH 推送；后者不属 T02。未进入 T03，待主责联合审查。

### 前端交付待审查

- 分配 `T02-r2-20261120-183526`；基线为 `77df7bf5996b9896dea84f115952be3230ca2425` 加 T01 联合接受差异，交付于同一共享工作区。消费后端消息 `0S9M8R61M019P` 的生成契约，不编辑生成文件。
- `web/src/views/pipeline/PipelineDetail.vue` 在应用流水线已有阶段的编辑框中为每个 `docker_image` 提供仓库与目标镜像名；不依赖应用或组件绑定。共享模板没有此入口。`archiveBindings.ts` 与相邻单测覆盖独立输出、未改绑定时省略字段、清除最后一个目标时发送空列表及字段错误。
- 在 `web/` 运行 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test --reporter=default --silent=false --no-color` 均通过（47 个文件、207 项）。未启动服务器、未做浏览器或真实推送联调。按 run ID 的冻结、跨阶段重复地址、引用删除保护、模板更新保留与纯 CI 实际提交由后端交付运行验证；这些不是前端单测结论。未开始 T03，未提交 Git。

### 前端局部审查

- 回报 `0S9M9K1GR01H8`。主责核对应用阶段入口、共用选择器的清除事件和更新请求：按输出组装 `archive_bindings`，未改时省略、清除最后一个目标时发送 `{items: []}`，不提交组件映射字段。复跑 `corepack pnpm test --reporter=default --silent=false --no-color src/views/pipeline/archiveBindings.test.ts`，3 项通过；未发现前端阻断项。审查差异：`PipelineDetail.vue` blob `2ff19744010046fae4a7b2c92be2a8666f18fd3a`，`archiveBindings.ts` blob `0e9a1705b758ef3a56895e38fed10161b04e9c9f`。
- 本结论不替代浏览器或 API 联调，也不代表 T02 已接受。待后端交付运行冻结、目的地址冲突、引用删除、模板更新和纯 CI 提交证据后联合审查，T03 保持未分配。

### 联合审查通过

- 主责接受前端 `0S9M9K1GR01H8` 与后端 `0S9MD219M00XN` 的交付。核对阶段请求契约、模板保留/冲突、数据库外键与按 run ID 保存目标的实现；三个 Go 定向回归以 `-count=1` 复跑通过，包含同版本纯 CI 的 SQLite 实际提交与回读。另复跑全量 `go test ./cmd/... ./internal/... ./sql`、`task check`（0 issues）、`git diff --check`，均通过。
- 基线为 `77df7bf5996b9896dea84f115952be3230ca2425` + T01/T02 已接受共享差异。T02 冻结逻辑 blob `a69f098d7a9f36267a1b0e1612b28f9c54eb276c`、SQLite 回归 `fc8c9cbfac0f4f7dc8bcd113c389d33be36eb787`、生成 TS `9e053042d86a09441007eb18e7a3be56a93b848d`，前端基线见上一节。未验证 MySQL/PostgreSQL 实例迁移、浏览器或真实 Registry/SSH；本次仅接受 A02，放行 T03。
