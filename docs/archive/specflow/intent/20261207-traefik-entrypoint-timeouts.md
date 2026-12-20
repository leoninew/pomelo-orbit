# Intent / 意图：traefik-entrypoint-timeouts

最后修改时间: 2026-12-07 15:18:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- **故障背景**：在 `orbit.think.preflite.cn` 环境中，跨区高延迟链路（EasyTier `p2p tcp`，RTT ~224.5ms）向 Gitea Container Registry 推送大镜像层（`87.7 MB`–`120 MB`）时，精确在 `60005ms` 左右被中断，Gitea 报 `500 unexpected EOF`。原因为 `traefik:3.6` 静态配置 `traefik.yml` 未声明 `entryPoints.<name>.transport.respondingTimeouts`，导致 `websecure`（及 `web`）使用 Traefik 默认值 `readTimeout: 1m0s`（60 秒），而 Go `net/http` 的 `ReadTimeout` 限制的是读取完整 HTTP 请求（请求头 + 整个请求体）的总时长。
- **仓库现状与机制**：
  - 当前 `internal/application/gateway/usecase/initial.go` 中将 Traefik 静态配置文本（`initialTraefikStaticConfig`、`acmeHTTPResolver`、`acmeDNSResolver`）固化在 Go 源码字符串中，且 `entryPoints` 仅声明 `address: ":80"` 与 `address: ":443"`，未声明任何 `transport` / `serversTransport` 参数。
  - `buildInitialGatewayComponent` 将 `./traefik.yml` 声明为 `controlled_file`（`IgnoreIfExists: false`）；每次通过 Orbit 部署网关时，`StageWorkspace` 会依据数据库中的有效挂载内容写入磁盘上的 `traefik.yml` 并执行 `ForceRecreate`。
  - `internal/application/deployment/render/gateway.go` 的 `PatchGatewayConfig` 仅替换 `providers.file`（移除 `providers.rest`）和 `certificatesResolvers.*.acme.email`，其余节点（含 `entryPoints`、`serversTransport`）原样保留。
- **目标**：
  1. **不做临时补丁**，系统性设计 Pomelo Orbit 管理的 Traefik（`traefik:3.6`）静态配置，并以适中配置值为基线。
  2. 将原固化在 `internal/application/gateway/usecase/initial.go` 中的 Traefik 静态配置文本外置到仓库配置目录 `configs/traefik.yml`（沿用项目现有 `configs/config.yaml` 所在目录约定，并同步纳入发布打包链路），使初始化模板脱离 Go 硬编码、便于审阅与实例级定制。
  3. **已有项目不做迁移部署**，不自动改写存量网关数据库或触发存量网关部署；已有项目由用户后续自行离线重新部署网关。

## Scope / 范围

### 配置分层与边界

1. **`configs/config.yaml` vs `configs/traefik.yml` 职责分离**：
   - `configs/config.yaml`（`project_initialization.gateway` 与 `route.*`）维持 Orbit 控制面配置与项目初始化向导默认值职责，不掺入 Traefik 底层传输参数。
   - `configs/traefik.yml` 作为新建 Gateway 初始化版本（`base` / `http` / `dns` / `http-dns`）的唯一静态配置模板文件，替代 `internal/application/gateway/usecase/initial.go` 中固化的 YAML 文本；**不保留 Go 源码硬编码兜底文本**，文件缺失或 YAML 非法时在初始化创建网关时明确返回错误。
   - 持久化后的 Gateway `VersionComponentMount`（`./traefik.yml` `controlled_file`）仍是各项目网关的独立运行声明；部署期（`gateway_enrichment.go`）不回退读取 `configs/traefik.yml`。
2. **本轮交付范围**：
   - 新增 `configs/traefik.yml`，包含系统设计的 Traefik 3.6 适中配置基线（`api`、`entryPoints.web`/`websecure` 的 `transport.respondingTimeouts`、`serversTransport`、`providers`、`log` 及 `certificatesResolvers`）。
   - 修改 `internal/application/gateway/usecase/initial.go` 与装配入口（`internal/config/`、`internal/bootstrap/http.go`），从 `configs/traefik.yml` 加载模板并按角色（`base` / `http` / `dns` / `http-dns`）与共享网络名渲染生成初始版本挂载内容，彻底移除固化的 YAML 文本。
   - 同步更新发布打包脚本与校验（`scripts/release.py`、`.github/workflows/package.yml`；`Dockerfile` 与 `Dockerfile.cn` 已整目录复制 `configs/`）。
   - 补充/更新后端单测与集成测试（覆盖 4 个角色模板渲染、适中超时与传输参数、`PatchGatewayConfig` 保留、模板缺失/非法错误边界）。
