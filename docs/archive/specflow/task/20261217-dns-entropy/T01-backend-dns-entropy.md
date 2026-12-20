# Task T01: `dns` 后端熵减与安全加固

- **状态**: Accepted
- **负责人**: `@后端开发` (`0SJ0T53Y8010Y`)
- **Conflua 任务 ID**: `0SJ81MGDG02JQ`
- **分配编号**: `T01-r1-20261217-1315`
- **计划参考**: [20261217-dns-entropy.md](../../plan/20261217-dns-entropy.md)

## 写文件范围（严格边界，禁止触碰前端文件与 `web/`）
- `internal/infrastructure/external/cloudflare/client.go`
- `internal/infrastructure/external/cloudflare/client_test.go`
- `internal/application/dns/usecase/service.go`
- `internal/application/dns/usecase/service_test.go`
- `internal/api/http/handler/dns/dns.go`
- `internal/api/http/handler/dns/dns_test.go`
- `internal/bootstrap/http.go`（仅在 `MutatingUnitOfWork` `skipPaths` 增加 `/api/dns/zone/:zone_id/record` 与 `/api/dns/zone/:zone_id/record/:record_id`）
- `internal/bootstrap/http_transaction_test.go`
- `internal/api/mcp/orbit/types.go`（仅补 `_ DNSService = dnssvc.Service{}` 编译期断言）
- 本任务文档回填：`docs/task/20261217-dns-entropy/T01-backend-dns-entropy.md`

## 明确禁止修改
- `proto/orbit/v1/dns/dns.proto`、`sql/`、`web/`、`docs/intent/`、`docs/plan/`、`docs/verification/`
- 不要新开 git 分支，不要 `git commit` 或 `git push`
- 不要对 `content` 或 `ttl` 新增 IPv4/主机名/TTL 数值范围强校验（保留 `TestCNAMEManagementDoesNotValidateContent` 契约）
- 不要破坏 `dns_not_configured`、`dns_permission_denied`、`81053` 错误码及文案语义

## 实施清单（A01–A02）
1. **A01 — Cloudflare 客户端与 `dnssvc` 加固 + UoW 防御**：
   - `cloudflare/client.go`：
     - 用路径辅助函数对 `zoneId` / `recordId` 执行 `url.PathEscape`。
     - `ListZones` 增加 `maxZonePages = 100` 上限与 `len(response.Result) == 0` 提前结束；若到达上限且仍有后续页则返回 `apperror.KindUnavailable`。
     - `request` 补 `c == nil || c.http == nil` fail-closed（`KindInternal`）；`body == nil` 时请求 body 传 `nil`；`defer` 在 `Close()` 前做有界排空（`io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))`）；提取 `maxResponseBytes = 4 << 20` 与 `recordMutationBody`；将 `< 200 || (300..399)` 映射为 `apperror.KindUnavailable`（位于 `4xx` 校验分支之前）；4xx `failure.Errors[0].Code > 0` 时才输出 `(error %d)`。
   - `dnssvc/service.go`：
     - `tokenForUser` 补 `s.project == nil || s.gateway == nil || s.provider == nil` fail-closed（`KindInternal`），将 `projectId = strings.TrimSpace(projectId)` 写回后传入 `Project` / `IsProjectMember` / `GatewayConfigByProject`。
     - `ListRecords`/`CreateRecord`/`UpdateRecord`/`DeleteRecord` 统一 trim `zoneId`、`recordId`、`recordType` / `input.Type`。
   - `bootstrap/http.go` & `http_transaction_test.go`：将 `/api/dns/zone/:zone_id/record` 与 `/api/dns/zone/:zone_id/record/:record_id` 加入 `skipPaths` 并补单测。
2. **A02 — Handler/MCP 收口与三层单测补齐**：
   - `handler/dns/dns.go`：对 `project_id`/`zone_id`/`record_id`/`type` 统一 trim；分页字段与 `Ttl` 使用安全 `clampInt32`。
   - `internal/api/mcp/orbit/types.go`：补 `_ DNSService = dnssvc.Service{}`。
   - 补齐 `cloudflare/client_test.go`、`dns/usecase/service_test.go`、`handler/dns/dns_test.go`（覆盖全部 5 个认证端点与核心错误码映射）。

