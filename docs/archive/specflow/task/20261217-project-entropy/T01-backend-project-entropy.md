# Task / 任务：T01-backend-project-entropy

最后修改时间: 2026-12-17 10:25:00

## Review status / 审查状态

Accepted

## Task metadata / 任务元数据

- **任务 ID / 分配编号**：`T01` / `T01-r1-20261217-1025`
- **频道任务 ID**：`0SJ6T8QFG027M`
- **执行者**：`后端开发`（`0SJ0T53Y8010Y`）
- **关联文档**：`docs/intent/20261217-project-entropy.md`、`docs/plan/20261217-project-entropy.md`
- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop`（基线 `238b5ae7`，**严禁新开分支，严禁 `git commit`/`push`**）

## Write scope / 允许写范围（严格隔离）

- `sql/query/project/project.sql`（及 `task sqlc` 刷新的 `internal/gen/sqlc/project/*`）
- `internal/model/project.go`（仅删除零引用 `ProjectMember`）
- `internal/repository/impl/sqlc/project/*`
- `internal/application/project/*`
- `internal/application/project_handover/*`
- `internal/application/project_initialization/*`
- `internal/api/http/handler/project/*`
- `internal/api/http/handler/project_initialization/*`
- `internal/api/http/middleware/logging.go`（及对应测试，仅向 `privateKeyJSONField` 增加 `dns_api_token`、`cert_key` 脱敏）
- `internal/bootstrap/http.go`（仅向 `handoversvc.New` 接入 `TransactionRunner`，保持 `/api/project-initialization/probe` 在 `MutatingUnitOfWork` `skipPaths`）
- 本任务文档 `docs/task/20261217-project-entropy/T01-backend-project-entropy.md`

**严禁触碰**：`sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/*`、`internal/repository/project.go` 对外活接口方法签名、`internal/api/mcp/orbit/*`、其他无关业务域及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。

## Scope & requirements / 实施要求（对应 `A01`–`A03`）

1. **A01 — 初始化守卫、敏感默认值收敛与日志脱敏（P0-1 / P0-4）**
   - `project_initialization/usecase/service.go`：
     - `PrepareSSHEnvironment` 先调 `s.Status(...)`，当 `status.Status == initdto.StatusReady` 时返回 `apperror.KindConflict`。
     - `CreateGateway` 当 `status.Status == initdto.StatusReady` 时返回 `apperror.KindConflict`（而非 400“需先配置环境”），并移除冗余的第二次 `s.projects.LoadForUser`。
     - `Status` 在 `status == StatusReady` 时不填充敏感 `Defaults`（尤其服务端全局明文 `DNSApiToken`），未完成初始化时保持向导所需默认项契约不变。
     - 修正 `project_initialization/usecase/service_test.go` 的 fake 与真实 `environmentsvc` 行为一致，并补齐 `StatusReady` 拒绝测试。
   - `internal/api/http/middleware/logging.go`：`privateKeyJSONField` 增加 `dns_api_token` 与 `cert_key` 脱敏，补齐单测。

2. **A02 — 成员孤立保护、仓储原子性、错误翻译与校验对齐（P0-2）**
   - `project/usecase/service.go`：
     - `RemoveMember` 在删除前检查当前项目成员数，禁止移除最后一名成员（返回 `KindValidation`/`KindConflict`），避免项目永久孤立；`AddMember`/`RemoveMember` 对 `userId` 做 `strings.TrimSpace` 与非空校验。
     - `Update` 将 `repository.ErrNotFound` 映射为 `apperror.KindNotFound`（不返 500）。
     - 项目名长度校验改为 `utf8.RuneCountInString(name) > 100`；合并 `Create`/`CreateFromDefinition` 重复逻辑，删除冗余 `ensureCodeAvailable` 第 3 参、`normalizeProjectDefinition` 与未用导出 `ErrInvalidProjectFields`。
   - `projectrepo/repository.go`：`CreateProject` 与 `AddProjectMember` 使用 `tx.RunInTx(ctx, r.db, ...)`；`CreateProject` 翻译唯一冲突为 `repository.ErrDuplicate`（用例映射 `KindConflict`）；`AddProjectMember` 遇唯一冲突幂等返回 `nil`；`sql/query/project/project.sql` `UpdateProject` 仅更新 `name, updated_at` 并运行 `task sqlc`。
   - 新增 `internal/repository/impl/sqlc/project/repository_test.go`（覆盖建项原子性、重复 code 冲突、成员增删幂等、删除级联、`RemoveUserFromAllProjects`）与扩展 `project/usecase/service_test.go`。

3. **A03 — `project_handover` 鉴权先于解密、事务边界、Handler 校验、死代码与拆分（P0-3 / P1-1）**
   - `project_handover/usecase/service.go`：
     - `ImportDocument` 改为先校验包结构与（`ImportModeReplace` 时）成员鉴权，再执行 `decryptPackagePrivateKey`（且对 `DecryptionKey` `TrimSpace`），消除未经授权解密探测。
     - 接入 `TransactionRunner`（`bootstrap/http.go` 接线）包裹 `Import` 写操作；`remapServiceDefinition` 克隆 `Components` 切片不就地篡改调用方入参；`remapRouteDefinition` 正确处理空 `*ServiceId == ""`；`Import` 复用 `validatePackage` 产生的 `sourceDefinitionIds` 不重算。
     - 按职责拆分 559 行 `project_handover/usecase/service.go`（如 `service.go`/`export.go`/`import.go`/`validate.go`/`crypto.go`）。
   - `handler/project/handover.go` & `handler.go`：
     - `ExportHandover` 消除与 `ExportDocument` 的重复 `LoadForUser`，复用 `strings.TrimSpace(c.Param("project_id"))`。
     - `ImportHandover` 正确识别 `*http.MaxBytesError` 返回 413 明确错误；校验路由与 `mode` 一致性（`/api/project/handover` 拒绝 `mode=replace`，`/api/project/:project_id/handover` 拒绝 `mode=new`）。
     - 清理 `handler/project/handler.go` 重复 `h.logger.Error`；清理 `handler/project_initialization/handler.go` 未使用的 `logger` 字段（保留 `New` 签名）；删除零引用 `model.ProjectMember`。
   - 新增 `internal/api/http/handler/project/handler_test.go` 与扩展 `handler/project_initialization/initialization_test.go`（补 HTTP handler 测试）及 `project_handover/usecase/service_test.go`。

## Mandatory checks / 必跑验证

1. `task sqlc`
2. `go test -tags=unit -count=1 ./internal/application/project/... ./internal/application/project_handover/... ./internal/application/project_initialization/...`
3. `go test -count=1 ./internal/application/project/... ./internal/application/project_handover/... ./internal/application/project_initialization/... ./internal/repository/impl/sqlc/project/... ./internal/api/http/handler/project/... ./internal/api/http/handler/project_initialization/... ./internal/api/http/middleware/... ./internal/api/mcp/orbit/... ./internal/application/user/... ./internal/infrastructure/database/...`
4. `./bin/golangci-lint run ./internal/model/... ./internal/repository/... ./internal/application/project/... ./internal/application/project_handover/... ./internal/application/project_initialization/... ./internal/api/http/handler/project/... ./internal/api/http/handler/project_initialization/... ./internal/api/http/middleware/... ./internal/bootstrap/...`
5. `go build ./cmd/... ./internal/... ./sql`
6. `git diff --check`

## Delivery report / 交付记录（执行者完成后回填）

- 接收记录：`2026-12-17 10:26` 由 `后端开发`（`0SJ0T53Y8010Y`）核对并接收（分配编号 `T01-r1-20261217-1025` / 频道任务 `0SJ6T8QFG027M`），基于主目录 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `develop` @ `238b5ae7` 开始实施。
- 交付内容（`2026-12-17 10:33`，分配编号 `T01-r1-20261217-1025` / 频道任务 `0SJ6T8QFG027M`）：
  - **A01（初始化守卫、敏感默认值收敛与日志脱敏）**：
    - `internal/application/project_initialization/usecase/service.go`：`PrepareSSHEnvironment` 与 `CreateGateway` 对 `StatusReady` 统一返回 `apperror.KindConflict`，移除 `CreateGateway` 冗余第二次 `LoadForUser`；`Status` 仅在非 `StatusReady` 状态填充 `Defaults`，就绪态不再下发明文 `DNSApiToken`；同步移除 `service_test.go` fake 与真实 `environmentsvc` 不一致的伪守卫并补齐 `StatusReady` 拒绝测试。
    - `internal/api/http/middleware/logging.go`：`privateKeyJSONField` 新增 `dns_api_token` 与 `cert_key` 脱敏并在 `logging_test.go` 补齐单测。
  - **A02（成员孤立保护、仓储原子性与错误翻译）**：
    - `internal/application/project/usecase/service.go`：`RemoveMember` 禁止移除项目最后一名成员；`AddMember`/`RemoveMember` 对 `userId` `TrimSpace` 校验；`Update` 映射 `ErrNotFound`→`KindNotFound`；项目名长度校验改用 `utf8.RuneCountInString(name) > 100`；合并 `Create`/`CreateFromDefinition` 为共用 `createProject` 并映射 `ErrDuplicate`→`KindConflict`，删除冗余 `ensureCodeAvailable` 第 3 参、`normalizeProjectDefinition` 与未用导出 `ErrInvalidProjectFields`。
    - `sql/query/project/project.sql` `UpdateProject` 收敛为仅更新 `name, updated_at` 并经 `task sqlc` 刷新 `internal/gen/sqlc/project/`；`internal/repository/impl/sqlc/project/repository.go` `CreateProject`/`AddProjectMember` 纳入 `tx.RunInTx`，翻译唯一/主键冲突为 `ErrDuplicate`（成员添加遇唯一冲突幂等返回 `nil`）。
    - 新增 `internal/repository/impl/sqlc/project/repository_test.go`，扩展 `internal/application/project/usecase/service_test.go`。
  - **A03（`project_handover` 鉴权先于解密、事务边界、Handler 校验、死代码与拆分）**：
    - `internal/application/project_handover/usecase/` 按职责拆分为 `service.go`/`crypto.go`/`validate.go`/`export.go`/`import.go`：`ImportDocument` 先校验模式、包结构与（`ImportModeReplace` 时）成员鉴权，再执行 `decryptPackagePrivateKey`（`DecryptionKey` `TrimSpace`）；新增 `TransactionRunner` 接口并在 `internal/bootstrap/http.go` 接线包裹 `Import` 写序列（保留 `/api/project-initialization/probe` 在 `MutatingUnitOfWork` `skipPaths`）；`remapServiceDefinition` 克隆 `Components` 切片不篡改入参；`remapRouteDefinition` 将空 `*ServiceId == ""` 归一化为 `nil`；`Import` 直接复用 `validatePackage` 产生的 `packageIdMaps`；`ExportDocument` 返回 `(model.Project, []byte, error)` 消除重复 `LoadForUser`。
    - `internal/api/http/handler/project/handover.go` & `handler.go`：`ExportHandover` 去重 `LoadForUser` 并 `TrimSpace(c.Param("project_id"))`；`ImportHandover` 识别 `*http.MaxBytesError` 返回 413 `payload_too_large` 错误并校验路由与 `mode` 一致性（`/api/project/handover` 拒绝 `mode=replace`，`/api/project/:project_id/handover` 拒绝 `mode=new`）；清理 `handler/project/handler.go` 重复 `h.logger.Error` 与未用 `logger` 字段；清理 `handler/project_initialization/handler.go` 未用 `logger` 字段（保留 `New` 签名）；删除零引用 `model.ProjectMember`。
    - 新增 `internal/api/http/handler/project/handler_test.go`，扩展 `handler/project_initialization/initialization_test.go` 与 `project_handover/usecase/service_test.go`。
  - **实跑验证结果（全部通过）**：
    1. `task sqlc`：通过
    2. `go test -tags=unit -count=1 ./internal/application/project/... ./internal/application/project_handover/... ./internal/application/project_initialization/...`：全部通过
    3. `go test -count=1 ./internal/application/project/... ./internal/application/project_handover/... ./internal/application/project_initialization/... ./internal/repository/impl/sqlc/project/... ./internal/api/http/handler/project/... ./internal/api/http/handler/project_initialization/... ./internal/api/http/middleware/... ./internal/api/mcp/orbit/... ./internal/application/user/... ./internal/infrastructure/database/...`：全部 12 个包通过
    4. `./bin/golangci-lint run ./internal/model/... ./internal/repository/... ./internal/application/project/... ./internal/application/project_handover/... ./internal/application/project_initialization/... ./internal/api/http/handler/project/... ./internal/api/http/handler/project_initialization/... ./internal/api/http/middleware/... ./internal/bootstrap/...`：`0 issues`
    5. `go build ./cmd/... ./internal/... ./sql`：通过
    6. `git diff --check`：通过（0 死符号残留，仅改动 `T01` 授权写范围，未触碰禁区，未执行 `git commit`/`push`）
