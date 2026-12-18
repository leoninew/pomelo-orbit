# Verification / 验证：20261218-easytier-static-ip-migration

最后修改时间: 2026-12-18 14:27:00

## Review status / 审查状态

Draft

## Scope and integration / 范围与集成

- 意图文档：[20261218-easytier-static-ip-migration.md](../intent/20261218-easytier-static-ip-migration.md)
- 计划文档：[20261218-easytier-static-ip-migration.md](../plan/20261218-easytier-static-ip-migration.md)
- 当前状态：实施中（已完成 `T1`~`T4`，正在推进 `T5`~`T8`）。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | `easytier-web-default` 部署 `01MA3VAN1ZS13CK84WCYWZHE72` 完成，`https://easytier.preflite.cn/` 返回 200 且 `api_meta.js` 正确，`wss://easytier-ws.preflite.cn/` 握手返回 101，`POST /api/v1/auth/register` 返回 403，`et.db` 仅保留用户自建管理员账号 |
| A02 | 未验证 | 待完成云主机与 Windows 节点方案 2 迁移后补充实测证据 |
| A03 | 未验证 | 待 `tencent-cloud` 宿主机切至 `10.126.126.11` 并更新本地 `.env*` 后验证 |
| A04 | 未验证 | 待更新 Cloudflare `preflite.cn` DNS 记录后核验 |
| A05 | 未验证 | 待切换 Orbit SSH Access 为域名并全部 `probe` 后核验 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `curl https://easytier.preflite.cn/` & `/api_meta.js` | HTTP 200，`api_host` 为 `https://easytier.preflite.cn/` |
| `curl` WebSocket 升级探测 `https://easytier-ws.preflite.cn/` | HTTP 101 Switching Protocols（`Upgrade: websocket`） |
| `curl -X POST https://easytier.preflite.cn/api/v1/auth/register` | HTTP 403 Forbidden（`Registration is disabled`） |
| `orbit_check_route_status` | `easytier`、`easytier-ws` 均为 `synced` / `consistent` |

## Risks and conclusion / 风险与结论

- 实施进行中，完成后补充完整结论与剩余事项。
