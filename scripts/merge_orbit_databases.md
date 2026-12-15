# Orbit 双库合并脚本手册

将两套 PostgreSQL 中的 Orbit 业务数据按最后操作时间合并并写回两边。覆盖全部全局 CI 资源（`repository`、`repository_credential`、`artifact_registry`、模板 `pipeline`、`pipeline_stage`、`pipeline_stage_reference`）以及全部项目或单个项目的 CI/CD 业务数据与关联。

## 边界与裁决规则

- **不搬运非数据库资源**：仅同步 PostgreSQL 业务数据，不搬运磁盘工作区或 Docker 镜像。
- **按库保留环境配置**：`environment` 本体、`environment_access`、`environment_node_access` 与 `environment_credential` 各自原样保留，不在两库间同步（当同名项目两侧 `environment.id` 需要对齐时，仅就地更新本侧保留记录的 `environment_id` 引用）。
- **不合并账号与权限表**：`user`、`user_role`、`role`、`role_permission`、`permission`、`login_history`、`mcp_access_token`、`schema_migrations` 排除在外。
- **按最后操作时间裁决**：不依赖部署、流水线运行或后台任务的当前状态；每条记录依次取 `updated_at`、`finished_at`、`started_at`、`created_at` 中首个非空时间。时间相同且内容不同则阻断。`version`、`service`、`gateway_config`、`pipeline`、`pipeline_run` 的关联子配置（如 `pipeline_run_output`）随胜出父记录整体选取；仓库制品记录 `registry_artifact` 生命周期独立于 `pipeline_run`，按自身主键合并并保留已删除运行的历史溯源快照。
- **Schema 一致性检查**：仅比对 `public.schema_migrations`（要求两边版本一致且无 `dirty` 标记），不做完整索引/DDL 比对。
- **凭据按库重加密**：两库可共用或各自使用独立的 `POMELO_ORBIT_JWT__SECRET_KEY`（Fernet 密钥）。合并时仅在内存用胜出方密钥解密 `repository_credential.encrypted_data` 并按对端密钥重加密写回，明文不写入终端输出、日志或 JSON 报告。

## 前置条件

在仓库根目录执行，需要：

- `dbtalk` 在 `PATH` 中，且 `.env`（或进程环境）已配置两侧 `DBTALK_DSN_*`；
- `uv`（推荐，脚本内置 PEP 723 元数据自动提供 Python ≥3.12 与 `cryptography`），或已安装 `cryptography` 的 Python ≥3.12；
- 使用 `--no-dry-run` 执行合并且存在落后库需要自动升级时，需要本机 `go` 工具链（内部调用 `go run ./cmd/migrate`）。

> 严禁在命令行参数、日志、报告或聊天记录中打印真实 DSN、密码或 Fernet 密钥。

## 标准操作流程（推荐）

绝大多数场景只需要两条命令：先默认 dry-run 做只读预检与预览，确认无阻塞后传入 `--no-dry-run` 一键执行全流程。

### 第 1 步：只读预检与合并预览（默认 dry-run，不写库）

```bash
uv run scripts/merge_orbit_databases.py run \
  --left-dsn-env DBTALK_DSN_LEFT_POSTGRES_ORBIT \
  --right-dsn-env DBTALK_DSN_RIGHT_POSTGRES_ORBIT \
  --key-env-file .env.development
```

脚本按顺序执行 `[1/2] Preflight check` 与 `[2/2] Generate merge plan`，终端 `stderr` 打印步骤进度，`stdout` 默认输出人类可读摘要（追加 `--json` 可输出结构化 JSON）：

- 若存在任何前置阻塞（网络超时、密码鉴权失败、连到同一实例、迁移版本落后、密钥无法解密等），命令返回退出码 `1`，并在输出中列出每项阻塞原因与建议操作（`--json` 模式对应 `blockers` 数组）。
- 若仅提示 `migration_mismatch` 或 `migration_behind_repo`，说明需要升级落后库，第 2 步传入 `--no-dry-run` 时会自动升级。
- 若状态为 `ready`，核对变更表详情与按库保留表变更（`environment` / `environment_access` / `environment_node_access` / `environment_credential` 变更数应为 0，除非两侧同项目的 `environment.id` 需要对齐）。

### 第 2 步：一键执行迁移对齐、合并与核验

