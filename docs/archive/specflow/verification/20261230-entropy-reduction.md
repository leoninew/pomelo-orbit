# Verification / 验证：多轮熵减治理（2026-12-30）

最后修改时间: 2026-12-30 14:44:00

## Review status / 审查状态

Accepted（全部 5 轮均通过独立验收并按轮次提交；基线提交：`78df2652`）

## Overall progress / 总进度

| 轮次 | 阶段 | 范围 | 状态 | 提交 |
| --- | --- | --- | --- | --- |
| Round 1 | Phase 1（纯结构） | 前端 3 环 + 1 反向导入 + `DNSPage.vue` / `navigation.ts`；后端 `traefik/publication.go` + `config/config.go`；历史 SpecFlow 归档 | 已完成（Accepted） | `6be4964d` |
| Round 2 | Phase 1（纯结构） | 后端 `runner/ssh/{runtime,pipeline}.go` + `runner/local/runtime.go`；前端 `ApplicationDetail.vue` + `componentForm.ts` | 已完成（Accepted） | `eee6af79` |
| Round 3 | Phase 1（纯结构） | 后端 `pipeline/usecase/{stage_node,pipeline,validation}.go`；前端 `PipelineDetail.vue` + `PipelineRunDetail.vue` + `PipelinePage.vue` | 已完成（Accepted） | `8e9e0b91` |
| Round 4 | Phase 1（纯结构） | 后端 `route/usecase/service.go` + `environment/usecase/service.go` + `sqlc/{application/version_component,service/repository}.go`；前端 `ProjectInitializationPage.vue` + `EnvironmentPage.vue` + `RouteFormDialog.vue` | 已完成（Accepted） | `a78bb6bd` |
| Round 5 | Phase 2（内聚优化） | 消化前 4 轮登记的二阶段观察项（多弹窗状态隔离、表单 `novalidate`、查询/错误/资源边界硬化与补测） | 已验收（Accepted） | 本次提交 |

## Phase 2 observation backlog / 二阶段观察清单

> 规则：Phase 1 拆解过程中发现的非纯结构问题（多弹窗状态桶共享、表单缺失 `novalidate`、潜在 N+1、单测边界等）仅在此登记，严禁在 Phase 1 顺手修改；统一留待 Round 5 评估并实施。

