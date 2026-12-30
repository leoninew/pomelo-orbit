> 已归档（历史追溯）：本草案已由 [20261230-artifact-registry-first-class.md](../../../intent/20261230-artifact-registry-first-class.md) 取代，不再作为现行设计或验收依据。

# Intent / 意图：CD 环境制品仓库拉取凭据与部署鉴权

最后修改时间: 2026-12-30 12:02:00

## Review status / 审查状态

Superseded (Archived)

## Background and goals / 背景与目标

- 现状（基线 `e4e13827`，承接 [20261215-registry-based-artifacts](../archive/specflow/intent/20261215-registry-based-artifacts.md) 与历史 [20261120-image-registry](../archive/specflow/intent/20261120-image-registry.md) 的 T04 规划）：CI 侧已具备全局制品仓库登记、托管镜像推送与基于制品仓库的制品记录沉淀能力，但 CD 部署侧仍未支持为项目环境配置私有制品仓库的拉取身份，也未在部署期自动执行隔离 `docker login` 拉取。私有仓库中的构建产物跨主机或无缓存部署时仍依赖宿主机手工预先登录。
- 目标：在不改变部署人员“选择应用版本与项目环境即可部署”使用体验的前提下，为项目环境建立与全局制品仓库的只读拉取凭据绑定能力，并在本机与 SSH（Linux/Windows）部署执行期使用短期、隔离的 Docker config 完成私有镜像拉取并在所有退出路径清理，闭环 `CI 推送 → 制品仓库沉淀 → 版本派生 → CD 私有镜像鉴权部署` 全链路。
- 原则：直接实现当前设计，不添加新旧双轨兼容层；不修改已执行的数据库迁移；拉取凭据与流水线推送凭据保持配置隔离，不隐式借用制品仓库上的推送凭据；明文秘密不得进入命令行参数、部署日志、运行快照或宿主机持久化 `~/.docker/config.json`。

## Scope / 范围

- **纳入本轮**：
  - **环境级拉取凭据绑定模型与迁移（SQLite / MySQL / PostgreSQL）**：
    - 为项目 `environment` 增加与全局 `artifact_registry` 的拉取凭据关联表，按 `(environment_id, artifact_registry_id)` 唯一约束，复用全局 `type='registry'` 凭据（外键保护，支持同一环境为多个不同制品仓库分别绑定拉取凭据）。
    - 提供对应的 HTTP API、Proto 契约、环境详情读写与 MCP 配置工具（读写仅传凭据 ID，不暴露明文秘密）。
  - **部署期仓库匹配与隔离拉取执行（本机 + SSH Linux/Windows）**：
    - 在部署执行阶段，根据目标版本各组件镜像的制品仓库归属（基于仓库制品关联，并按规范化 Registry Host 匹配当前环境已绑定的制品仓库，覆盖手工填写的私有镜像地址），解析本次部署所需的拉取凭据集合。
    - 在实际执行 Docker Compose 拉取/启动的本机或 SSH（Linux/Windows）主机上，创建单次部署专用的临时隔离 Docker config 目录，对涉及的各 Registry Host 通过 stdin 依次登录（多 host 共存不互相覆盖），通过受控环境变量/参数作用于本次部署，并在成功、失败或取消的全路径彻底清理临时目录。
    - 保持部署过程独立于当前流水线配置，历史版本回滚仍按版本内镜像地址与当前环境的拉取凭据完成拉取。
  - **前端环境配置界面（`web/src`）**：
    - 在项目环境页面增加「制品仓库拉取凭据」配置区域，支持为当前环境新增、修改与解除制品仓库拉取凭据绑定（仅选择全局 `type='registry'` 凭据）。
- **非目标**：
  - 隐式复用制品仓库上登记的流水线推送凭据执行部署拉取。
  - 改变应用版本或手工镜像的部署入口流程，或强制将版本镜像切换为 `@sha256:...` digest 引用。
  - 跨隔离仓库镜像晋级、托管自建 Registry 服务或项目级全局仓库 ACL。