```bash
uv run scripts/merge_orbit_databases.py run \
  --left-dsn-env DBTALK_DSN_LEFT_POSTGRES_ORBIT \
  --right-dsn-env DBTALK_DSN_RIGHT_POSTGRES_ORBIT \
  --key-env-file .env.development \
  --no-dry-run
```

默认不执行自动备份；如需在写库前自动备份两库，追加 `--backup` 参数：

```bash
uv run scripts/merge_orbit_databases.py run \
  --left-dsn-env DBTALK_DSN_LEFT_POSTGRES_ORBIT \
  --right-dsn-env DBTALK_DSN_RIGHT_POSTGRES_ORBIT \
  --key-env-file .env.development \
  --no-dry-run \
  --backup
```

脚本默认按固定顺序执行 5 个步骤（传入 `--backup` 时为 6 步；进度输出到 `stderr`，`stdout` 默认输出人类可读摘要，传入 `--json` 输出完整 JSON 摘要）：

1. `[1/5] Preflight check`：探测两侧 TCP、数据库鉴权、PostgreSQL 实例指纹（`system_identifier`）、`schema_migrations` 版本与凭据解密能力。
2. `[2/5] Migrate lagging database(s)`：仅在传入 `--no-dry-run` 且有库落后于仓库 `sql/migration/postgres/` 最新迁移时，运行 `go run ./cmd/migrate` 升级落后库（服务端未启用 SSL 时自动附加 `sslmode=disable`）。
3. `[3/5] Generate merge plan`：生成完整合并方案与审计报告，写入 `<work-dir>/<scope>.plan.json`。
4. `[4/5] Apply merge plan`：对需要变更的库先执行事务回滚演练，再逐库单事务提交并回读校验，结果写入 `<work-dir>/<scope>.plan.execution.json`。
5. `[5/5] Verify merged state & credentials`：独立重读两库并按解密后明文哈希比对 `repository_credential`，结果写入 `<work-dir>/<scope>.verify.json`。

传入 `--backup` 时，脚本会在**首次写库前**自动调用 `dbtalk postgres dump` 备份两侧数据库到 `<work-dir>/backups/<side>-<timestamp>.dump` 并校验非空（需要升级迁移时位于迁移之前，无需迁移时位于 `plan` 通过之后、`apply` 之前）。`--backup` 需与 `--no-dry-run` 配合使用。

验收标准（查看终端摘要，或传入 `--json` 检查结构化字段）：

- 命令退出码为 `0` 且状态为 `ok`（`--json` 对应 `status == "ok"`）；
- `apply` 两侧均为 `verified`，核验差异数均为 `0`（`--json` 对应 `apply.sides` 与 `apply.verification_differences_count`）；
- 业务表一致且无非预期差异表（`--json` 对应 `verify.business_identical == true` 且 `verify.unexpected_different_tables == []`）；
- 按库保留差异表仅允许出现 `environment` / `environment_access` / `environment_node_access` / `environment_credential`（`--json` 对应 `verify.preserved_different_tables`）；
- 两侧凭据解密成功且失败数为 `0`（`--json` 对应 `verify.credentials_decrypted` 两侧 `failed == 0` 且 `decrypted == encrypted`）。

## 两侧使用不同密钥或单项目合并

两套实例使用各自独立的 `POMELO_ORBIT_JWT__SECRET_KEY` 时，按侧分别传入 dotenv 文件或进程环境变量名：

```bash
# 按文件指定各自密钥（读取文件中的 POMELO_ORBIT_JWT__SECRET_KEY）
uv run scripts/merge_orbit_databases.py run \
  --left-dsn-env DBTALK_DSN_LEFT_POSTGRES_ORBIT \
  --right-dsn-env DBTALK_DSN_RIGHT_POSTGRES_ORBIT \
  --left-key-env-file /path/to/left.env \
  --right-key-env-file /path/to/right.env

# 或按进程环境变量名指定
uv run scripts/merge_orbit_databases.py run \
  --left-dsn-env DBTALK_DSN_LEFT_POSTGRES_ORBIT \
  --right-dsn-env DBTALK_DSN_RIGHT_POSTGRES_ORBIT \
  --left-key-env LEFT_ORBIT_KEY \
  --right-key-env RIGHT_ORBIT_KEY
```

