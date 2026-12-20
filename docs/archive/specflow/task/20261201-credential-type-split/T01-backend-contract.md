# Task / 子任务 T01：backend-contract

最后修改时间: 2026-12-01 23:09:10

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- 总意图与权威总计划：[意图](../../intent/20261201-credential-type-split.md)、[总计划](../../plan/20261201-credential-type-split.md)，任务 `T01`，方案修订 `1`。
- 交付与验收：完成凭据两级分类模型（`type` + `subtype`）的数据库迁移、SQLC/Proto 契约生成及后端业务代码重构（覆盖 A01、A02）。
- 工作范围与直接依赖：
  - 可写范围：`sql/migration/{sqlite,mysql,postgres}/000060_*`、`sql/schema/{sqlite,mysql}.sql`、`sql/query/{repository_credential,artifact_registry}/*.sql`、`proto/orbit/v1/credential/credential.proto`、`internal/gen/`、`web/src/gen/proto/orbit/v1/credential/`、`internal/model/credential.go`、`internal/repository/`、`internal/application/{credential,artifact_registry,pipeline_run}/` 非测试文件、`internal/api/http/handler/credential/`。
  - 禁止修改：`web/src/` 非生成文件、Go `*_test.go` 文件（交由 `T02`/`T03`）、已执行迁移 `000001`–`000057`。
  - 直接前置：无。
- 技术方案与检查：按总计划落地 `000060_credential_type_split.{up,down}.sql`，运行 `task sqlc`、`task proto`，验证 `go build ./cmd/... ./internal/...` 通过。

## Handoff and reception / 交接与接收

- 分配与授权：总计划登记 `T01-r1-20261201-2219`，执行者 `高级开发1（0SD6Y0H8R01ZC）`，授权依据频道 `0SD6XX17003XK` 消息 `seq: 5`/`seq: 7`。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`，基线 `c9861021` + 已 pick 的 `f95dcadf` 工作区变更。
- 回报位置与渠道：Conflua 频道 `0SD6XX17003XK` 定向回报 `架构（0SD6XYT6R002F）`，引用派发消息 `seq: 8`，并可将交付摘要记录于本文「进展与交付」。
- 接收记录：待执行者补充或在交付时一并记录。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成。
- 交付：2026-12-01 22:26 高级开发1 完成 `r1`（`seq: 11`），23:00 完成 `r2`（`T01-r2-20261201-2259`：`dto/credential.go` 新增 `CredentialImportInput`，`usecase/service.go` 校验 `version == "2.0"`，`handler/credential/credential.go` 移除空版本兜底并透传 `req.Version`）。
- 版本和证据：共享工作区（`c9861021` + `f95dcadf` + T01 r1/r2 变更），架构审查核对全部文件并验证 `go build ./cmd/... ./internal/...` 通过。
- 检查和验收：`go build ./cmd/... ./internal/...` 通过，`task sqlc`、`task proto` 已生成，`web/src/gen/proto/orbit/v1/credential/credential.ts` 就绪。审查结论：`accepted`。
- 风险与未完成项：PostgreSQL/MySQL 真实库迁移未连实库运行，已在总计划记录核查 SQL；全部 Go 测试适配转入 `T03`。