- `OBS-01`（全仓审计已确认）：前端 9 处 `<form>` 缺少 `novalidate`（`PipelineCreateTemplateDialog.vue` [原 `PipelinePage.vue`]、`AssistantComposer.vue`、`StageScriptDrawer.vue`、`PipelineEditDialog.vue`、`PipelineStageNodeDialog.vue`、`PipelineInstantiateDialog.vue`、`PipelineRunDialog.vue`、`PipelineVariableDialog.vue`、`EnvironmentVariableListEditor.vue`；注：原 `ProjectInitializationPage.vue` 表单已含跨行 `novalidate`）。
- `OBS-02`（Round 1 后端 — `traefik/publication_publish.go`）：`PublishRoute` 单函数 ~207 行，Phase 2 可进一步内聚子步骤。
- `OBS-03`（Round 1 后端 — `traefik/publication_gateway.go`）：`ValidateGateway` 连续 4 次 `ComposeMountSourceDir` + 2 次 `QueryAtEnvironmentRoot`，可评估合并/复用。
- `OBS-04`（Round 1 后端 — `traefik/publication.go` & `publication_match.go`）：`publicationFingerprint` 忽略 `json.Marshal` 错误；`matchesConfigurationWithMiddlewares` 忽略 `json.Unmarshal` 错误；`waitConfiguration` 循环使用 `time.After` 可改为复用 `time.NewTimer`。
- `OBS-05`（Round 1 后端 — `config/{normalize,validate}.go`）：`normalizeInitializationWorkspaceRoot`（`filepath.IsAbs`）与 `validInitializationLocalWorkspaceRoot`（Windows 正则 `^[A-Za-z]:\\`）存在轻微不一致；`validateServerRuntimeOriginConfig` 重复 `url.Parse`；`normalizeLogHTTPConfig` 将 `<= 0` 限流静默归零。
- `OBS-06`（Round 1 前端 — `views/dns/{useDNSRecordMutations,useDNSRecords,components/DNSRecordsTable}`）：create/edit/delete 共用 `saveVersion`/`mutationAbort`/`busy`；`selectZone` 未显式 `mutations.cancel()`；`DNSRecordsTable` 上 `ListPagination` 存在冗余 `!loadError` 判空；新建记录自动并入筛选类型逻辑待复核。
- `OBS-07`（Round 2 后端 — `runner/{ssh,local}/runtime_auth.go`）：`toDockerAuthCredentials` 在 `ssh` 与 `local` 两包完全重复，可下沉至 `dockerauth`。
- `OBS-08`（Round 2 后端 — `runner/ssh/{runtime_auth,pipeline_docker}.go`）：两处 `removeDockerConfig` 重复且 `pipeline_docker.go` 未忽略 `os.IsNotExist`；`runRemoteWithStdin` 与 `runDocker` 逻辑高度重叠；`PublishImage` `Mkdir` 前未 `MkdirAll(runPath)`；`dockerArgs` 固定 `/var/run/docker.sock` 在 Windows 远端需复核。
- `OBS-09`（Round 2 后端 — `runner/ssh/{pipeline,runtime_exec}.go` & `runner/local/runtime_fs.go`）：`openStageLogFile` 重试循环使用 `time.After` 可改 `time.NewTimer`；`ssh.Run`/`queryAt` 未挂 `context.AfterFunc`；`local.writeFile` 在 `IgnoreIfExists` 下重复两次 `os.Stat`。
- `OBS-10`（Round 2 前端 — `component-form/{runtime,storage}.ts`）：`buildHealthcheck` 存在两分支相同的死三元；`buildDevices` 重复手写 `validateDeviceRow` 校验规则；`buildMounts` 部分约束未同步体现于 `validateMountRow`。
- `OBS-11`（Round 2 前端 — `views/application/{useApplicationComponentActions,useApplicationDetailActions,useApplicationDetailExplorer}`）：4 个组件弹窗共用 `pendingComponent`/`pendingComponentVersionId`；删除组件弹窗 `@update:open` 未清空 pending 状态及错误；`loadVersionDetails` 未显式校验 `active`。
- `OBS-12`（Round 3 后端 — `pipeline/usecase/{stage_node,stage_node_mutation}.go`）：模板引用与应用阶段存在大段对称重复逻辑（update/remove/dependency），`stage_node.go` 重复 `pipeline.Kind` 分支与错误映射。
- `OBS-13`（Round 3 后端 — `pipeline/usecase/{pipeline,stage_node_view}.go`）：`ListPipelines` 循环逐条调 `pipelineDetailWithOptions`、`pipelineStageNodes` 循环逐条查源模板（潜在 N+1）；`UpdatePipeline` 在 `changed==false` 仍无条件执行 `validateStoredPipelineConfiguration`；`InstantiatePipeline` 在事务外判重。
- `OBS-14`（Round 3 后端 — `pipeline/usecase/{validation,validation_artifacts}.go`）：`validatePipelineConfigurationWithOptions` 修改值拷贝参数的 `FixedVersionLabel`（不回传调用方）；`validateTemplatePipelineConfiguration` 重复解析校验 `templateStageArtifacts`；`sourceCommitArtifactForStage` 在外层循环内重建 `byId` map。
- `OBS-15`（Round 3 后端 — `pipeline/usecase/template_update.go`）：未列入第 3 轮的同包文件当前 `438` 行，后续按需关注。
- `OBS-16`（Round 3 前端 — `views/pipeline/{usePipelineDetailActions,usePipelineStageTemplateUpdate,usePipelinePageActions}`）：多个写操作共用 `localSaving`/`localOperating` 且缺少独立请求序号/取消控制；`usePipelineStageTemplateUpdate` 串行循环未传 `AbortController`；`openInstantiationFromQuery` 挂在双 watcher。
- `OBS-17`（Round 3 前端 — `views/pipeline_run/usePipelineRunDetail.ts`）：`startPolling` 静默忽略非终止轮询错误及 `fetchOutputs(true)` 异常，无退避/提示。
- `OBS-18`（Round 4 后端 — `route/usecase/{crud,https,status_check}.go`）：`CreateRoute`/`UpdateRoute` mkcert 后重复 `ensureProjectMembership` 且与 `setRouteEnabled` 重复 `RouteView`+`enrichRouteView` 回查；`configureRouteHTTPS` 单函数 132 行；`status_check.go` 470 行待按需评估。
- `OBS-19`（Round 4 后端 — `environment/usecase/{initialization,service,validation}.go`）：`upsertInitialization` 单函数 172 行且结尾两次重查；接入 CRUD 重复成员+环境+接入加载样板；`validWorkspaceRoot` 与 `config/validate.go` Windows 盘符正则重复。
- `OBS-20`（Round 4 后端 — `sqlc/{application,service}`）：`commandFromJSON`/`commandJSON` 与 `optionalCommandFromJSON`/`optionalCommandJSON` 高度镜像；`SetServiceCurrentDeployment` 未命中返回普通 `fmt.Errorf` 而非 `repository.ErrNotFound`；`serviceFrom`/`serviceListFrom` 字段重复赋值；`hydrateVersionComponents` / `hydrateServiceComponents` 多次子表查询与先删后插模式。
- `OBS-21`（Round 4 前端 — `views/{project,environment}` & `components/route`）：`useProjectInitialization*` 与 `useEnvironment*` 多个写操作共用单个 `useAbortableRequest`；`EnvironmentPage` 弹窗关闭未清空 `editingAccess`/`deletingAccess`；`useRouteFormDialog.ts` `submit` 缺卸载/项目切换守卫且公网切内网域名时已选 `letsencrypt_*` 未自动回落。