仅合并单个项目（同时统一全部全局 CI 资源）时传入 `--project-code <code>` 或 `--project-name <name>`（以下示例为执行模式；去掉 `--no-dry-run` 即为预览）：

```bash
uv run scripts/merge_orbit_databases.py run \
  --left-dsn-env DBTALK_DSN_LEFT_POSTGRES_ORBIT \
  --right-dsn-env DBTALK_DSN_RIGHT_POSTGRES_ORBIT \
  --key-env-file .env.development \
  --project-code orbit.think.preflite.cn \
  --no-dry-run
```

> 若单项目模式下发生全局 CI 资源 ID 重映射且被库内其他项目引用，审计会阻断并提示改用默认的 `--all-projects`。

## 分步子命令

需要单独执行或排查某一阶段时，可直接调用子命令：

| 子命令 | 作用 | 是否写库 |
| --- | --- | --- |
| `check` | 只读预检：TCP、鉴权、实例指纹、迁移版本、凭据解密与关键表行数 | 否 |
| `backup` | 使用 `dbtalk postgres dump` 备份两侧数据库到 `--output-dir` | 否 |
| `plan` | 生成并审计合并方案 JSON，输出逐表增删改摘要 | 否 |
| `apply` | 对 `--plan` 执行回滚演练、单事务提交与回读核验（一侧成功一侧失败时重跑相同命令即可续接） | 是 |
| `verify` | 独立核验两库业务表一致性与凭据解密结果 | 否 |
| `run` | 串联 `check -> [backup] -> [migrate] -> plan -> apply -> verify` | 默认 dry-run 否；传 `--no-dry-run` 是 |

分步示例：

```bash
uv run scripts/merge_orbit_databases.py check \
  --left-dsn-env DBTALK_DSN_LEFT_POSTGRES_ORBIT \
  --right-dsn-env DBTALK_DSN_RIGHT_POSTGRES_ORBIT \
  --key-env-file .env.development

uv run scripts/merge_orbit_databases.py backup \
  --left-dsn-env DBTALK_DSN_LEFT_POSTGRES_ORBIT \
  --right-dsn-env DBTALK_DSN_RIGHT_POSTGRES_ORBIT

uv run scripts/merge_orbit_databases.py plan \
  --left-dsn-env DBTALK_DSN_LEFT_POSTGRES_ORBIT \
  --right-dsn-env DBTALK_DSN_RIGHT_POSTGRES_ORBIT \
  --key-env-file .env.development \
  --output data/orbit-db-merge/all.plan.json

uv run scripts/merge_orbit_databases.py apply \
  --left-dsn-env DBTALK_DSN_LEFT_POSTGRES_ORBIT \
  --right-dsn-env DBTALK_DSN_RIGHT_POSTGRES_ORBIT \
  --key-env-file .env.development \
  --plan data/orbit-db-merge/all.plan.json

uv run scripts/merge_orbit_databases.py verify \
  --left-dsn-env DBTALK_DSN_LEFT_POSTGRES_ORBIT \
  --right-dsn-env DBTALK_DSN_RIGHT_POSTGRES_ORBIT \
  --key-env-file .env.development \
  --output data/orbit-db-merge/all.verify.json
```

## 参数参考

| 参数 | 适用命令 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `--left-dsn-env` / `--right-dsn-env` | 全部 | 无（必填） | `.env` 或进程环境中已有的 `DBTALK_DSN_*` 变量名 |
| `--cwd` | 全部 | 当前目录 | `dbtalk` 读取 `.env` 及查找 `sql/migration/postgres/` 的目录 |
| `--key-env-file` | 全部 | 无 | 两侧共用的 dotenv 文件路径，读取其中的 `POMELO_ORBIT_JWT__SECRET_KEY` |
| `--left-key-env-file` / `--right-key-env-file` | 全部 | 无 | 两侧各自的 dotenv 文件路径，覆盖 `--key-env-file` |
| `--key-env` | 全部 | 无 | 两侧共用的进程环境变量名（存放 Fernet 密钥） |
| `--left-key-env` / `--right-key-env` | 全部 | 无 | 两侧各自的进程环境变量名，覆盖 `--key-env` |
| `--json` | 全部 | 关闭 | 以原始 JSON 形式输出摘要（默认输出人类可读文本） |
| `--all-projects` / `--project-code` / `--project-name` | `plan`、`verify`、`run` | `--all-projects` | 合并范围；单项目模式同时统一全部全局 CI 资源 |
| `--output` | `plan`、`verify` | `data/orbit-db-merge/all.{plan,verify}.json` | 完整 JSON 报告路径 |
| `--output-dir` / `--tag` | `backup` | `data/orbit-db-merge/backups` / 当前时间戳 | 备份目录与文件时间标签 |
| `--plan` | `apply` | 无（必填） | 已生成的方案 JSON 路径 |
| `--work-dir` | `run` | `data/orbit-db-merge` | 方案、执行记录、核验报告与可选备份的输出目录 |
| `--no-dry-run` | `run` | 关闭（默认 dry-run） | 执行迁移对齐（如有落后库）、合并写入与最终核验 |
| `--backup` | `run` | 关闭 | 写库前先调用 `dbtalk postgres dump` 备份两侧数据库到 `<work-dir>/backups/`（需与 `--no-dry-run` 同用） |

