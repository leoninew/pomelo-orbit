# Task / 子任务 T02：cli-dns-commands

最后修改时间: 2026-12-18 17:00:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- **总意图与权威总计划**：
  - 总意图：[20261218-orbit-ops-capability-gaps.md](../../intent/20261218-orbit-ops-capability-gaps.md)（`Accepted`）
  - 权威总计划：[20261218-orbit-ops-capability-gaps.md](../../plan/20261218-orbit-ops-capability-gaps.md)（任务 `T02`，方案修订 `r1`）
- **交付与验收**：
  - 交付物：`pomelo-orbit cli dns` 命令组（`zones`、`records list/create/update/delete`）、`bootstrap/cli.go` 服务装配、轻量单元测试及 CLI / DNS 活文档更新；
  - 归属验收：`A03`、`A04`。
- **工作范围与直接依赖**：
  - 直接前置任务：无（基线 `develop` @ `d7d2fd2c`，已包含 `3b435879` 的多类型 DNS 过滤契约）。
  - 允许写入文件：
    - `internal/api/cli/command.go`
    - `internal/api/cli/dns.go`（新增）
    - `internal/api/cli/dns_test.go`（新增）
    - `internal/api/cli/command_test.go`（按需）
    - `internal/bootstrap/cli.go`（及对应 bootstrap CLI 测试）
    - `docs/handbook/reference/cli.md`、`docs/handbook/guides/dns.md`
  - 共享/禁止边界：
    - **只读依赖** `internal/application/dns/usecase`、`internal/application/dns/dto` 与 `internal/infrastructure/external/cloudflare`，**不要**修改 `dns` 用例、HTTP handler、MCP 工具或前端代码；
    - 不启动 WebAPI / Worker / 数据库迁移，沿用 `openCLI` 的直连数据库 + PAT 鉴权模式。
- **技术方案与检查**：
  1. 在 `internal/api/cli/command.go` 的 `Services` 中新增 `DNS`（覆盖 `ListZones` / `ListRecords` / `CreateRecord` / `UpdateRecord` / `DeleteRecord`）及按精确 `project code` 解析 `projectId` 的轻量接口（或复用项目仓储按 code 查询 + 成员校验，最终鉴权仍由 `dnssvc.Service` 兜底）。
  2. 在 `internal/bootstrap/cli.go` 的 `openCLI` 中装配 `dnssvc.New(stores.project, stores.gateway, cloudflare.New())` 与项目代码解析器，零重复实现 Cloudflare 客户端。
  3. 在 `internal/api/cli/dns.go` 实现 `cli dns` 命令树：
     - `dns zones --project <CODE> [--json]`
     - `dns records list --project <CODE> --zone <ZONE_ID> [--type A,CNAME] [--search <KEYWORD>] [--page 1] [--per-page 50] [--json]`
     - `dns records create --project <CODE> --zone <ZONE_ID> --name <NAME> --type <A|CNAME> --content <VALUE> [--ttl 1] [--proxied=false] [--json]`
     - `dns records update --project <CODE> --zone <ZONE_ID> --record <RECORD_ID> --content <VALUE> [--ttl 1] [--proxied=false] [--json]`
     - `dns records delete --project <CODE> --zone <ZONE_ID> --record <RECORD_ID> [--json]`
  4. 沿用 `cli env` 的输出与错误规范：文本模式制表符简洁输出、`--json` 输出结构化对象、错误统一走 `failure()` 退出码；必填 flag 缺失与校验失败返回非零退出码。
  5. 编写轻量单元测试（stub `Services.DNS` 与项目解析）：覆盖 5 个子命令的文本 / JSON 输出、多 `--type` 解析、缺参/服务报错退出码。
  6. 检查入口：`go test -count=1 ./internal/api/cli/... ./internal/bootstrap/...`、`task check`。
  7. 风险：写操作（create/update/delete）会即时作用于外部 Cloudflare DNS，文档与 `--help` 需清晰说明参数语义（如 `--ttl 1` 表示自动、`--proxied` 开启强制自动 TTL）。

## Handoff and reception / 交接与接收

