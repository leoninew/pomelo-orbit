# T03 执行侧镜像推送与制品记录
最后修改时间: 2026-11-20 19:02:54

## Review status / 方案状态

Accepted，方案修订 2；T02 已接受。权威依据见[总计划](../../plan/20261120-image-registry.md)。

## Goal and acceptance / 目标与验收

交付 A03：阶段脚本成功且 image artifact 配置归档目标时，由执行器在构建所用 Docker daemon 对检查所得本地 image ID 打 `run-<runId>` tag 并推送。读取本次 push 返回的远端 digest；仅本地镜像检查成功不算归档成功。

- 本机和 SSH Linux/Windows 执行路径共享 application port，不把镜像层传回控制面。
- 使用临时、隔离 Docker config；登录密码只经 stdin，不在命令参数、日志、共享 daemon config、快照中出现，并在失败/取消路径清理。
- 运行制品能区分本地 image ID、远端 tag 和 digest。push 失败或无 digest 时阶段失败，不创建对应制品、不派生版本；其他已成功输出的制品记录保留。
- 外部 push 位于 DB 事务外；写 artifact 失败时明确报告远端副作用，不自动删除远端 manifest。重复执行同一 run 使用同一目标 tag。

## Inputs and eligibility / 输入与可开始条件

T02 accepted 的快照 publisher input contract 必须包括目标完整 image name、tag、credential ID。使用已有 credential decrypt 端口，不把明文放入 run options 序列化。

通过 `PipelineRunStore.PipelineRun` 读取本次运行的 `ArchiveTargets`，按 `StageId` 和 `ArtifactName` 匹配冻结的 `Host`、`Namespace`、`ImageName`、`Tag` 和 `CredentialId`；不要再查当前 Registry 或阶段配置。认证缺失时明确失败，不回退到别的凭据。为 T04 交付 digest 引用与其来源 Registry ID 的关联方式，不通过当前仓库配置反推。

## Scope and files / 范围与文件

后端 application executor/usecase/port、local runner、SSH runner、artifact model/schema/query/API mapper，以及对应单元/runner 协议测试；仅在所需时改 `web/src/views/pipeline_run/ArtifactDetail.vue` 显示远端 tag/digest。实现者负责真实文件变更，不包含真实私库 smoke test。

## Technical decisions / 技术设计

Runner 发布 API 接收 image ID、目标引用和短期认证输入，以容器/CLI 可用的非日志通道调用 Docker。Docker CLI push 的输出 digest 需要解析并严格作为本次产物结果；不以 tag 反查替代。

## Implementation outline / 实施安排

1. 在 pipeline run port 增加发布操作，local 和 SSH runner 实现 tag/login/push/logout。
2. executor 在 image artifact 收集流程接入推送，推送成功后保存结果；失败传播到 stage 完成状态。
3. 扩展 Artifact 持久化与 API 展示，保持旧本地 artifact 的读取语义。
4. 覆盖 push 成功/失败、取消清理、digest 缺失、多输出部分成功及版本派生门槛。

## Checks and delivery / 检查与交付

运行 application 单测、Docker runner 参数/协议测试和需迁移的持久化测试；检查敏感字符串未进入日志/持久化/命令行。记录 Linux/Windows 远端执行测试是否实际具备环境。交付由主责审查后才放行 T04。

## Risks / 风险

远端 Docker CLI 与本机实现能力差异；push 成功后 DB 失败属于无法原子回滚的外部副作用，需在错误中保留目标引用以支持人工核对。

## Reception and progress / 接收与进展

2026-11-20 19:05:18 +08:00，后端 `0S9KVKNA403D1` 接收 `T03-r2-20261120-190254`，方案修订 2，授权 `0S9KZ1T0C00RV`，基线 `77df7bf5996b9896dea84f115952be3230ca2425` + T01/T02 accepted 共享差异。

已分配 `T03-r2-20261120-190254` 给后端成员 `0S9KVKNA403D1`，用户授权 `0S9KZ1T0C00RV`，基线为 `77df7bf5996b9896dea84f115952be3230ca2425` + T01/T02 accepted 共享差异。后端先在本节登记接收，再改 Go、SQL、Proto 和生成文件；如需非生成前端展示变更，先回报主责协调，不自行扩大写入范围。交付在本 task 记录后发频道；不实施 T04，不连接真实私库。

## Delivery and review / 交付与审查

尚无交付。