3. **非目标**：
   - **已有项目不做迁移部署**：不新增数据库迁移改写存量 Gateway `VersionComponentMount` / `ServiceComponentMount`，不自动部署或重启既有网关，由用户自行离线重新部署网关。
   - 不改造 `gateway_enrichment.go` 既有生命周期边界，不修改客户端 Docker `/etc/docker/daemon.json`。

## Acceptance criteria / 验收标准

- A01：仓库提供纯合法 YAML 的 `configs/traefik.yml`，完整承载原固化在 `initial.go` 的结构与系统设计的适中配置基线（`web` 与 `websecure` 统一 `readTimeout: 600s`、`writeTimeout: 0s`、`idleTimeout: 180s`；`serversTransport` 含 `maxIdleConnsPerHost: 200`、`dialTimeout: 30s`、`responseHeaderTimeout: 0s`、`idleConnTimeout: 90s`；`providers`、`api`、`log` 及 `certificatesResolvers`）。
- A02：`internal/application/gateway/usecase/initial.go` 不再包含固化的 Traefik YAML 文本或硬编码兜底字符串；创建 Gateway 时从 `configs/traefik.yml` 读取并渲染 `base` / `http` / `dns` / `http-dns` 四个初始版本（正确注入 `providers.docker.network` 并按角色筛选 `certificatesResolvers`），文件缺失或格式错误时返回明确错误。
- A03：经 `PatchGatewayConfig` 与 `enrichGatewayPlan` 处理后，`entryPoints.*.transport` 与 `serversTransport` 等节点原样保留；`ValidateGateway` 兼容通过。
- A04：Docker 镜像（`Dockerfile`、`Dockerfile.cn`）与二进制发布包（`scripts/release.py`、`.github/workflows/package.yml`）均包含 `configs/traefik.yml`。
- A05：不做存量项目迁移与自动重部署；`task check` 与 `go test -count=1 ./cmd/... ./internal/...` 全部通过。

## Workload and decomposition / 工作量与拆分

- 按 `/conflua:lead` 拆分为开发（`T2`：`configs/traefik.yml`、加载渲染改造与打包配置）与测试（`T3`：测试覆盖增强与全量验证），由主责统筹审查与收口。

## Questions and decisions / 未决问题与决定

1. **已决定（2026-12-07 `messageSeq: 5`）**：不打补丁，系统设计 Traefik 配置，以适中配置值为准。
2. **已决定（2026-12-07 `messageSeq: 7`）**：将固化在 `internal/application/gateway/usecase/initial.go` 中的文本外置到配置文件；已有项目不做迁移部署，用户自行离线重新部署网关。
3. **路径对齐决定（主责工程拍板）**：仓库现有唯一配置目录为 `configs/`（如 `configs/config.yaml`，且 `Dockerfile`/`Dockerfile.cn`/`scripts/release.py` 均围绕 `configs/` 打包），故模板落盘路径确定为 `configs/traefik.yml`（而非新建平行的 `config/` 目录），并在频道汇报中明确说明。

## Risks and review / 风险与审查记录

- **风险**：
  1. 需确保 `configs/traefik.yml` 与 `configs/config.yaml` 一样锚定在启动工作目录（`cfg.TraefikConfigPath()`），不错误绑定到仅用于运行时数据目录的 `orbit.root`；同时保证不呼叫 `CreateGateway` 的测试（如 `windows_ssh_e2e_test.go`）不会在启动装配时因工作目录找不到文件而意外失败。
  2. 存量项目不迁移，用户离线重新部署网关前仍使用旧版本中的 `traefik.yml`。
- **审查与频道记录**：
  - 频道 `0SF1B12P400R4`：`messageSeq: 5`（系统设计适中值）、`messageSeq: 7`（外置模板文本，不做存量迁移）、`messageSeq: 8`（授权 `/conflua:lead` 推进，开发/测试使用 `codex` + `group/gpt` `xhigh`）。
