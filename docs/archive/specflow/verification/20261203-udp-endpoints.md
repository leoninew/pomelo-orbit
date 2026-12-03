# 组件 UDP 端点验收

最后修改时间: 2026-12-03 13:20:00

Accepted。开发已核对 `b8fd8ce9` 上的迁移、实现和测试差异。

| 验收项 | 结果 |
| --- | --- |
| A01 数据库升级 | 在 PostgreSQL 16、MySQL 8.0.39、SQLite 上用旧端点表和已有 TCP 行执行 61。两张表均接受同端口 UDP，降级遇 UDP 数据失败，清理 UDP 后降级成功，原 TCP 行保留。SQLite 额外核对索引和外键。 |
| A02 声明与覆盖 | 前端表单提交 UDP，Go 校验接受内部 UDP 端点并拒绝 UDP 网关。路由集成测试通过实际仓储保存 UDP 服务覆盖。 |
| A03 发布和冲突 | 渲染测试验证 `10.126.126.6:4433:4433/udp`、回环 UDP 映射、内部端点及同号 TCP 发布。路由检查接受同号 UDP 覆盖。 |

`task check` 通过，Go lint 报告 0 项。`go test ./cmd/... ./internal/... ./sql` 通过。前端 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test` 通过，49 个测试文件共 212 项。`git diff --check` 通过。

现场接入需先发布 Orbit 并应用迁移 61。为 Airhand 发布含 `udp/4433` 的版本，把原服务的 `tcp/4433` 覆盖恢复为继承后再切换版本，保留 `/data` 挂载。设置 UDP 的 `host` 覆盖并重新部署，使用 `docker compose port --protocol udp airhand-server 4433` 核对绑定，从 VPN 客户端验证 QUIC 握手。现场握手待发布后验证。