## Round 1 verification record / 第 1 轮验收记录（Accepted）

- **基线**：`78df2652`（独立审查：验收）
- **量化收敛**：
  - 后端：`traefik/publication.go` `970 → 239`（+ `publication_{publish,gateway,match}.go` `287/255/241`）；`traefik/route.go` `403 → 305`（+ `route_snapshot.go` `106`）；`config/config.go` `737 → 276`（+ `normalize.go` `135`、`validate.go` `348`）。
  - 前端：循环依赖 `3 → 0`（SCC `0`）、`utils -> stores` `3 → 0`、反向分层导入 `1 → 0`；`DNSPage.vue` `801 → 166`（+ 5 个子模块 ≤ 334 行）；`navigation.ts` `486 → 22`（+ `navigation-config/` 4 个子模块 ≤ 213 行）；`credentialForm.ts` `258 → 239`（+ `utils/credentialLabel.ts` `38`）。
  - 文档：7 批已合入主干的历史 SpecFlow 文档（39 个文件）无损归档至 `docs/archive/specflow/`。
- **独立门禁实测**：`git diff --check`（exit 0）、`task check`（exit 0，`0 issues`）、`task test`（exit 0，Web 134 文件 453 用例 + Go `-tags=unit` 全绿）、`go test -count=1 ./internal/infrastructure/external/traefik/... ./internal/config/... ./internal/bootstrap/...`（exit 0）。

## Round 2 verification record / 第 2 轮验收记录（Accepted）

- **基线**：`6be4964d`（独立审查：验收）
- **量化收敛**：
  - 后端：`ssh/runtime.go` `919 → 207`（+ `runtime_{auth,exec,fs}.go`、`remote_path.go` `157/248/213/150`）；`ssh/pipeline.go` `530 → 301`（+ `pipeline_docker.go` `244`）；`local/runtime.go` `499 → 233`（+ `runtime_{auth,fs}.go` `98/197`），全部 118 项顶层声明与基线 100% 逐字等价。
  - 前端：`ApplicationDetail.vue` `1030 → 268`（+ 7 个同域文件 ≤ 339 行）；`componentForm.ts` `877 → 66`（纯门面 55 项命名导出 100% 等价 + `component-form/` 8 个子模块 ≤ 229 行）；全仓 334 文件保持 0 循环依赖、0 `utils -> stores`、0 反向导入。
- **独立门禁实测**：`git diff --check 6be4964d`（exit 0）、`task check`（exit 0，`0 issues`）、`task test`（exit 0，Web 134 文件 453 用例 + Go `-tags=unit` 全绿）、`go test -count=1 ./internal/infrastructure/runner/{ssh,local,target}/...`（exit 0，3.63s）。

## Round 3 verification record / 第 3 轮验收记录（Accepted）

- **基线**：`eee6af79`（独立审查：验收）
- **量化收敛**：
  - 后端：`pipeline/usecase/stage_node.go` `853 → 243`（+ 3 文件 `174/194/271`）；`pipeline.go` `717 → 283`（+ 2 文件 `166/294`）；`validation.go` `521 → 284`（+ `validation_artifacts.go` `247`），全部 80 项顶层声明与基线 100% 逐字等价。
  - 前端：`PipelineDetail.vue` `751 → 215`（+ 5 文件 ≤ 312 行）；`PipelineRunDetail.vue` `773 → 193`（+ 4 文件 ≤ 321 行）；`PipelinePage.vue` `609 → 179`（+ 4 文件 ≤ 271 行）；全仓 347 文件保持 0 循环依赖、0 `utils -> stores`、0 反向导入。
- **独立门禁实测**：`git diff --check eee6af79`（exit 0）、`task check`（exit 0，`0 issues`）、`task test`（exit 0，Web 134 文件 453 用例 + Go `-tags=unit` 全绿）、`go test -count=1 ./internal/application/pipeline/...`（exit 0，3.01s）。

## Round 4 verification record / 第 4 轮验收记录（Accepted，Phase 1 收官）

