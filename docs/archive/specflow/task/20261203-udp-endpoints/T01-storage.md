# T01 端点持久化

最后修改时间: 2026-12-03 13:20:00

Accepted。开发接收分配 T01-r1，基线 `b8fd8ce9`，授权见频道 #8。

两张端点表通过迁移 61 接受 UDP。SQLite 重建表并保留索引，PostgreSQL 和 MySQL 替换 CHECK。验证包含已有数据的升级、降级及降级前的 UDP 数据保护，见本变更验证记录 A01。

交付包含 `000061_component_endpoint_udp` 的六份 SQL。PostgreSQL 16、MySQL 8.0.39 隔离实例和 SQLite 内存库实测通过。
