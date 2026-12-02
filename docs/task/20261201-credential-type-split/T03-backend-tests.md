# Task / 子任务 T03：backend-tests

最后修改时间: 2026-12-02 03:38:49

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- 总意图与权威总计划见[意图](../../intent/20261201-credential-type-split.md)和[总计划](../../plan/20261201-credential-type-split.md)。任务 `T03`，方案修订 `5`。
- 交付范围为凭据两级分类相关的正向单测、历史测试的必要契约适配和 SQLite 迁移往返。
- 工作范围与直接依赖：
  - 可写范围为本轮新增和改动的后端 `*_test.go` 文件及本任务记录。
  - 直接前置：`T01` accepted。
- 技术方案与检查：
  - 保留合法 `(type, subtype)`、Registry 凭据加密与轮换及 `2.0` 导出导入往返、制品仓库生命周期与合法 host、私有归档绑定、归档目标冻结和推送回执摘要的正向用例。
  - 在 SQLite 内存库覆盖 `057 → 060 → 057`，验证五种旧类型拆分与还原，并核对 ID、密文、时间戳、Git 仓库绑定及非仓库历史行。
  - 局部检查：`go test -count=1 ./cmd/... ./internal/... ./sql`。

## Handoff and reception / 交接与接收

- 分配与授权：总计划登记 `T03-r1-20261201-2229`，执行者 `中级开发（0SD73GW4C01YV）`，授权依据频道 `0SD6XX17003XK` 消息 `seq: 7`。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`，基线为 `T01` accepted 共享工作区（迁移 `000060_credential_type_split` 与 Go 业务契约已就绪）。
- 回报位置与渠道：Conflua 频道 `0SD6XX17003XK` 定向回报 `架构（0SD6XYT6R002F）`，交付摘要写入本文「进展与交付」。
- 接收记录：2026-12-01 22:30:46，执行者已核对 T01 accepted、共享工作区及 `T03-r1-20261201-2229` 的测试文件写入边界，开始实施；仅修改后端 `*_test.go` 与本任务记录。
- 增量基线为 `T01-r2-20261201-2259`。总计划及频道消息 `seq: 35` 确认该版本已接受。
- 执行者已核对 `T03-r2-20261201-2322`，按修订 `5` 和派发消息 `seq: 38` 接续 `T03-r1`。授权依据为用户消息 `seq: 36`。

## Progress and submission / 进展与交付

- `T03-r2-20261201-2322` 已交付至共享工作区，待架构审查。
- 删除 `type_integration_test.go`、`archive_integration_test.go`，撤下 `service_integration_test.go` 的新增导入往返场景。Registry 凭据 `2.0` 往返由服务单测验证。凭据、执行器、制品仓库、归档与推送摘要用例已按修订 `5` 清理反向断言。
- 凭据迁移测试已移除外部数据库连接和环境变量，现用 SQLite 内存库执行 `057 → 060 → 057`。
- 实测 `go test -count=1 ./cmd/... ./internal/... ./sql` 通过，96 个测试包均为 `ok`。`git diff --check` 通过。
- 引用 `seq: 38` 的架构回报遇到 Conflua 连接关闭，未获得投递确认。
- `T03-r1` 历史证据：SQLite 和 PostgreSQL 18 通过迁移往返。MySQL 8.0.39 空库在 `000041_legacy_gateway_environment.up.sql` 返回 `Error 1093 (HY000)`，当时未执行到 `060`。
