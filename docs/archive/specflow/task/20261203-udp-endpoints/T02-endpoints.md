# T02 UDP 发布

最后修改时间: 2026-12-03 13:20:00

Accepted。开发接收分配 T02-r1，基线 `b8fd8ce9`，授权见频道 #8。

扩展版本校验、Web 编辑器、MCP 工具说明及手册。部署策略向 Compose 传递协议。通过表单、端点渲染和 TCP 路由冲突回归验证 A02、A03。

交付包含 `componentForm`、版本校验、`composePolicy` 和 `componentPortConflict` 的工作区差异。回归测试覆盖协议保存、网关拒绝 UDP、宿主端口发布和 TCP 路由同号共存。
