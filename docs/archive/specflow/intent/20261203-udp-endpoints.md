# 组件 UDP 端点

最后修改时间: 2026-12-03 13:20:00

Accepted。Airhand 在容器内监听 QUIC，运维需要从 Orbit 发布 UDP 端口。

- A01 三种数据库都能保存版本声明和服务覆盖，升级保留已有端点。
- A02 Web 和 MCP 可配置 UDP，模式为 internal、local、host；gateway 仅接受 HTTP。
- A03 预览和部署生成带 `/udp` 的映射，TCP 路由允许与 UDP 使用同一数字端口。

频道消息 #8 授权实施与验证。平台验收覆盖生成部署配置，现场切换 Airhand 版本属于发布操作。