- 分配与授权：分配编号 `T02-a1`，执行者 `全栈开发`（`0SJKX1JGC03MJ`，`antigravity` / `gemini-4-hydrogen` / `high`），关联 Conflua 任务 `T11`（`0SJKVHKHM02XX`）；用户于频道 `0SJJ69S9803SQ` `messageSeq: 34` 授权实施。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit` / `develop` @ `d7d2fd2c`（含已验收未提交的 `T01` 改动，请勿修改或回退 `T01` 文件） / 无代码前置依赖。
- 回报位置与渠道：执行者在本文件「进展与交付」写入接收、进展与交付证据，并在 Conflua 频道 `0SJJ69S9803SQ` 回报主责 `架构`（`0SJJ6BZN4015B`）。
- 接收记录：`2026-12-18 17:00` 由 `全栈开发`（`0SJKX1JGC03MJ`）在基线 `develop` @ `d7d2fd2c`（保留已验收 `T01` 未提交改动）接收 `T02-a1`（Conflua `T11` / `0SJKVHKHM02XX` 已置为 `in_progress`）。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成全部编码、单测与 CLI/DNS 文档更新，无阻塞。
- 交付：
  - `internal/api/cli/command.go`：在 `Services` 新增窄接口 `DNS`（`DNSService`，方法签名与 `dnssvc.Service` 一致）与 `Projects`（`ProjectResolver`，`ProjectIdByCode`），并在 `NewCommand` 挂载 `dnsCommand(deps)`；CLI 层不直接依赖 `repository.ProjectStore` 或 `repository.ErrNotFound`，也不重复实现 Cloudflare 客户端或权限校验。
  - `internal/api/cli/dns.go`：实现 `pomelo-orbit cli dns` 命令树（`zones`、`records list`、`records create`、`records update`、`records delete`），共用 `openProjectDNS` 打开业务服务与解析精确项目编码，`records list` 支持逗号分隔与重复 `--type`（如 `--type A,CNAME` 或 `--type A --type CNAME`）、`--search`、`--page`（默认 `1`）、`--per-page`（默认 `50`），`create`/`update` 支持 `--ttl`（默认 `1`）与 `--proxied`（默认 `false`），默认制表符文本输出、`--json` 结构化输出、错误统一走 `failure()` 退出码映射。
  - `internal/bootstrap/cli.go`：在 `openCLI` 中直接复用 `dnssvc.New(stores.project, stores.gateway, cloudflare.New())` 与 `cliProjectResolver{projects: stores.project}` 装配 `DNS` 与 `Projects`，保持不启动 WebAPI、Worker 或数据库迁移。
  - `internal/api/cli/dns_test.go`、`internal/bootstrap/cli_test.go`：新增轻量单测，覆盖 5 个子命令文本/JSON 输出、多 `--type` 解析、缺参拦截、错误退出码与 JSON 错误信封映射，以及 `cliProjectResolver` 与 `openCLI` 装配验证。
  - `docs/handbook/reference/cli.md`、`docs/handbook/guides/dns.md`：补充 `cli dns` 命令参考、参数语义（`--ttl 1`、`--proxied`、立即写入 Cloudflare）与退出码说明。
- 版本和证据：工作区 `d:/sourcecodes/mywork/pomelo-orbit`（基于 `develop` @ `d7d2fd2c` 未提交改动，未触碰已验收 `T01` 文件及 `internal/application/dns/`、`internal/infrastructure/external/cloudflare/`、`internal/api/http/`、`internal/api/mcp/`、`web/`）。
- 检查和验收：
  - `go test -count=1 ./internal/api/cli/... ./internal/bootstrap/...`：通过（`internal/api/cli` 2.843s，`internal/bootstrap` 1.295s）。
  - `go test -count=1 ./cmd/...`：通过（`cmd/migrate` 0.584s，`cmd/server` 0.935s）。
  - `task check`：通过（web `typecheck`/`lint`/`format` 与 `golangci-lint config verify` / `fmt --diff` / `run` 均 0 issues）。
- 风险与未完成项：无新增代码风险（写操作立即作用于外部 Cloudflare 已在 `--help` 与文档明确提示）；待 `架构` 审查 diff 后将 `T11` 置为 `done`。