## 常见阻塞码与处理

`check` 与 `run` 在失败时会给出结构化阻塞项与处理建议（默认可读文本；加 `--json` 输出 `blockers[].code` 与 `action`）：

| `code` | 含义 | 处理方式 |
| --- | --- | --- |
| `dsn_missing` | 未找到 `DBTALK_DSN_*` 变量 | 在 `.env` 或进程环境中补充该变量 |
| `tcp_timeout` / `tcp_refused` | 目标地址端口不可达 | 检查 VPN/专网连通性、宿主机防火墙及 PostgreSQL 监听地址与端口 |
| `auth_failed` | 数据库账号或密码认证失败 | 核对 `.env` 中对应 `DBTALK_DSN_*` 的账号密码 |
| `same_instance` | 两个 DSN 指向同一个 PostgreSQL 实例（`system_identifier` 与库名相同） | 核对两个 DSN 的主机/端口，避免把本机专网 IP 与 `127.0.0.1` 误配成双库 |
| `migration_mismatch` / `migration_behind_repo` | 两库 `schema_migrations` 版本不一致或落后于仓库最新迁移 | 使用 `run --no-dry-run`（如需先备份可加 `--backup`）自动升级落后库，或先手动升级落后库 |
| `migration_state_invalid` | `schema_migrations` 为空或存在 `dirty = true` | 先修复该库脏迁移状态后再合并 |
| `key_missing_or_invalid` / `key_decrypt_failed` | 缺少 Fernet 密钥或密钥无法解密该侧 `repository_credential` | 通过 `--key-env-file`、`--left-key-env-file` / `--right-key-env-file` 或 `--*-key-env` 提供正确密钥 |
| `Equal-time conflict` | 同记录两边时间相同但业务字段不同 | 人工确认以哪一侧为准，更新该侧记录后再重新生成方案 |

## 恢复与回滚

- `apply` 在任意一侧提交前会先做事务回滚演练；单侧提交位于单个 PostgreSQL 事务内，失败自动回滚。
- 一侧已提交、另一侧失败时，重跑相同的 `apply` 命令即可自动识别已完成侧并仅续接未完成侧。
- 若合并前传入了 `--backup` 或单独运行过 `backup`，可使用生成的 `.dump` 文件通过 `dbtalk postgres restore --clean --if-exists` 整库回退（恢复会清空目标库非系统对象并重建，执行前请核对目标库名与备份文件）：

```bash
dbtalk postgres restore \
  --dsn-env DBTALK_DSN_LEFT_POSTGRES_ORBIT \
  --database pomelo_orbit \
  --input data/orbit-db-merge/backups/left-<timestamp>.dump \
  --clean --if-exists
```

## 退出码

| 退出码 | 含义 |
| --- | --- |
| `0` | 成功；对于 `verify` 与 `run`，表示全部业务/CI/CD 表已一致（按库保留的 `environment` / `environment_access` / `environment_node_access` / `environment_credential` 差异不视为失败） |
| `1` | 输入、预检阻塞、连接、迁移、审计或执行失败，查看终端失败原因（或 `--json` 下的 `blockers` / `stderr`） |
| `2` | `verify` 发现非保留业务表仍存在差异，查看 `unexpected_different_tables` 与核验报告 |
