# 计划：流水线镜像制品仓库
最后修改时间: 2026-11-20 20:23:13

审查状态：Accepted。依据：[意图与验收](../intent/20261120-image-registry.md)。方案修订：2。权威协调根：`D:/SourceCodes/mywork/pomelo-orbit`；仲裁：本频道主责人。阶段授权：用户消息 `0S9KZ1T0C00RV` 要求统筹并推进任务兑现，授权接受本计划、按 DAG 实施并运行局部检查；整体 Verification 完成后汇报。

## 技术决策

- **资源位置**：在“持续集成 → 制品仓库”管理独立的全局 Registry 资源，与全局代码仓库并列。资源包含名称、Registry host、默认命名空间、推送凭据 ID。复用已有全局共享 `registry_token` 凭据；沿用现有代码仓库与凭据的跨项目共享模型，不增设项目 ACL。环境中的拉取凭据单独绑定。
- **凭据格式**：`registry_token` 的明文格式定为 `username:password`。调用 Docker 时通过 stdin 登录，秘密不放入命令参数、日志、运行快照或新持久化副本。
- **输出归属**：共享阶段模板声明 `docker_image` 输出及本地镜像引用；项目流水线逐输出选择 Registry 和目标镜像名。此配置与现有 `component_name` 映射分开，纯 CI 可只归档不派生应用版本。
- **快照与 tag**：创建运行快照时解析并固定 Registry host、namespace、镜像名、Credential ID；秘密不快照。目的 tag 使用 `run-<runId>`，输出目标组合必须唯一；修改 Registry 配置只影响新建快照。
- **运行制品与版本**：有归档目标时，artifact 保存本地 image ID、目标 tag 与远端 digest。映射组件的镜像使用 `host/namespace/name@sha256:…`；未归档输出保持现有本地引用。只在推送和制品记录成功后允许派生版本。
- **部署身份**：每个项目 Environment 可为 Registry 绑定独立的只读 `registry_token` 凭据。实际执行 Docker/Compose 的本机或 SSH 主机使用短期、隔离的 Docker config 登录与拉取，并在所有退出路径清理。部署只选版本和 Environment，不访问当前流水线配置。外部 Registry 的保留策略负责保存仍被历史版本引用的 manifest。
- **职责与边界**：沿现有 Proto → HTTP handler → application usecase → repository/bootstrap 以及 web API/view 组织。推送网络操作位于短数据库事务之外；执行器按本次 image ID 发布，避免从可变 tag 再解析镜像。

## 实施步骤

1. T01 新增全局制品仓库 CRUD、凭据关联和管理界面。
2. T02 扩展应用流水线的镜像输出绑定、校验、模板更新合并与运行快照。
3. T03 扩展本机/SSH runner 的镜像 tag/push 能力，持久化目标和 digest。
4. T04 环境关联读取凭据，在部署执行环境安全登录并按 digest 部署。
5. T05 测试成员按固定命令运行项目检查并记录结果，不修改实现或临时扩展测试范围。

## 修改范围与任务定义

| ID | 任务文档 | 直接前置任务与要求 | 预期交付与验收 | 意图验收归属 |
|---|---|---|---|---|
| T01 | [全局仓库资源](../task/20261120-image-registry/T01-registry.md) | 无 | 全局 Registry 持久化/API/UI，复用写凭据 | A01 |
| T02 | [流水线输出绑定](../task/20261120-image-registry/T02-binding.md) | T01 accepted；API、模型和生成客户端可用 | 项目流水线绑定输出，运行快照固定目的地 | A02 |
| T03 | [执行侧镜像推送](../task/20261120-image-registry/T03-publish.md) | T02 accepted；快照推送输入契约可用 | 同 daemon 推送并记录远端 digest | A03 |
| T04 | [版本部署拉取](../task/20261120-image-registry/T04-deploy.md) | T03 accepted；artifact digest/image ref 契约可用 | 环境独立拉取认证、版本 digest 部署 | A04 |
| T05 | [确定性质量检查](../task/20261120-image-registry/T05-checks.md) | T01–T04 accepted，集成代码基线可读 | 执行固定质量命令并留下结果 | A01–A04 检查证据 |

DAG 与批次：T01 → T02 → T03 → T04 → T05，每批一个节点。T01/T02/T04 由后端和前端协作，后端拥有 Proto、Go、SQL 和生成文件，前端拥有 `web/src` 非生成文件。各节点不并行改写共享契约；主责人负责审查、集成和放行。

## 协调信息

- 方案修订：2。
- 权威协调根：`D:/SourceCodes/mywork/pomelo-orbit`（Conflua channel workingPath）。
- 仲裁会话：当前主责会话；仅主责维护分配、状态、阶段授权与审查。
- 阶段授权：用户消息 `0S9KZ1T0C00RV` 要求兑现；T01、T02 已接受，本批仅放行 T03。

## 执行登记

| ID | 执行状态 | 执行者 | 分配编号 | 工作基线 / 交付位置 | 仲裁结论 / 当前阻塞 |
|---|---|---|---|---|---|
| T01 | accepted | 后端、前端 | `90c1259f-9384-4e73-8e30-1a0da2391008` | `77df7bf5996b9896dea84f115952be3230ca2425` + [T01 交付差异](../task/20261120-image-registry/T01-registry.md) | 前端返工 `0S9M6MD8G03S5` 与后端 `0S9M7ASPG00S9` 已提交并通过联合复审 |
| T02 | accepted | 后端、前端 | `T02-r2-20261120-183526` | `77df7bf5996b9896dea84f115952be3230ca2425` + T01 已接受差异 + [T02 交付差异](../task/20261120-image-registry/T02-binding.md) | 前端 `0S9M9K1GR01H8`、后端 `0S9MD219M00XN` 联合审查通过；主责复跑定向回归、全量 Go 和 `task check` 通过 |
| T03 | running | 后端 | `T03-r2-20261120-190254` | 同上 T02 accepted 共享工作区；[T03](../task/20261120-image-registry/T03-publish.md) | 后端已按有效编号、修订和基线登记接收；执行侧推送与制品记录实施中，T04 不放行 |
| T04 | unassigned | 无 | 无 | 无 | 等待 T03 accepted |
| T05 | unassigned | 无 | 无 | 无 | 等待 T04 accepted |

分配历史（依据用户消息 `0S9KZ1T0C00RV`）：

- 2026-11-20 18:02:16，T01，`90c1259f-9384-4e73-8e30-1a0da2391008`，后端与前端，启动全局仓库资源实施。
- 2026-11-20 18:35:26，T02，`T02-r2-20261120-183526`，后端与前端，T01 通过后实施输出绑定。
- 2026-11-20 19:02:54，T03，`T03-r2-20261120-190254`，后端，T02 通过后实施执行侧推送和制品记录。

准备阶段文档检查由测试成员完成并经主责核对（回报 `0S9KXSAGG02ER`，计划基线 2026-11-20 17:40:36）：五个链接有效，A01–A04 一一覆盖；未改文件、未连接私库。测试成员承担 T05 固定检查，不承担用例推理。

局部检查由各实施任务负责；T05 执行 `task check`、`task test`、`go test ./cmd/... ./internal/...`，记录实际结果，失败只报告不修复。真实 Registry 和无缓存 SSH 联调不属于 T05 固定检查。整体 Verification 另按阶段要求执行同一运行串联 A01–A04，并在可用的无缓存 SSH 主机验证私库拉取、tag 改动后的旧版本回滚。

停止新增推送可解除未来输出绑定；不回写历史版本、不自动删除已推送镜像或逆改迁移。
