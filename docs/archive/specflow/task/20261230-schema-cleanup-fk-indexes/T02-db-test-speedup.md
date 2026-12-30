# Task / 子任务 T02：db-test-speedup

最后修改时间: 2026-12-30 15:28:30

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261230-schema-cleanup-fk-indexes.md`、`docs/plan/20261230-schema-cleanup-fk-indexes.md`（Rev 1，父任务 `T6`，本任务 `T11`）
- 交付目标与验收：在不删除、不跳过任何测试用例与断言的前提下，将 `go test -count=1 ./internal/infrastructure/database/...` 无缓存耗时从 `~127s` 压降至 `<50s` 且稳定通过，覆盖 `A05`。
- 可写范围与前置依赖：
  - 可写范围：`internal/infrastructure/database/*_test.go`（仅限测试文件，不改动生产迁移与非测试代码，不触碰 `sql/**`、`web/**`）。
  - 前置依赖：`T01`（`T8`），确保在 `000078` 迁移测试落地后统一并行化优化，避免测试文件合并冲突。
- 实施步骤与检查入口：
  1. 用 `go test -count=1 -v ./internal/infrastructure/database/...` 分析各测试函数耗时分布，识别重复跑满 78 步 SQLite 迁移的瓶颈用例。
  2. 为独立 `:memory:` / 独立临时文件 SQLite 测试安全启用 `t.Parallel()`（注意隔离 `t.TempDir()` 与避免共享环境变量/包级可变状态）。
  3. 对不需要测试“从 0 逐步迁移过程”、仅需最新 Schema 空库的测试，通过测试辅助函数（如 `sync.Once` 生成最新迁移的 SQLite 文件模板并按字节拷贝到 `t.TempDir()`）消除重复 DDL 开销。
  4. 核对测试总数与基线一致（零删除、零 `t.Skip`），连续两次实测 `go test -count=1 ./internal/infrastructure/database/...` 并记录耗时与通过证据。
  5. 检查命令：`./bin/golangci-lint run ./internal/infrastructure/database/...`、`go test -count=1 ./internal/infrastructure/database/...`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，紧接 `T01`（`T8`）完成状态；仅修改/新增 `internal/infrastructure/database/*_test.go`（零生产代码、零 `sql/**`、零 `web/**` 变更）。
- 实际变更与偏差：
  - 新增 `internal/infrastructure/database/sqlite_template_test.go`：通过 `sync.Once` 进程内执行一次 `0 -> 78` 正向迁移并用 `VACUUM INTO` 捕获 25 个历史版本检查点（`36..77`）及最新 `78` 版本快照，提供 `openLatestMigratedSQLiteDB(t)`、`openSQLiteAtVersion(t, version)`、`openSQLiteAtVersionWithForeignKeys(t, version)`，将快照字节拷贝至独立 `t.TempDir()` 并配置隔离连接与精确还原 `PRAGMA foreign_keys` 状态；消除重复执行 >2,100 步历史 DDL 迁移的开销（同时保留 `TestMigrateUpSQLite` 从空 `:memory:` 库完整执行 `0 -> 78` 及幂等重复迁移）。
  - 为 `internal/infrastructure/database` 下全部 46 个无进程级状态变更的独立测试及子测试启用 `t.Parallel()`；保持使用 `t.Chdir` 的 `TestOpenSQLiteUrlPaths` 为非并行执行，避免并行测试共享 CWD 竞态。
  - 将 9 个仅需最新 Schema 的测试切换为 `openLatestMigratedSQLiteDB(t)`，25 处历史迁移升级/回滚测试前置初始化切换为 `openSQLiteAtVersion` / `openSQLiteAtVersionWithForeignKeys`（各自的种子写入、正向升级、回滚与断言 100% 原样保留）。
- 检查结果：
  - 测试数量零缩水证明：优化前后均为 **50 个顶层测试（`database` 47 + `database/tx` 3）+ 6 个子测试 = 56 PASS，`0` SKIP**。
  - `./bin/golangci-lint fmt ./internal/infrastructure/database/... && ./bin/golangci-lint run ./internal/infrastructure/database/...`：`0 issues.`
  - 优化前无缓存基准：`go test -count=1 -v ./internal/infrastructure/database/...` → `database 7.118s` / `tx 1.843s`（单包串行；全仓并行竞争下基线约 `127s`）。
  - 优化后连续两次无缓存实测 `go test -count=1 ./internal/infrastructure/database/...`：
    - 第 1 次：`database 4.507s`，`database/tx 1.985s`（`PASS`，exit code 0）
    - 第 2 次：`database 5.076s`，`database/tx 3.794s`（`PASS`，exit code 0）
    - 均远低于 `<50s` 验收阈值（`A05`），连续运行零失败、零偶发竞态。
- 风险与阻塞：无。可进入 `T04`（`T14` 独立验收）。