## 必跑自验命令
1. `go test -tags=unit -count=1 ./internal/application/dns/...`
2. `go test -count=1 ./internal/application/dns/... ./internal/infrastructure/external/cloudflare/... ./internal/api/http/handler/dns/... ./internal/api/mcp/orbit/... ./internal/bootstrap/...`
3. `./bin/golangci-lint run ./internal/application/dns/... ./internal/infrastructure/external/cloudflare/... ./internal/api/http/handler/dns/... ./internal/api/mcp/orbit/... ./internal/bootstrap/...`
4. `go build ./cmd/... ./internal/... ./sql`
5. `git diff --check`

## 交付回填区

### 接收记录
- **接收角色**：`@后端开发`（`0SJ0T53Y8010Y`）
- **分配编号**：`T01-r1-20261217-1315`（频道任务 `0SJ81MGDG02JQ`）
- **核对基线**：`develop` @ `713bea58`（主目录 `D:/SourceCodes/mywork/pomelo-orbit`，未新开分支，状态已置为 `in_progress`）

### 交付与实跑证据
- **A01（Cloudflare 客户端 + `dnssvc` + UoW 防御）**：
  - [client.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/infrastructure/external/cloudflare/client.go)：新增 `zoneRecordsPath`/`zoneRecordPath` 对 `zoneId`/`recordId` 执行 `url.PathEscape`；`ListZones` 增加 `maxZonePages = 100` 上限与 `len(response.Result) == 0` 提前终止（超限且有后续页返 `KindUnavailable`）；`request` 补 `c == nil || c.http == nil` fail-closed（`KindInternal`）、`body == nil` 传 `nil` reader、`defer` 在 `Close()` 前做 `maxResponseBytes = 4 << 20` 有界排空、抽取公共 `recordMutationBody`、将 `< 200 || (300..399)` 映射为 `KindUnavailable`（先于 4xx 分支）、4xx `Code > 0` 才格式化 `(error %d)`（完整保留 `dns_permission_denied` 与 `81053` 契约）。
  - [service.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/dns/usecase/service.go)：`tokenForUser` 补 nil 依赖 fail-closed（`KindInternal`）并写回 `projectId = strings.TrimSpace(projectId)`；全方法统一 trim `zoneId`/`recordId`/`recordType`/`input.Type`（保留委托 Cloudflare 校验 `content`/`ttl` 的既有契约）。
  - [http.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/bootstrap/http.go) & [http_transaction_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/bootstrap/http_transaction_test.go)：在 `MutatingUnitOfWork` `skipPaths` 增加 `/api/dns/zone/:zone_id/record` 与 `/api/dns/zone/:zone_id/record/:record_id` 并补单测。
- **A02（Handler/MCP 收口与三层单测）**：
  - [dns.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/handler/dns/dns.go)：统一 trim `project_id`/`zone_id`/`record_id`/`type`，分页字段与 `Ttl` 使用 `clampInt32`。
  - [types.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/mcp/orbit/types.go)：补充 `_ DNSService = dnssvc.Service{}` 编译期接口断言。
  - 补齐三层单测：[client_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/infrastructure/external/cloudflare/client_test.go)、[service_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/dns/usecase/service_test.go)、[dns_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/handler/dns/dns_test.go)（覆盖 5 个认证端点与 `dns_not_configured`/`dns_permission_denied`/403/404/429/503 错误映射）。
- **必跑自验实跑结果（全部通过）**：
  1. `go test -tags=unit -count=1 ./internal/application/dns/...`：PASS（0.519s）
  2. `go test -count=1 ./internal/application/dns/... ./internal/infrastructure/external/cloudflare/... ./internal/api/http/handler/dns/... ./internal/api/mcp/orbit/... ./internal/bootstrap/...`：全部 PASS
  3. `./bin/golangci-lint run ./internal/application/dns/... ./internal/infrastructure/external/cloudflare/... ./internal/api/http/handler/dns/... ./internal/api/mcp/orbit/... ./internal/bootstrap/...`：0 issues
  4. `go build ./cmd/... ./internal/... ./sql`：exit 0
  5. `git diff --check` & `gofmt -l`：均无问题（基线 `develop` @ `713bea58`，未新开分支，未提交/推送，严守写范围）
