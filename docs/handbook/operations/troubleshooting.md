# 故障定位

先记录失败时间、当前项目、操作类型、运行或部署编号，以及第一条相关错误。按失败所在层次查找。

## 页面与身份

| 症状 | 检查入口 |
| --- | --- |
| 页面打不开 | 实例进程、监听地址、反向代理和网络 |
| 登录失败 | 邮箱、账号启用状态和实例地址，见[用户](../guides/users.md) |
| 看不到项目或操作被拒绝 | [项目成员](../guides/projects.md)和[系统权限](../guides/roles.md)分别检查 |
| MCP / CLI 认证或连接失败 | HTTP MCP 检查 `/api/mcp` 状态码（`404`/`401`/`403`/`405`/`503`）与 `server.public_url`；本地 stdio / CLI 检查 `mcp.stdio.enabled`、PAT、配置根目录、profile 与数据库 |

### HTTP MCP（`/api/mcp`）排障

| 状态码或现象 | 常见原因 | 处理方式 |
| --- | --- | --- |
| `404 Not Found`（首次请求返回 JSON `404`） | `mcp.http.enabled` 设为 `false`，或请求路径不是 `/api/mcp` | 确认 `mcp.http.enabled`（`POMELO_ORBIT_MCP__HTTP__ENABLED`）为 `true` 并重启服务；检查客户端 URL 结尾为 `/api/mcp` |
| `404 Not Found`（响应 `session not found`） | 会话空闲超过 `mcp.http.session_timeout`（默认 `30m`）被回收、会话已 `DELETE`、Orbit 服务已重启，或多副本部署未开启会话粘性 | 让客户端重新 `initialize` 建立新会话并再次调用 `orbit_select_project`；多副本需配置粘性会话 |
| `401 Unauthorized`（含 `WWW-Authenticate: Bearer`） | 缺失或格式错误的 `Authorization: Bearer <PAT>`、PAT 无效/过期/中途被撤销、账号已禁用，或误传 Web 登录 JWT | 检查令牌与账号状态（见[访问令牌](../guides/access-tokens.md)），确保使用个人 PAT 而非浏览器 JWT |
| `403 Forbidden`（`invalid Host header`） | Orbit 经本机回环地址收到非回环 `Host`（常见于同机反向代理转发公网域名至 `127.0.0.1`） | 将 `server.public_url`（`POMELO_ORBIT_SERVER__PUBLIC_URL`）设为外部完整 URL（如 `https://orbit.example.com`）并重启服务 |
| `403 Forbidden`（`invalid Origin header`） | 客户端携带未授权跨源 `Origin`，或经 HTTPS 反代携带同源 `Origin` 但未配置 `server.public_url` | 跨源客户端将来源加入 `server.cors_allowed_origins`；同源反代场景配置 `server.public_url` |
| `403 Forbidden`（`session user mismatch`） | 当前 PAT 所属用户与该 `Mcp-Session-Id` 的创建者不一致 | 使用该会话所属用户的 PAT，或移除旧 `Mcp-Session-Id` 建立新会话 |
| `405 Method Not Allowed`（含 `Allow: DELETE, GET, POST`） | 使用了不支持的 HTTP 方法 | 确认客户端采用 MCP Streamable HTTP（仅支持 `GET`/`POST`/`DELETE`，以及允许源的 `OPTIONS` 预检） |
| `503 Service Unavailable` | 服务端校验 PAT 时数据库不可用，并非令牌无效 | 检查 Orbit 服务端日志与数据库连通性，无需盲目轮换 PAT |
| 经反代调用等待工具出现 `504` 或断流 | 服务端已每 25s 发送 `: keepalive` SSE 注释帧（带 `progressToken` 时同步发送进度通知），但反代可能开启了响应缓冲（如 Nginx `proxy_buffering on`）或设置了较短的**总请求超时**（而非空闲读超时） | 在反向代理针对 `/api/mcp` 关闭响应缓冲并调大超时，或将 `timeout_seconds` 调小后保留原 ID 轮询 |

### 本地 stdio MCP（`pomelo-orbit mcp`）排障

- 启动即退出并向标准错误输出 `stdio MCP is disabled by mcp.stdio.enabled`：实例配置显式关闭了本地 stdio 入口。如需恢复，将 `mcp.stdio.enabled`（`POMELO_ORBIT_MCP__STDIO__ENABLED`）设为 `true`（或改用 HTTP MCP `/api/mcp`）。
- 工具调用返回鉴权失败时，按错误前缀定位原因：
  - `unauthorized: ...`：PAT 缺失、无效、已撤销、已过期或账号已禁用；核对 `POMELO_ORBIT_MCP__ACCESS_TOKEN`、配置根目录、`POMELO_ORBIT_APP__ENV` 及[访问令牌](../guides/access-tokens.md)。
  - `service_unavailable: ...`：本地 MCP 进程查询实例数据库失败（如数据库未启动、连接超时、DSN/凭据不可达或 SQLite 锁库），并非 PAT 无效；优先排查数据库连通性与实例配置根目录，无需盲目轮换令牌。
  - `internal_error: ...`：鉴权流程内部异常（如返回空用户或会话身份不一致），查看标准错误或实例日志定位具体原因。

## 构建与部署

| 症状 | 优先检查 |
| --- | --- |
| 环境无法执行 | [目标配置、SSH 授权、主机指纹、Docker / Compose](../guides/environments.md) |
| 流水线无运行入口 | 当前是否为共享模板，先复用为应用流水线 |
| 取源码失败 | [仓库地址、认证、ref](../guides/repositories.md)和执行侧网络 |
| 脚本或收集失败 | 本次[运行快照与阶段日志](../guides/runs.md)、制品声明和输出 |
| 服务预览缺变量 | [服务变量](../reference/service-variables.md)、继承与覆盖 |
| 任务长时间等待 | 维护者检查 Worker、队列与当前目标 |
| 部署失败 | 本次[部署日志](../guides/deployments.md)、镜像、目录权限和端口占用 |

运行或部署详情页的“交给 AI 排查”会将当前记录带入助手的只读排查。请求超时后先查询原记录，确认已发生的操作，再决定重试。改目标或目录不会迁移旧数据。

## 容器运行但无法访问

沿客户端到业务逐层检查：

1. **DNS**：解析地址、缓存、Cloudflare 代理；`localhost` 指当前访问设备。
2. **端口**：宿主机映射、防火墙与实际网关入口。
3. **TLS**：域名、有效期、客户端信任和签发日志。
4. **路由**：Traefik 实际加载的 Host、路径、入口及下游；路径前缀不会自动剥离。
5. **业务**：容器网络、监听端口、健康检查和组件日志。

组件 `gateway` 端点通过服务部署生效，[自定义路由](../guides/routes.md)通过同步生效；TCP 静态入口和端口映射需预先准备。

## 设置与自动化

配置未生效、revision 冲突和文件访问错误见[系统配置](./configuration.md)。解密错误先检查[密钥与数据库是否匹配](./secrets.md)。

AI 助手断流或缺少历史时，先核对工具涉及的真实资源以及运行或部署记录。模型请求失败后，已提交操作仍可能执行。详见 [AI 助手](../guides/assistant.md)。

## 问题反馈

向 [GitHub Issues](https://github.com/leoninew/pomelo-orbit/issues)提供实例版本、安装方式、目标类型、最少复现步骤、时间与操作编号，以及必要的脱敏错误。日志、预览和配置分享前移除密码、令牌、私钥及数据库连接秘密。
