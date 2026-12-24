# 系统配置

实例配置控制平台的数据库、监听、日志、认证、LLM 和 Worker。业务容器配置在[服务](../guides/services.md)中管理。

## 配置来源

启动工作目录必须包含 `configs/config.yaml`。`POMELO_ORBIT_APP__ENV` 选择 profile，来源从低到高依次覆盖：

1. `configs/config.yaml`。
2. `configs/config.<profile>.yaml`。
3. `.env` 或 `.env.<profile>`。
4. 进程启动环境。
5. `overwrite.env` 应用覆盖。

有 profile 时只读对应 dotenv，不叠加 `.env`。profile 在启动环境或 `overwrite.env` 中选择；配置文件不向父目录自动查找。

| 写法 | 日志级别示例 | 节点标识示例 |
| --- | --- | --- |
| YAML | `logging.level` | `orbit.node_id` |
| 系统设置键 | `logging__level` | `orbit__node_id` |
| 环境或覆盖文件 | `POMELO_ORBIT_LOGGING__LEVEL` | `POMELO_ORBIT_ORBIT__NODE_ID` |

时长使用 `60s`、`2m` 等形式；环境列表用 CSV，页面列表每行一项。`overwrite.env` 按字面值保存，不展开 shell 或业务变量。

## 节点标识与多主机共享数据库

`orbit.node_id`（环境变量 `POMELO_ORBIT_ORBIT__NODE_ID`）标识当前运行 Orbit 的主机节点，用于隔离各节点的环境启用接入（`environment_node_access`）、绑定本机接入（`local_node_id`）以及限定 Worker 只认领本节点提交的后台任务（`background_task.target_node_id`）。

- **格式与规范化**：启动时去除首尾空白并转为小写，必须匹配 `^[a-z0-9][a-z0-9._-]{0,127}$`；不合法会拒绝启动。
- **默认值与回退**：省略时自动回退为当前主机规范化的 `os.Hostname()`。
- **容器部署注意事项**：容器默认主机名通常随容器重建变化。如果在容器内运行且未显式配置 `orbit.node_id` / `POMELO_ORBIT_ORBIT__NODE_ID`，Orbit 会在启动日志输出 `WARN` 提示；容器重建后节点标识漂移会导致此前启用的接入绑定与节点认领失效。生产与多主机共享数据库场景务必显式配置稳定且唯一的 `POMELO_ORBIT_ORBIT__NODE_ID`（例如 `prod-host-a`），且所有连接到同一数据库的 Orbit 节点不得复用相同 `node_id`。

## MCP 传输配置

Orbit 的 HTTP MCP 与本地 stdio MCP 均默认开启，可独立控制，详细接入与安全要求见 [MCP](../reference/mcp.md)：

| YAML | 系统设置键 | 环境变量 | 默认值 | 说明 |
| --- | --- | --- | --- | --- |
| `mcp.http.enabled` | `mcp__http__enabled` | `POMELO_ORBIT_MCP__HTTP__ENABLED` | `true` | 是否在 `pomelo-orbit serve` 挂载 Streamable HTTP 端点 `/api/mcp`；设为 `false` 时不注册路由，请求返回标准 API JSON `404` |
| `mcp.http.session_timeout` | `mcp__http__session_timeout` | `POMELO_ORBIT_MCP__HTTP__SESSION_TIMEOUT` | `30m` | HTTP MCP 有状态会话空闲回收时长；无论是否启用均须为正时长（如 `15m`、`1h`），`<= 0` 或格式非法会在启动与保存校验时拒绝 |
| `mcp.stdio.enabled` | `mcp__stdio__enabled` | `POMELO_ORBIT_MCP__STDIO__ENABLED` | `true` | 是否允许运行本地 `pomelo-orbit mcp`；设为 `false` 时在打开数据库前快速失败退出，不影响 `serve`、`worker`、`cli` 或 Web AI 助手 |
| `mcp.access_token` | `mcp__access_token` | `POMELO_ORBIT_MCP__ACCESS_TOKEN` | `""` | 本地 stdio MCP 与环境 CLI 使用的个人 PAT（敏感项）；HTTP MCP 由客户端请求头传递，不读取此项 |

修改上述开关或超时后需重启对应进程生效。通过同机反向代理将公网域名转发至本机 Orbit（或客户端携带 HTTPS `Origin` 头经反代访问 `/api/mcp`）时，需同步配置 `server.public_url`（系统设置键 `server__public_url`、环境变量 `POMELO_ORBIT_SERVER__PUBLIC_URL`，默认空）以通过 Host/Origin 防护；跨源浏览器客户端访问 `/api/mcp` 时按需配置 `server.cors_allowed_origins`（系统设置键 `server__cors_allowed_origins`、环境变量 `POMELO_ORBIT_SERVER__CORS_ALLOWED_ORIGINS`，默认空，环境变量用逗号分隔、系统设置每行一项），同样在重启服务后生效。

## 在页面中修改

打开“系统管理 → 系统设置”。查看需要 `setting:read`，修改需要 `setting:write`。

| 页面信息 | 含义 |
| --- | --- |
| 默认值 | 启动文件与进程环境提供的基线，不含应用覆盖 |
| 当前值 | 当前后端进程实际使用的值 |
| 应用覆盖 | 已存入 `overwrite.env` 的值 |
| 待重启提示 | 保存结果与当前运行值有差异，或下次配置有错误 |

1. 编辑目标字段，关联项一起编辑，例如 LLM 地址、Key 和模型。
2. 点击“保存全部”，提交本页所有待保存修改，包括被搜索隐藏的项。
3. 查看校验结果与重启提示，安排相关进程重新加载配置，再核对当前值。

编辑框优先带入已保存覆盖，否则使用默认值。保存校验类型与组合，不测试外部服务连通性。

## 重置与冲突

重置只删除应用覆盖，点击后需“保存全部”才生效，随后回到下层配置。页面取消只撤销未保存编辑。

| 错误 | 处理 |
| --- | --- |
| `settings_revision_conflict` | 重新加载，比较他人修改后再编辑 |
| `settings_store_busy` | 稍后重试，持续失败则检查协同进程与文件访问 |
| 下次配置无效 | 检查类型、关联项、profile 及实际配置文件后再重启 |

系统设置读取可包含秘密原值。保护 `overwrite.env` 和工作目录下 `data/config/` 的锁及恢复材料，密钥用途见[密钥管理](./secrets.md)。初始化默认值只影响向导，不更新已有环境或网关。
