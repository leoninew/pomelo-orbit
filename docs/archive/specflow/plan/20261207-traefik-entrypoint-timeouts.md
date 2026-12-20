# Plan / 计划：traefik-entrypoint-timeouts

最后修改时间: 2026-12-07 15:18:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：[20261207-traefik-entrypoint-timeouts.md](../intent/20261207-traefik-entrypoint-timeouts.md)（状态：`Accepted`，依据频道 `0SF1B12P400R4` `messageSeq: 5`、`messageSeq: 7`、`messageSeq: 8`）。
- 覆盖范围与验收：A01–A05。

## Technical decisions / 技术设计与决策

### 1. 配置文件路径与加载边界

- **文件位置**：`configs/traefik.yml`（沿用项目现有 `configs/config.yaml` 目录约定，避免与 `configs/` 并列新增 `config/`；`Dockerfile`、`Dockerfile.cn` 已 `COPY configs ./configs`，同步更新 `scripts/release.py` 与 `.github/workflows/package.yml` 纳入发布校验）。
- **加载与注入机制**：
  - 在 `internal/config/config.go` 新增常量 `DefaultTraefikConfigFile = "configs/traefik.yml"` 与 `Config.TraefikConfigPath()`（当 `c.Runtime != nil` 且启动 `cwd` 非空时返回 `filepath.Join(c.Runtime.cwd, DefaultTraefikConfigFile)`，否则返回 `DefaultTraefikConfigFile`，与 `DefaultConfigFile` / `OverridePath()` 一致锚定启动工作目录而不受 `orbit.root` 影响）。
  - 在 `internal/application/gateway/usecase/service.go` 为 `Service` 增加 `staticConfigPath string`（可通过 `WithStaticConfigPath(path string)` 显式设置，未传时默认 `configs/traefik.yml`）。
  - 在 `internal/bootstrap/http.go` 装配 `gatewayCore` 时通过 `.WithStaticConfigPath(cfg.TraefikConfigPath())` 注入路径。
  - 在 `CreateGateway` 创建初始版本时按需读取并渲染该文件：若文件缺失、不可读、非合法 YAML 或缺少必要 `providers.docker` 结构，直接返回明确错误（**不保留任何 Go 源码硬编码模板或默认兜底**）；不提前在 `bootstrap.NewHTTPServer` 强阻断启动，避免不创建网关的测试或只读命令受影响。
  - 单元测试/集成测试通过 `WithStaticConfigPath("../../../../configs/traefik.yml")` 或临时文件测试真实模板与错误边界。

### 2. `configs/traefik.yml` 完整结构与适中基线设计

`configs/traefik.yml` 为纯合法 YAML（不用 Go `text/template` 破坏 YAML 语法），包含完整配置域：

```yaml
api:
  dashboard: true
  insecure: true

entryPoints:
  web:
    address: ":80"
    transport:
      respondingTimeouts:
        readTimeout: 600s
        writeTimeout: 0s
        idleTimeout: 180s
  websecure:
    address: ":443"
    transport:
      respondingTimeouts:
        readTimeout: 600s
        writeTimeout: 0s
        idleTimeout: 180s

serversTransport:
  maxIdleConnsPerHost: 200
  forwardingTimeouts:
    dialTimeout: 30s
    responseHeaderTimeout: 0s
    idleConnTimeout: 90s

providers:
  docker:
    endpoint: "unix:///var/run/docker.sock"
    exposedByDefault: false
    network: traefik
  file:
    directory: /etc/traefik/dynamic
    watch: true

log:
  level: INFO

certificatesResolvers:
  letsencrypt:
    acme:
      email: ""
      storage: /letsencrypt/acme.json
      httpChallenge:
        entryPoint: web
  letsencrypt-dns:
    acme:
      email: ""
      storage: /letsencrypt/acme.json
      dnsChallenge:
        provider: cloudflare
        resolvers:
          - "1.1.1.1:53"
          - "8.8.8.8:53"
        propagation:
          delayBeforeChecks: 60s
```

#### 参数选型依据（适中基线）

- **`web` 与 `websecure` 统一配置且不做入口级强制跳转**：Orbit 允许 `default_entrypoint` 为 `web` 或 `websecure` 及 HTTP/HTTPS 混合路由，ACME `httpChallenge` 依赖 `web`。
- **`readTimeout: 600s`（10m）**：取代 Traefik 默认 `60s`，避免大镜像层/Git/对象存储上传被 Go `http.Server.ReadTimeout` 截断；避免 `0s` 导致 Slowloris/半开请求耗尽连接。
- **`writeTimeout: 0s` & `forwardingTimeouts.responseHeaderTimeout: 0s`**：保护 Orbit SSE 日志流、WebSocket 终端、大下载流及慢响应后端不被误切断。
- **`idleTimeout: 180s` & `serversTransport`（`maxIdleConnsPerHost: 200`、`dialTimeout: 30s`、`idleConnTimeout: 90s`）**：避免升级或 Go 默认值回退（如 2 个空闲连接），同时不过度占用宿主机连接。
- **`lifeCycle.graceTimeOut` 沿用默认 `10s`**：与 Docker 默认 `stop_grace_period: 10s` 对齐。
- **`accessLog` 默认关闭**：防止高频流量在未配置 Docker 日志轮转的主机打满磁盘，需要时由用户通过受控文件或模板开启。

