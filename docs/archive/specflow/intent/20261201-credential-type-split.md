# Intent / 意图：凭据两级分类模型拆分

最后修改时间: 2026-12-01 23:22:30

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- 现状（提交 `c9861021` 及未提交的 `20261120-image-registry` 工作区变更）：`repository_credential` 表、Go Model、Proto 与 HTTP API 只有单个扁平 `type` 字段，混装了凭据大类与具体来源/认证方式（`github_token`、`gitee_token`、`gitea_token`、`git_ssh`、`registry_token`）。前后端与 SQL 各自维护 `usage <-> type` 映射表，导致接口查询参数（`?usage=`）与存储/返回字段割裂、扩展困难、表单与导入结构不一致。
- 目标：将凭据正式拆分为两级分类字段——一级 `type` 表示凭据大类（Git 仓库凭据 `git`、容器仓库凭据 `registry`），二级 `subtype` 表示具体来源或子类（当前 Git 凭据划分 `github_token` / `gitee_token` / `gitea_token` / `git_ssh`，容器仓库凭据无子类即 `""`）。
- 原则：直接落地当前设计，不保留旧 `usage` 参数、`registry_token` 扁平值或新旧双轨兼容层；不修改已执行的数据库迁移（`000001`–`000057`）。

## Scope / 范围

- 凭据全链路两级分类改造：三库迁移 `000058_credential_type_split`、`sql/schema`、SQLC 查询与仓储、Model、Proto、HTTP Handler、Usecase、流水线 Git 执行器与前端凭据/仓库页面及选择器（拆分提交时，`000059_artifact_registry` 与 `000060_pipeline_archive_binding` 置于下一提交）。
- 删除旧手册 `docs/handbook/guides/repository-credentials.md` 并清理文档站死链，由本组 SpecFlow 文档承载凭据两级模型定义、格式约定、安全边界与迁移 `060` 升级核查说明。
- 非目标：不实现 `git_ssh` 流水线执行能力，不改变环境 SSH 密钥（`environment_credential`）归属，不新增项目级凭据 ACL，不推进 `20261120-image-registry` 其余未完阶段（T03 推送/T04 部署）。

## Acceptance criteria / 验收标准

- A01 数据模型与迁移：`repository_credential` 新增 `subtype` 列（`NOT NULL DEFAULT ''`），迁移 `000058_credential_type_split` 在 SQLite/PostgreSQL/MySQL 上可无损回填历史全局凭据（`github_token`/`gitee_token`/`gitea_token`/`git_ssh` → `type='git', subtype=原值`；`registry_token` → `type='registry', subtype=''`），保留原有 ID、密文、时间戳与外键绑定，且 `down` 迁移可完整回滚至 `057`。
- A02 后端契约与业务隔离：Proto 与 HTTP API 统一暴露 `type` 与 `subtype`，列表筛选使用 `?type=git|registry`，导出/导入包含 `subtype`（版本 `"2.0"`）；`git` 凭据要求合法 `subtype`，`registry` 凭据要求 `subtype == ""` 且内容为 `username:password`（不含 `\r\n\x00`）；代码仓库绑定与流水线 Git 执行仅接受 `type = 'git'`（执行器按 `subtype` 分发），制品仓库仅接受 `type = 'registry'`；删除仍被代码仓库或制品仓库引用的凭据返回冲突；凭据接口请求/响应体继续不记录到 HTTP 日志。
- A03 前端与文档：`web/src` 凭据列表、详情、创建/编辑/导入表单、Git 仓库凭据选择器和制品仓库页面均直接消费 `type` 与 `subtype`，不再反向推导 `usage`；类型展示文案为「代码仓库」（`git`）与「容器仓库」（`registry`）；`registry` 创建/编辑不展示无效的置灰子类输入框；导入与创建结构统一；凭据详情页的凭据内容使用已有 `SensitiveValue` 控件（默认 mask 脱敏，点击眼睛图标切换显示）；制品仓库详情使用独立路由与详情页（`/artifact-registry/:id`，参考代码仓库/凭据详情页布局，编辑采用弹窗处理）；不做 UI 组件测试；`docs/handbook/guides/repository-credentials.md` 已删除且无文档死链。
- A04 质量验证：`task check`、`task test`、`go test ./cmd/... ./internal/... ./sql` 全部通过；不新增 UI 组件测试、不新增集成测试、不编写反向断言，仅保留正向核心流程单测与 SQLite 内存迁移测试。

## Workload and decomposition / 工作量与拆分

- 涉及共享工作区内的数据库迁移、Proto/SQLC 生成代码、Go 后端、前端 UI 及大量测试文件，按依赖与写入边界拆为 4 个子任务：
  - `T01`（后端契约与业务实现）：迁移、Schema、SQLC、Proto 生成及 Go 业务代码。
  - `T02`（前端 UI 与单测）：等待 `T01` 生成 TS Proto 后实施。
  - `T03`（后端单测、集成与迁移测试）：与 `T02` 并行，等待 `T01` 完成后适配并补强全部 Go 测试。
  - `T04`（确定性质量检查）：等待 `T02`、`T03` 全部接受后运行固定质量门禁。

## Questions and decisions / 未决问题与决定

- 两级字段命名：一级用 `type`（`git` / `registry`），二级用 `subtype`（Git 为 `github_token` / `gitee_token` / `gitea_token` / `git_ssh`；容器仓库当前为 `""`）。
- 基线处理：已将 `wh-zl-wangm25` 未提交的 `20261120-image-registry` 变更推至 `gitee` 临时分支 `wip/image-registry-sync`（`f95dcadf`）并 cherry-pick 至本机工作区，在统一基线上替换未发布的 `000060` 迁移并同步适配 `artifact_registry`。
- 凭据格式与安全边界：
  - `git` / `github_token`：GitHub 令牌，支持 HTTPS Git。
  - `git` / `gitee_token`、`gitea_token`：`用户名:令牌`，支持 HTTPS Git。
  - `git` / `git_ssh`：SSH 私钥，可保存但当前流水线不支持用其取源码；环境 SSH 密钥与仓库凭据分开配置。
  - `registry` / `""`：`用户名:密码`（密码也可为仓库访问令牌，首个冒号后原样保存），仅用于容器/制品仓库，不用于 Git 认证；旧 `registry_token` 若仅保存裸令牌，更新或使用前需改为 `用户名:密码`。
  - 详情页凭据内容默认 mask 遮罩、支持点击眼睛切换查看原值；导出文件包含解密后的明文秘密，需按秘密保管且仅导入可信文件；删除记录不会撤销外部服务令牌。

## Risks and review / 风险与审查记录

- 授权来源：Conflua 频道 `0SD6XX17003XK` 用户消息 `seq: 1`（指出模型问题）、`seq: 5`（授权临时分支同步并 pick 拆分）、`seq: 6`/`seq: 7`（授权架构统筹派发、审查与验收）、`seq: 9`（要求删除 `docs/handbook/guides/repository-credentials.md` 并改写为 SpecFlow 文档）、`seq: 19`（要求凭据详情恢复 `SensitiveValue` 默认 mask + 眼睛切换显示）、`seq: 22`（`git` 文案改为「代码仓库」）、`seq: 24`（不做 UI 测试）、`seq: 27`（制品仓库独立详情页路由）、`seq: 36`（不做集成测试，不做反向断言）。
- 风险：已有生产/测试库升级 MySQL 迁移 `060` 时，若历史 `repository.git_credential_id` 存在悬空引用，外键创建会失败；需在升级前执行计划文档中的只读核查 SQL。
