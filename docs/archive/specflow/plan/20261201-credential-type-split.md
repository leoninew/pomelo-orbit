# Plan / 计划：凭据两级分类模型拆分

最后修改时间: 2026-12-02 08:15:35

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：[20261201-credential-type-split.md](../intent/20261201-credential-type-split.md)（Accepted）。
- 覆盖验收标准：A01、A02、A03、A04。

## Technical decisions / 技术设计与决策

1. **两级字段契约（DB / Model / Proto / HTTP / Web 一致）**：
   - `type`（必填）：`git`（Git 仓库凭据）或 `registry`（容器仓库凭据）。
   - `subtype`（`NOT NULL DEFAULT ''`）：
     - `type = "git"` 时必填，取值：`github_token` | `gitee_token` | `gitea_token` | `git_ssh`。
     - `type = "registry"` 时必须为空 `""`。
   - 删除 `model.CredentialTypes(usage)` 与 HTTP `?usage=` 参数，统一使用 `GET /api/repository-credential?type=git|registry`。
   - `proto/orbit/v1/credential/credential.proto` 的 `CredentialResp`、`CredentialDetailResp`、`CredentialCreateReq`、`CredentialExportResp`、`CredentialImportReq` 均新增 `string subtype`；`CredentialExportVersion` 升级为 `"2.0"`。
2. **三库迁移 `000058_credential_type_split`（凭据治理独立提交，紧接 `000057`；制品仓库迁移顺延至 `000059`/`000060`）**：
   - `up`：
     - SQLite / PostgreSQL：`ALTER TABLE repository_credential ADD COLUMN subtype TEXT NOT NULL DEFAULT '';`
     - MySQL：`ALTER TABLE repository ADD CONSTRAINT fk_repository_git_credential FOREIGN KEY (git_credential_id) REFERENCES repository_credential(id);` 与 `ALTER TABLE repository_credential ADD COLUMN subtype VARCHAR(64) NOT NULL DEFAULT '';`
     - 回填历史全局仓库凭据（仅 `project_id IS NULL`，不触碰非仓库历史行）：
       - `UPDATE repository_credential SET subtype = type, type = 'git' WHERE project_id IS NULL AND type IN ('git_ssh', 'github_token', 'gitee_token', 'gitea_token');`
       - `UPDATE repository_credential SET subtype = '', type = 'registry' WHERE project_id IS NULL AND type = 'registry_token';`
     - 三库建索引：`CREATE INDEX idx_repository_credential_type ON repository_credential(project_id, type, id);`
   - `down`：
     - 删除 `idx_repository_credential_type`（MySQL 随后删除 `fk_repository_git_credential`）；
     - 还原 `type`（`type = 'git'` → `type = subtype`；`type = 'registry'` → `type = 'registry_token'`）；
     - `ALTER TABLE repository_credential DROP COLUMN subtype;`
   - 同步更新 `sql/schema/{sqlite,mysql}.sql`。
3. **升级前核查与恢复（MySQL 历史库）**：
   - 升级到迁移 `060` 前执行只读查询检查历史 `repository.git_credential_id`：
     ```sql
     SELECT r.id AS repository_id, r.git_credential_id, c.type,
            CASE WHEN c.id IS NULL THEN 'dangling' ELSE 'invalid_git_credential' END AS issue
     FROM repository AS r
     LEFT JOIN repository_credential AS c ON c.id = r.git_credential_id
     WHERE r.git_credential_id IS NOT NULL
       AND (c.id IS NULL OR c.project_id IS NOT NULL
            OR c.type NOT IN ('git_ssh', 'github_token', 'gitee_token', 'gitea_token'));
     ```
   - `dangling` 会导致 MySQL 外键创建失败，需由负责人改绑有效全局 Git 凭据或解绑后再升级；`invalid_git_credential` 外键允许但新版拒绝执行 Git 取源码，需授权改绑或解绑。
   - 若 MySQL 迁移失败进入 `dirty`，用 `SHOW CREATE TABLE repository` 与 `SHOW INDEX FROM repository_credential` 核对外键、列与索引状态，恢复至完整 `059` 或补齐完整 `060` 后校正版本记录。正常回退到 `059` 会保留所有凭据记录、密文与绑定。