### 3. `initial.go` 角色渲染逻辑（`yaml.Node` 原地裁剪）

- 新增纯函数 `renderTraefikStaticConfig(template []byte, role, networkName string) (string, error)`（沿用 `gopkg.in/yaml.v3` `yaml.Node` 处理，与 `PatchGatewayConfig` 风格一致）：
  1. 解析 `template` 为 `yaml.Node`，校验根节点为 YAML mapping。
  2. 定位 `providers.docker`（须为 mapping），将 `network` 标量设为 `networkName`。
  3. 定位 `certificatesResolvers`（须为 mapping）：
     - `base`：从根节点删除 `certificatesResolvers` 键；
     - `http`：保留 `letsencrypt`；
     - `dns`：保留 `letsencrypt-dns`；
     - `http-dns`：保留 `letsencrypt` 与 `letsencrypt-dns`。
     （若目标角色所需的 resolver 在模板中缺失则返回明确错误。）
  4. 序列化输出 YAML 字符串；彻底删除 `initialTraefikStaticConfig` 中固化的多行 YAML、`acmeHTTPResolver`、`acmeDNSResolver` 字符串常量。
- `buildInitialGatewayVersions` 与 `buildInitialGatewayComponent` 返回 `(..., error)`，在 `CreateGateway` 中调用并传播错误（`loadTraefikStaticConfigTemplate` 在参数校验和 `Environment` 存在性校验通过后执行）。

### 4. 存量项目策略

- **已有项目不做迁移部署**：不修改数据库迁移文件，不自动改写或重部署已有 Gateway；用户后续自行离线更新或重新部署网关即可。

## Implementation steps / 实施步骤

1. **T2（`后端开发`）**：
   - 新增 `configs/traefik.yml`。
   - 更新 `internal/config/config.go`（`DefaultTraefikConfigFile`）与 `internal/bootstrap/http.go`（注入 `.WithStaticConfigPath(...)`）。
   - 重构 `internal/application/gateway/usecase/initial.go` 与 `service.go`：移除固化 YAML 文本，从配置路径读取并通过 `yaml.Node` 按 `role`/`networkName` 渲染；更新 `factory_integration_test.go` 等既有测试构造使其编译通过并传真实模板路径。
   - 更新 `scripts/release.py` 与 `.github/workflows/package.yml`，纳入并校验 `configs/traefik.yml`。
2. **T3（`测试`）**：
   - 更新并完善 `internal/application/gateway/usecase/initial_test.go`、`create_test.go`、`factory_integration_test.go` 及 `internal/application/deployment/usecase/gateway_enrichment_test.go`。
   - 覆盖 4 角色静态模板加载与字段断言、模板缺失/非法 YAML/缺少必要节点的错误边界、以及 `PatchGatewayConfig`/`enrichGatewayPlan` 保留 `entryPoints.*.transport` 与 `serversTransport` 的验证。
   - 运行 `task check`、`go test -count=1 ./cmd/... ./internal/...` 与 `python -m py_compile scripts/release.py`。
3. **主责统筹审查与收尾（`架构`）**：
   - 审查真实 `git diff`，独立复跑 `task check`、`go test -count=1 ./cmd/... ./internal/...` 与 `git diff --check`。
   - 归档验证记录 `docs/verification/20261207-traefik-entrypoint-timeouts.md`，更新任务状态并向 `@用户` 汇报交付与临时会话清理确认。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：修订 2，权威协调根 `d:/sourcecodes/mywork/pomelo-orbit`，主责 `架构`（`0SF1B484C01FD`）。
- 阶段授权：`messageSeq: 7`（将 `initial.go` 固化文本外置，不做存量迁移）与 `messageSeq: 8`（`/conflua:lead` 推进完成，开发、测试使用 `codex` + `group/gpt` `xhigh`）。

| ID | 频道任务 | 说明与直接前置 | 负责角色 | 状态 |
| --- | --- | --- | --- | --- |
| T1 | `seq: 1` | 总任务（追踪整体验收与收口） | `架构` | `done` |
| T2 | `seq: 2` | 实现 `configs/traefik.yml`、加载渲染改造与发布打包更新（无前置） | `后端开发` | `done` |
| T3 | `seq: 3` | 补充单测/边界测试并执行项目全量检查（前置：`T2`） | `测试` | `done` |
| T4 | `seq: 4` | 独立代码审查与路径边界复核（前置：`T3`） | `审查` | `done` |

## Checks and review / 检查与审查记录

- 主责已审查 `T2`、`T3` 与 `T4` 复核修复（`cfg.TraefikConfigPath()`、`mappingEntry` 边界及补充边界用例）全部真实 diff，最终复跑全量检查见 [20261207-traefik-entrypoint-timeouts.md](../verification/20261207-traefik-entrypoint-timeouts.md)（`Accepted`）。