## Acceptance criteria / 验收标准

- A01 环境拉取凭据配置与隔离：三库迁移及 SQLC/Proto/HTTP/MCP 契约通过；项目管理员可在项目环境为多个全局制品仓库分别绑定或解绑 `type='registry'` 拉取凭据；删除仍被环境拉取绑定引用的凭据或制品仓库时返回明确冲突提示；未绑定环境拉取凭据时不会隐式借用制品仓库的推送凭据。
- A02 部署期多仓库隔离认证与清理：本机及 SSH（Linux/Windows）部署执行器根据待部署版本镜像解析所需制品仓库拉取凭据，在单次部署的临时隔离 Docker config 中通过 stdin 完成单个或多个 Registry Host 登录并执行拉取/启动；无论部署成功、失败或取消，临时配置目录均被清理，且不修改宿主机全局 `~/.docker/config.json`，命令参数与日志不泄露明文密码。
- A03 兼容性与回滚独立性：部署仅依赖应用版本与当前环境拉取凭据，不读取当前流水线配置；公开镜像、手工填写镜像与已推送私库镜像的部署与历史版本回滚均正常工作。
- A04 前端配置与质量验证：项目环境页面完整支持制品仓库拉取凭据的查看、绑定、修改与移除；`task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql` 与前端 `corepack pnpm lint:fix`、`corepack pnpm typecheck` 全部通过。

## Workload and decomposition / 工作量与拆分

- 前置依赖：建议在 [20261215-registry-based-artifacts](../archive/specflow/intent/20261215-registry-based-artifacts.md) 落地后推进，直接复用其仓库制品归属与规范化 Registry Host 约定。
- 涉及环境模型迁移、部署执行器（本机/SSH Compose 认证上下文）、环境配置 UI 与 MCP，进入 Plan 阶段后可按写入边界拆为：
  - `T01`（后端迁移、环境拉取凭据 CRUD、Proto/SQLC 契约与 MCP）
  - `T02`（部署期仓库匹配与本机/SSH 临时隔离 Docker config 拉取执行）
  - `T03`（前端项目环境拉取凭据管理 UI）
  - `T04`（集成审查与全量质量验证）

## Questions and decisions / 未决问题与决定

- 已定边界：单独作为下一期独立 SpecFlow 意图推进，与「制品记录过渡到基于制品仓库的实现」解耦，避免单轮变更面过大（频道 `0SGBMEFXR02HR` `seq: 7`）。
- 进入 Plan 前待确认事项：
  1. 当同一项目环境绑定拉取凭据时，是否允许管理员在下拉框中显式复用与推送相同的 `type='registry'` 凭据（仍要求环境侧显式绑定、不做隐式继承），还是限制必须选择不同的凭据记录？
  2. 当版本组件为手工填写私有镜像地址（无 `artifact_id` 血缘）时，是否确认按镜像的规范化 `host`（及可选 `namespace` 最长前缀）匹配当前环境已绑定的制品仓库拉取凭据？

## Risks and review / 风险与审查记录

- 确认与授权来源：Conflua 频道 `0SGBMEFXR02HR` 用户消息 `seq: 7`（采纳拆分为 2 组意图文档的意见），承接历史 `docs/archive/specflow/intent/20261120-image-registry.md` 中尚未实施的 T04 目标。
- 风险与关注点：
  - 本机与 SSH（Linux/Windows）上为 `docker compose` 注入临时 `DOCKER_CONFIG`（或 `--config`）时，需兼顾 Compose 插件与远程环境路径转义，并确保异常中断与超时取消路径均能清理临时目录。
  - 若同一环境配置了指向同一 `host` 但不同 `namespace` 的多个制品仓库，需在 Plan 阶段明确凭据冲突检测或按 host 去重约束。
  - 真实无缓存 SSH 主机私有仓库拉取验证依赖外部环境，若验证时不可用需如实标为未运行，不以单测替代真实环境联调。
