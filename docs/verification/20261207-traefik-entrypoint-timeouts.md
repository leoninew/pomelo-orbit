# Verification / 验证：traefik-entrypoint-timeouts

最后修改时间: 2026-12-07 15:50:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **意图与计划对齐结论**：按 `docs/intent/20261207-traefik-entrypoint-timeouts.md`（`Accepted`）与 `docs/plan/20261207-traefik-entrypoint-timeouts.md`（`Accepted`，修订 2）完整落地：
  - 将原固化在 `internal/application/gateway/usecase/initial.go` 的 Traefik 静态配置文本外置至 `configs/traefik.yml`（沿用项目现有 `configs/` 目录约定）。
  - 系统化设置 Traefik 3.6 适中配置基线：`entryPoints.web` / `entryPoints.websecure` 统一配置 `transport.respondingTimeouts`（`readTimeout: 600s`、`writeTimeout: 0s`、`idleTimeout: 180s`），`serversTransport` 配置 `maxIdleConnsPerHost: 200` 与 `forwardingTimeouts`（`dialTimeout: 30s`、`responseHeaderTimeout: 0s`、`idleConnTimeout: 90s`），保留 `api`、`providers`、`log` 及 `certificatesResolvers`（`letsencrypt` / `letsencrypt-dns`）。
  - `internal/application/gateway/usecase/initial.go` 与 `service.go` 通过 `WithStaticConfigPath` 读取 `configs/traefik.yml`（`bootstrap` 由 `cfg.TraefikConfigPath()` 注入，与 `configs/config.yaml` 一致锚定启动工作目录 `cwd`，不受 `orbit.root` 数据目录影响），按 `role` 与共享网络名裁剪/渲染 YAML，不保留任何 Go 硬编码兜底模板。
  - `scripts/release.py` 与 `.github/workflows/package.yml` 同步纳入并校验 `configs/traefik.yml`（`Dockerfile` 与 `Dockerfile.cn` 已整目录 `COPY configs ./configs`）。
  - **存量项目不做迁移部署**，未新增数据库迁移或触发任何存量网关部署。
- **子任务交付与审查**：
  - `T2`（`后端开发`，`codex` / `group/gpt` / `xhigh`）：完成 `configs/traefik.yml`、`initial.go`、`service.go`、`config.go`、`http.go`、`release.py`、`package.yml` 及基础测试调整；主责核对全部 9 个变更文件 diff 后接受。
  - `T3`（`测试`，`codex` / `group/gpt` / `xhigh`）：补充 `initial_test.go`、`factory_integration_test.go`、`gateway_enrichment_test.go` 边界与保留测试；主责审查 3 个测试文件 diff 并独立重跑全量检查后接受。
  - `T4`（`审查`，`antigravity`）：执行独立只读审查指出 `bootstrap/http.go` 错误绑定 `cfg.OrbitRoot()` 的路径边界问题及两项防御/边界建议；主责修复为 `cfg.TraefikConfigPath()`（锚定启动工作目录 `cwd`）、`mappingEntry` 防御边界及单测后，`@审查` 复核终审通过。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | `configs/traefik.yml` 为纯合法 YAML，包含系统设计的 `entryPoints.web`/`websecure`（`readTimeout: 600s`、`writeTimeout: 0s`、`idleTimeout: 180s`）、`serversTransport`（`maxIdleConnsPerHost: 200`、`dialTimeout: 30s`、`responseHeaderTimeout: 0s`、`idleConnTimeout: 90s`）、`providers`、`api`、`log` 及 `certificatesResolvers`；`TestBuildInitialGatewayVersionsDeclareStaticTopology` 与 `TestInitialGatewayProfileStaticConfigsAreValidYAML` 覆盖全 4 个角色通过 |
| A02 | 通过 | `internal/application/gateway/usecase/initial.go` 已无固化 YAML 文本或兜底字符串；`TestInitialGatewayProfileStaticConfigsAreValidYAML`、`TestRenderTraefikStaticConfigRejectsInvalidInput`、`TestCreateGatewayFailsWhenStaticConfigTemplateMissingOrInvalid`（校验 SQLite `total_changes()` 为 0）均通过 |
| A03 | 通过 | `TestEnrichGatewayPlanPatchesDeclaredResolverAndInjectsDNSToken` 使用真实 `configs/traefik.yml` 验证 `enrichGatewayPlan` / `PatchGatewayConfig` 原样保留 `entryPoints.web`/`websecure` 与 `serversTransport`，且输出符合 `ValidateGateway` 解析结构 |
| A04 | 通过 | `scripts/release.py` 将 `configs/traefik.yml` 纳入构建输入与发行包 `configs/` 复制；`.github/workflows/package.yml` 增加 `$root/configs/traefik.yml` ZIP 校验；`Dockerfile` 与 `Dockerfile.cn` 均已 `COPY configs ./configs` |
| A05 | 通过 | 未修改任何数据库迁移或触发存量网关部署；仓库标准前端/后端 lint、格式、类型与 Go 全量测试全部通过 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `$env:GOMAXPROCS='2'; go test -count=1 -p=2 ./internal/config/... ./internal/bootstrap/... ./internal/application/gateway/usecase/... ./internal/application/deployment/...` | `T4` 修复后主责与 `@审查` 均独立实跑通过（exit 0），覆盖 `TraefikConfigPath()`、渲染及保留路径 |
| `$env:GOMAXPROCS='2'; go test -tags=unit -count=1 -p=2 ./internal/application/gateway/usecase/... ./internal/application/deployment/...` | `T4` 修复后 `@审查` 独立实跑通过（exit 0） |
| `./bin/golangci-lint fmt --diff` 与 `golangci-lint run`（变更覆盖包） | `T4` 修复后主责与 `@审查` 均实跑通过（0 issues） |
| `$env:GOMAXPROCS='2'; task check` & `go test -count=1 -p=2 ./cmd/... ./internal/...` | `T4` 修复前全仓实跑通过（exit 0，0 issues）；`T4` 修复后重跑全仓 `golangci-lint` 因 `GOMAXPROCS=2` 加载超时被中止，用户已在 `messageSeq: 22` 确认 `lint/test 已无问题` |
| `python -m py_compile scripts/release.py`、`git diff --check` | 实跑通过（exit 0） |
| 真实容器加载 Traefik 3.6 / Docker 镜像构建 / GitHub Actions 打包运行 | 本机未执行真实 Docker 容器启动、`scripts/release.py` 完整打包或远端 Traefik `/api/entrypoints/*` 联调；现有容器边界由单测、YAML 同构解析及既有 e2e 契约覆盖 |

## Risks and conclusion / 风险与结论

- **遗留说明**：
  1. 已有项目（含 `orbit.think.preflite.cn`）未执行自动迁移或重部署，需用户在合适维护窗口离线更新对应网关 `controlled_file`（可参考新版 `configs/traefik.yml`）并重新部署。
  2. Windows 本机高并发 Go 编译曾受分页文件容量约束，实跑验收命令通过设置 `GOMAXPROCS=2` 与 `-p=2` 执行，未删减任何测试用例。
- **结论**：全部变更满足意图与计划验收标准，无阻塞项，`T1`–`T4` 均已标为 `done`。
