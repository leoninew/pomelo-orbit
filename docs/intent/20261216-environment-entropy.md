# Intent / 意图：environment-entropy

最后修改时间: 2026-12-16 17:52:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- `environment`（环境与多接入）领域刚完成 `000067_environment_multi_access` 结构改造，横跨 Proto、SQLC、Repository、Usecase、CLI、MCP 及前端表单与页面。
- 本轮单点聚焦 `environment` 领域做架构与代码熵减，解决多接入改造后遗留的隐式接口断言后门、重复目标解析与私钥解密、死契约/纯别名入口、高密度逻辑复制、测试 fake 碎片化以及前端表单与命令拼装重复，提升可维护性与契约清晰度，不改变对外业务语义。

## Scope / 范围

- **纳入本轮（P0 + P1）**：
  - **P0-1**：将 `EnvironmentAccessByTarget(...)` 正式纳入 `repository.EnvironmentStore`，移除 `environmentAccessTargetReader` 私有接口与运行时类型断言。
  - **P0-2**：消除 `AccessService.AcquireTerminal` 双倍目标解析与私钥解密、`AccessService.ActivateAccess` 重复鉴权查库及 `AccessService.List` 循环内空 `nodeId` 无效查询。
  - **P0-3**：删除零引用 Proto `EnvironmentAccessActivateReq` 并重生成 Go/TS 产物；移除无生产调用方的纯别名 `SaveTargetDefinitionForUser`（统一为 `SaveTargetDefinitionForHandover`），避免保存末尾重复鉴权与环境回查。
  - **P0-4**：收拢 `environment/usecase` 四处高密度复制（`PrepareSSH*` 初始化编排、`UpdateAccessForUser`/`upsertInitialization` SSH 字段合并与身份变更判定、4 处本地接入节点/平台归属校验、`localProbeDiagnostic`/`safeProbeDiagnostic` 统一用 `errors.As` 解包），并用 `strconv.Itoa` 替换 `defaultAccessName` 字符运算。
  - **P1-1**：前端抽取共享 SSH 初始化命令拼装模块供 `EnvironmentPage.vue` 与 `ProjectInitializationPage.vue` 复用；拆分 `environmentForm.ts` 的接入能力守卫与表单模型，去重 SSH 字段校验与本机预填逻辑。
  - **P1-2**：收拢 `environmentsvc` 包内 5 套局部 `EnvironmentStore` fake 为统一内存 fake 并补齐 `TargetMayBeShared` 纯单测；4 个 `*_integration_test.go` 共用建库初始化 helper。
  - **P1-3**：`SetEnvironmentNodeAccess` 改用 `UpdateEnvironmentNodeAccess :execrows` + 0 行时 `Insert` 消除先查后写；精简 `UpdateEnvironmentForUser` 更新后的多余 `environmentForProject` 回查。
- **明确不做（控制边界）**：
  - 不修改数据库表结构与已执行迁移 `000001`–`000068`。
  - 除删除零引用 `EnvironmentAccessActivateReq` 外，不改变对外 HTTP / MCP / CLI 契约语义。
  - 不合并 `TargetResolver`（部署/流水线强要求已 pin `HostKeyFingerprint`）与 `Service.resolveConnectionTarget`（交互终端允许首次 `ConfirmConnection` 再 pin）。
  - 不强行合并 `EnvironmentTargetFields.vue`（初始化向导）与 `EnvironmentAccessDialog.vue`（多接入弹窗）的 UI 模板。

## Acceptance criteria / 验收标准

- A01：`repository.EnvironmentStore` 显式声明 `EnvironmentAccessByTarget`，全仓不再存在 `environmentAccessTargetReader` 私有接口或运行时类型断言，`TargetMayBeShared` 在纯单测与集成测试中均受编译期契约保护。
- A02：`AccessService.AcquireTerminal` 单次完成目标解析、私钥解密与终端配额获取；`AccessService.List` 在 `nodeId == ""` 时不触发逐项目 DB 查询；`AccessService.ActivateAccess` 不重复执行项目成员鉴权与环境加载。
- A03：`proto/orbit/v1/environment/environment.proto` 及生成产物不再包含 `EnvironmentAccessActivateReq`；`environmentsvc.Service` 不再保留纯别名 `SaveTargetDefinitionForUser`；`SaveTargetDefinitionForHandover` 末尾不重复成员鉴权。
- A04：`PrepareSSH*`、SSH 字段合并、本地接入节点/平台校验、`probeDiagnostic` 与 `defaultAccessName` 均收拢至包内共享函数，且本地探测支持包装后的 `probeDiagnosticError`（`errors.As`）。
- A05：`SetEnvironmentNodeAccess` 通过 `:execrows` 更新回退插入减少先查后写往返；`environmentsvc` 包内测试 fake 与集成测试建库样板收拢完成。
- A06：前端 `EnvironmentPage.vue` 与 `ProjectInitializationPage.vue` 共用 SSH 初始化命令纯函数；`environmentForm.ts` 与接入能力守卫职责分离，无重复 SSH 校验/预填逻辑，不引入兼容重导出层，前端单测全绿零警告。
- A07：全量门禁 `task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql`、`web` 端 `format` / `lint:fix` / `typecheck` / `test` 及 `git diff --check` 全部通过。

## Workload and decomposition / 工作量与拆分

- 后端（Proto/SQLC/Repository/Usecase/Go 测试）与前端（`web/src/` 非生成组件、页面与单测）文件边界完全正交，拆为 `T01`（后端）与 `T02`（前端）并行实施，完成后由主责执行 `T03` 跨端集成审查与全量质量验证。

## Questions and decisions / 未决问题与决定

- **范围与控制边界确认**：频道 `0SHXCV9H8036B` 消息 `seq: 40` 给出 P0（4 项）、P1（3 项）及 4 条控制边界；用户在 `seq: 41` 明确答复「认可分析结果和控件边界，新开分支治理」。
- **目标分支与基线**：基于已合入 `feat/local-image-artifacts` 并提交推送流水线变量表修正后的主目录 `develop`（`ead054c4`），在 `D:/SourceCodes/mywork/pomelo-orbit` 新开分支 `refactor/environment-entropy` 治理。

## Risks and review / 风险与审查记录

- **风险**：
  - 将 `EnvironmentAccessByTarget` 加入 `repository.EnvironmentStore` 时，需确保包外嵌入 `repository.EnvironmentStore` 的单测 stub 不触发空指针调用；
  - 删除 `EnvironmentAccessActivateReq` 后需同步运行 `task proto` 更新 Go 与 TS 生成文件；
  - `T01` 修改 `web/src/gen/proto/orbit/v1/environment/environment.ts`（生成文件），`T02` 严禁触碰 `web/src/gen/` 以免并行冲突。
- **授权来源**：Conflua 频道 `0SHXCV9H8036B` `seq: 41`（用户 `0SHXCVD7000CA` 明确授权 SpecFlow 记录、新开分支、Lead 推进实现与验收）。