- **基线**：`8e9e0b91`（独立审查：验收）
- **量化收敛**：
  - 后端：`route/usecase/service.go` `860 → 295`（+ `crud.go` `296`、`https.go` `290`）；`environment/usecase/service.go` `769 → 307`（+ `initialization.go` `201`、`validation.go` `287`）；`sqlc/application/version_component.go` `629 → 235`（+ `version_component_config.go` `249`、`version_component_hydrate.go` `169`）；`sqlc/service/repository.go` `599 → 286`（+ `component_overlay.go` `204`、`status.go` `135`），全部 157 项顶层声明与基线 100% 逐字等价。
  - 前端：`ProjectInitializationPage.vue` `718 → 141`（+ 5 文件 ≤ 334 行）；`EnvironmentPage.vue` `701 → 177`（+ 5 文件 ≤ 224 行）；`RouteFormDialog.vue` `681 → 286`（+ 4 文件 ≤ 313 行，`RouteFormDialog.test.ts` 零修改）；全仓 361 文件保持 0 循环依赖、0 `utils -> stores`、0 反向导入。
- **独立门禁实测**：`git diff --check 8e9e0b91`（exit 0）、`task check`（exit 0，`0 issues`）、`task test`（exit 0，Web 134 文件 453 用例 + Go `-tags=unit` 全绿）、`go test -count=1 ./internal/application/{route,environment}/... ./internal/repository/impl/sqlc/{application,service}/...`（exit 0，4.84s）、全仓无缓存 `go test -count=1 ./cmd/... ./internal/... ./sql`（exit 0，2m49.19s）。

## Round 5 verification record / 第 5 轮验收记录（Accepted，Phase 2 Wave A 收官）

- **基线**：`a78bb6bd`（独立审查：验收，经首轮检出 `D01` 并完成二轮复验闭环）
- **已闭环观察项**：
  - **后端（`OBS-04/05/08/09/14/20`）**：`traefik/publication_match.go` 复用 `time.NewTimer` 并显式检查 `TLSConfig` JSON 解码错误；`config/validate.go` `validateHTTPUrl` 返回 `(*url.URL, error)` 消除二次解析；`ssh/pipeline_docker.go` 统一复用 `runtime.removeDockerConfig` 并在 `PublishImage` 前置 `MkdirAll(runPath)`；`ssh/pipeline.go` `openStageLogFile` 延迟复用 `time.NewTimer`；`local/runtime_fs.go` `writeFile` 合并单次 `os.Stat`；`pipeline/usecase/{validation,validation_artifacts,pipeline_helpers}.go` 消除重复解析、抽出 `validateFixedVersion` 消除值拷贝死回写、外提 `stageDefinitionsById`；`sqlc/service/status.go` `SetServiceCurrentDeployment` 未命中返回包裹 `repository.ErrNotFound`。
  - **前端（`OBS-01/06/10/11/21`）**：全仓 9 处 `<form>` 补齐 `novalidate`（58/58 零缺失）；`component-form/{runtime,storage}.ts` 清理死三元、复用 `validateDeviceFields`、对齐 `validateMountRow` 与 `buildMounts`；`views/application/` 拆分组件删除独立状态桶 `deletingComponent*`、对称清理删除弹窗关闭状态并补齐显式 `active` 守卫；`views/dns/` 移除冗余 `!loadError` 且 `selectZone` 显式先 `mutations.cancel()`；`views/environment/` 与 `components/environment/`（含 `D01` 闭环）为 `EnvironmentAccessDialog` / `EnvironmentBaseDialog` 补传 `:busy="busy"`、`operating` 关闭守卫与成功分支状态清理；`components/route/` `submit` 补齐卸载/切项目守卫且公网切内网自动回落失效 `letsencrypt_*` 模式。
- **首轮阻断缺陷闭环**：`D01`（`EnvironmentAccessDialog` 漏传 `:busy` 及 `useEnvironmentAccessActions` 缺 `operating` 守卫与成功清状态）已修复并补齐 `EnvironmentAccessDialog.test.ts` 与 `useEnvironmentAccessActions.test.ts` 轻量单测，二轮复验确认闭环。
- **独立门禁实测**：`git diff --check a78bb6bd`（exit 0）、`task check`（exit 0，`0 issues`）、`task test`（exit 0，Web **135 文件 / 458 用例** + Go `-tags=unit` 全绿）、全仓无缓存 `go test -count=1 ./cmd/... ./internal/... ./sql`（exit 0，`179.90s`，同源后端零改动）；前端 361 个源码文件保持 0 循环依赖、0 `utils -> stores`、0 反向导入、58/58 `<form novalidate>`。
- **剩余低优先级远期观察项（留待后续需求或 Wave B 演进，不阻塞交付）**：`OBS-02/03`（`PublishRoute` 内部再切分 / `ValidateGateway` 合并查询）、`OBS-07`（`ssh`/`local` 两处 10 行 `toDockerAuthCredentials` 映射保持不污染 `dockerauth`）、`OBS-12/13/15/18/19`（`pipeline`/`route`/`environment` 内部对称代码提炼与列表批量预取）、`OBS-16/17`（`pipeline` 写操作细粒度锁与轮询退避提示）。