4. **SQLC、仓储、执行器与前端边界**：
   - `sql/query/repository_credential/repository_credential.sql` 全量读写 `subtype`，移除 `sqlc.slice('types')` 与 5 值硬编码，改为 `type IN ('git', 'registry')`、`type = 'git'` 及可选 `credential_type` 过滤（搜索覆盖 `name`/`type`/`subtype`）。
   - `sql/query/artifact_registry/artifact_registry.sql` 改为 `AND type = 'registry'`；`artifact_registry` 错误提示移除 `registry_token` 字样。
   - `internal/application/pipeline_run/usecase/executor.go` 按 `credential.Type == model.CredentialTypeGit` 及 `switch credential.Subtype` 分发。
   - 前端 `web/src/views/credential/`、`RepositoryCredentialSelect.vue`、`ArtifactRegistryPage.vue`、`ArtifactRegistryDetail.vue`、`router/index.ts`、`navigation.ts` 直接使用 `type` 与 `subtype`，删除 `usage` 反查表与 `registry` 置灰子类输入框；凭据详情页恢复使用 `SensitiveValue` 默认遮罩切换；制品仓库详情拆为独立路由 `/artifact-registry/:id` 与详情页（编辑使用弹窗处理）；不做 UI 测试。
   - 删除 `docs/handbook/guides/repository-credentials.md` 并清理 `docs/.vitepress/config.mts` 及 3 处 handbook 断链（已由架构在本轮直接完成）。

## Implementation steps / 实施步骤

1. `T01`（高级开发1）：完成三库迁移 `000060_credential_type_split`、`sql/schema`、SQLC 查询与生成、Proto 修改与 Go/TS 生成，以及后端全部业务代码重构，确保 `go build ./cmd/... ./internal/...` 通过。
2. `T02`（高级开发2，依赖 `T01` accepted）：完成 `web/src` 非生成代码（API、凭据页/详情/表单校验与单测、Git 凭据选择器、制品仓库页）重构，通过前端 lint/typecheck/单测。
3. `T03`（中级开发，依赖 `T01` accepted，与 `T02` 并行）：适配并补强全部 Go 单元测试、集成测试与迁移升级/回滚测试，通过 `go test ./cmd/... ./internal/... ./sql`。
4. `T04`（测试，依赖 `T02`、`T03` accepted）：运行项目固定质量检查与测试命令，汇总验收证据；由架构最终审查并向用户交付。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：方案修订 `5`（依据 `seq: 36` 增加测试收敛约束：不做集成测试、不做反向断言）；权威协调根 `d:/sourcecodes/mywork/pomelo-orbit`；主责 `架构（0SD6XYT6R002F）`。
- 阶段授权：Conflua 频道 `0SD6XX17003XK` 用户消息 `seq: 5`、`seq: 6`、`seq: 7`、`seq: 9`、`seq: 12`、`seq: 19`、`seq: 22`、`seq: 24`、`seq: 27`、`seq: 33`、`seq: 36`。

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | [T01-backend-contract.md](../task/20261201-credential-type-split/T01-backend-contract.md) | 无（基线 `c9861021` + `f95dcadf` pick 工作区） | 迁移 `000060_credential_type_split`、SQLC/Proto 生成与后端业务代码（A01、A02） |
| T02 | [T02-frontend-ui.md](../task/20261201-credential-type-split/T02-frontend-ui.md) | T01 accepted（生成 TS Proto 契约就绪） | 前端 API、页面、组件与轻量单测（A03） |
| T03 | [T03-backend-tests.md](../task/20261201-credential-type-split/T03-backend-tests.md) | T01 accepted（后端接口与迁移就绪） | 全部后端单测、集成测试与迁移测试适配（A01、A02、A04） |
| T04 | [T04-checks.md](../task/20261201-credential-type-split/T04-checks.md) | T02 accepted、T03 accepted | 固定质量检查与全量测试证据（A04） |

| ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- |
| T01 | accepted | 高级开发1（0SD6Y0H8R01ZC） | T01-r2-20261201-2259 | 共享工作区（含 r1 与 r2 增量修复） | 审查通过：`ImportCredential` 已改为 `CredentialImportInput`、移除空版本兜底并严格校验 `version == "2.0"`，`go build ./cmd/... ./internal/...` 通过 |
| T02 | accepted | 高级开发2（0SD73E72M03MX） | T02-r5-20261201-2322 | 共享工作区；回报 `seq: 40` | 审查通过：前端两级分类、`SensitiveValue`、「代码仓库」文案、制品仓库独立详情页完成，已清理本轮前端单测全部反向断言，无 UI 测试，lint/format/typecheck/211 项单测全绿 |
| T03 | accepted | 中级开发（0SD73GW4C01YV） | T03-r2-20261201-2322 | 共享工作区（见 `T03-backend-tests.md` 交付记录） | 审查通过：已删除本轮新增集成测试文件，清理单测反向断言与迁移外部容器逻辑，96 个 Go 测试包全绿 |
| T04 | accepted | 架构（0SD6XYT6R002F）直验 | T04-r1-20261202-0815 | `T01`–`T03` accepted 共享工作区 | `task check`（0 issues）、`task test`（Web 49 文件 211 用例 + Go 单测全绿）与 `T03-r2` 全量 96 个 Go 包全部通过 |

- 集成顺序与责任：`T01 → (T02 || T03) → T04`。`T01` 独占迁移、Proto/SQLC 生成与 Go 业务代码；`T02` 独占 `web/src/` 非生成文件；`T03` 独占 Go `*_test.go` 文件；三者写入边界零重叠，由架构主责逐批审查放行。
- 分配历史：
  - `2026-12-01 22:19:35`：`T01`，编号 `T01-r1-20261201-2219`，派发给 `高级开发1（0SD6Y0H8R01ZC）`，依据频道授权 `seq: 5`/`seq: 7`（派发消息 `seq: 8`）；`22:28` 审查接受。
  - `2026-12-01 22:29:00`：`T02`，编号 `T02-r1-20261201-2229`，派发给 `高级开发2（0SD73E72M03MX）`，依据频道授权 `seq: 7`。
  - `2026-12-01 22:29:00`：`T03`，编号 `T03-r1-20261201-2229`，派发给 `中级开发（0SD73GW4C01YV）`，依据频道授权 `seq: 7`。
  - `2026-12-01 22:38:30`：`T02` 增量返工，编号 `T02-r2-20261201-2238`（方案修订 2），派发给 `高级开发2（0SD73E72M03MX）`，依据频道指令 `seq: 19`。
  - `2026-12-01 22:43:15`：`T02` 文案调整，编号 `T02-r3-20261201-2243`（方案修订 3），派发给 `高级开发2（0SD73E72M03MX）`，依据频道指令 `seq: 22`。
  - `2026-12-01 22:51:20`：`T02` 制品仓库详情页改造，编号 `T02-r4-20261201-2251`（方案修订 4），派发给 `高级开发2（0SD73E72M03MX）`，依据频道指令 `seq: 27`。
  - `2026-12-01 22:59:30`：`T01` 增量修复，编号 `T01-r2-20261201-2259`，派发给 `高级开发1（0SD6Y0H8R01ZC）`，依据 `T03` 反馈 `seq: 30` 修复导入版本 `"2.0"` 校验。
  - `2026-12-01 23:22:30`：`T02`（`T02-r5-20261201-2322` → 高级开发2）与 `T03`（`T03-r2-20261201-2322` → 中级开发）按方案修订 5（`seq: 36`）精简测试，删除新增集成测试与反向断言。

## Checks and review / 检查与审查记录

- 已完成前置处理：删除 `docs/handbook/guides/repository-credentials.md`，并清理 `docs/.vitepress/config.mts`、`docs/handbook/concepts/core-model.md`、`docs/handbook/guides/environments.md`、`docs/handbook/guides/repositories.md` 中的引用死链。
- 质量门禁入口：`task check`、`task test`、`go test ./cmd/... ./internal/... ./sql`。
