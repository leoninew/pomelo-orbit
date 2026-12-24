# MCP

Orbit MCP 让代理操作项目、CI 流水线与制品、应用、服务、部署和网络资源。平台同时提供两种外部接入方式，默认均为开启，并可通过配置独立关闭：

- **HTTP MCP（`/api/mcp`，Streamable HTTP）**：随 `pomelo-orbit serve` 提供，`mcp.http.enabled` 默认为 `true`。外部或远程客户端仅需实例地址和个人访问令牌（PAT），无需在本机保存程序、数据库连接或实例主密钥。
- **本地 stdio MCP（`pomelo-orbit mcp`）**：客户端在本机启动子进程，`mcp.stdio.enabled` 默认为 `true`，直接使用本机实例配置、数据库和执行资源。

## 配置客户端

配置优先级与开关字段见[系统配置](../operations/configuration.md)，身份与令牌生命周期见[访问令牌](../guides/access-tokens.md)。

### HTTP MCP（`/api/mcp`）

适合远程或独立客户端接入。服务端以有状态 Streamable HTTP 会话工作（通过 `Mcp-Session-Id` 标识会话），仅注册 `GET`、`POST`、`DELETE /api/mcp`（命中 `server.cors_allowed_origins` 的 `OPTIONS` CORS 预检由中间件提前放行，其他不支持的方法返回 `405` 与 `Allow` 头；`mcp.http.enabled` 设为 `false` 时完全不注册，请求返回标准 API JSON `404`）。

| 字段 | 值与说明 |
| --- | --- |
| 传输协议 | MCP Streamable HTTP |
| 端点 URL | `https://<你的 Orbit 域名>/api/mcp`（本机默认调试端口为 `http://127.0.0.1:9021/api/mcp`） |
| 认证请求头 | `Authorization: Bearer <个人 PAT>`（不接受 Web JWT；PAT 亦不可用于普通 `/api/*` 接口） |

客户端配置示例（也可登录 Web 后在「系统管理 → 访问令牌」页点击「HTTP MCP 接入」查看实例启用状态并一键复制规范端点地址与 `<YOUR_PAT>` 占位符配置片段；切勿将真实 PAT 提交到仓库）：

```json
{
  "mcpServers": {
    "pomelo-orbit": {
      "url": "https://orbit.example.com/api/mcp",
      "headers": {
        "Authorization": "Bearer <YOUR_PAT>"
      }
    }
  }
}
```

（若所用客户端要求显式声明传输类型，可按客户端规范补充 `"type": "http"` 或对应 Streamable HTTP 字段。）

接入与运维约束：

- **HTTPS 前提**：PAT 继承所属用户全部权限且默认永不过期。跨网络或生产环境暴露 `/api/mcp` 前必须通过 HTTPS 反向代理对外提供服务，不要在不可信网络中以明文 HTTP 传输 PAT；建议按客户端单独签发 PAT 并设置有效期以便撤销。
- **单次请求实时鉴权与会话隔离**：服务端在每次 HTTP 请求（`GET`、`POST`、`DELETE`）时实时校验 PAT 与账号启用状态；会话中途撤销或过期会在下一次请求立即返回 `401`（带 `WWW-Authenticate: Bearer`）。每个会话独立持有项目选择状态，且与创建会话的用户绑定，其他用户持有效 PAT 复用他人 `Mcp-Session-Id` 会返回 `403`。
- **反向代理 Host 与 Origin 防护**：当请求经本机回环地址（`127.0.0.1` / `[::1]`）到达 Orbit 时，服务端仅放行回环 `Host` 或与 `server.public_url` 匹配的 `Host`，其余返回 `403`（防 DNS Rebinding）。同机 Traefik / Nginx 等反向代理将公网域名转发到本机 Orbit，或客户端携带同源 HTTPS `Origin` 头经反代访问时，必须配置 `server.public_url`（例如 `https://orbit.example.com`）。跨源浏览器客户端需将来源加入 `server.cors_allowed_origins`（仅 `/api/mcp` 会放行 `Mcp-Session-Id`、`MCP-Protocol-Version`、`Last-Event-ID` 并暴露 `Mcp-Session-Id`）。不发送 `Origin` 头的 CLI / Agent 客户端不受跨源限制。
- **空闲过期与服务重启**：会话状态保存在服务端内存中，空闲超过 `mcp.http.session_timeout`（默认 `30m`，必须为正时长）会被自动回收，继续复用旧 `Mcp-Session-Id` 返回 `404`。Orbit 服务重启后旧会话也会失效，客户端需重新 `initialize` 并再次调用 `orbit_select_project`。多副本部署需在负载均衡层为 `/api/mcp` 保持会话粘性。
- **日志脱敏与统一审计日志**：即使开启 `logging.http.enabled`，服务端也会跳过 `/api/mcp` 的请求体与响应体日志采集；同时，HTTP MCP（`http`）、本地 stdio MCP（`stdio`）与 Web AI 助手（`inmemory`）统一在 MCP 层输出脱敏结构化调用审计日志，包含 `transport`、`user_id`、`project_id`、`tool`、`duration_ms`、`outcome`（失败附 `code`），绝不记录入参正文、返回正文或 PAT 原值。
- **长等待工具与反向代理 SSE 保活**：`orbit_wait_pipeline_run` 与 `orbit_wait_deployment` 默认等待 300 秒（上限 1800 秒）。经 HTTP MCP 的 `text/event-stream` 流调用时，服务端每 `25s` 自动发送 `: keepalive` SSE 注释帧并刷新输出以维持反向代理空闲连接（调用结束或客户端断连后立即停止）；若客户端在请求中提供 `_meta.progressToken`，等待期间还会每 `25s` 发送 `notifications/progress` 进度通知。若上游反向代理设置了较短的**总请求超时**（而非空闲读超时），仍可适当调小 `timeout_seconds` 并保留原 `run_id` / `deployment_id` 轮询。

常见状态码（`401` / `403` / `404` / `405` / `503`）排查步骤见[故障定位](../operations/troubleshooting.md)。

### 本地 stdio MCP（`pomelo-orbit mcp`）

维护者准备与实例匹配的程序、数据库访问、配置和原有主密钥，然后按客户端格式填写：

| 字段 | 值 |
| --- | --- |
| 命令 | `pomelo-orbit` 程序绝对路径，Windows 使用 `.exe` |
| 参数 | `["mcp"]` |
| 工作目录 | 包含 `configs/config.yaml` 的实例配置根目录 |
| Profile | `POMELO_ORBIT_APP__ENV`，与实例一致 |
| 节点标识（可选） | `POMELO_ORBIT_ORBIT__NODE_ID`，省略时回退规范化宿主机名，用于决定当前节点启用接入 |
| 认证 | 通过可信环境注入 `POMELO_ORBIT_MCP__ACCESS_TOKEN`，值为个人 PAT |

更新配置后建立新 MCP 进程。若将 `mcp.stdio.enabled`（`POMELO_ORBIT_MCP__STDIO__ENABLED`）设为 `false`，`pomelo-orbit mcp` 会在打开数据库前向标准错误输出提示并快速退出，不影响 `serve`、`worker`、`cli` 或 Web AI 助手。

本地 stdio 在每次工具调用前校验 PAT：令牌无效、过期或账号已禁用返回 `unauthorized`；访问实例数据库失败返回 `service_unavailable`（不暴露底层连接串，先排查数据库连通性与配置根目录，无需盲目轮换令牌）；其余异常返回 `internal_error`，详见[故障定位](../operations/troubleshooting.md)。

stdio 模式的标准输出只传协议，诊断写标准错误或日志文件。省略 `mcp` 子命令会启动默认服务入口。

## 先确认项目

按以下顺序调用，读取资源前先回读确认项目：

| 工具 | 参数与检查 |
| --- | --- |
| `orbit_list_projects` | `{}`，核对项目 ID、编码和名称 |
| `orbit_select_project` | `{"project_id":"<真实项目 ID>"}` |
| `orbit_get_current_project` | `{}`，回读项目、环境和网关摘要 |
| `orbit_list_applications` | `{}`，读取该项目业务应用 |

选择要求项目存在且当前用户是成员。选择与回读均返回 `project`、`environment_ready` 和 `gateway_ready`，并附上已有的环境、当前节点 ID（`current_node_id`）、当前节点启用接入（`active_access_id`）、网关和网关服务摘要。`environment_ready` 为 `true` 要求项目存在环境且**当前 Orbit 节点已启用一条接入方式**；就绪标志反映配置记录，运行状态可通过运行时工具查询。

选择属于当前 MCP 会话，各会话互不干扰；新建连接、HTTP 会话超时回收或 Orbit 服务重启后需重新选择。切换项目后回读确认，再执行写入；浏览器的当前项目与该会话独立。

| 调用前提 | 可用操作 |
| --- | --- |
| 项目成员 | CI 配置、运行、仓库制品与运行输出查询、删除终态运行（删除仅校验环境本体与工作区修订，通过当前节点启用接入清理文件，且保留已推送仓库制品）。另可查询与配置应用、版本、组件及服务，预览 Compose，以及操作项目级 Cloudflare DNS（`orbit_get_dns_config`、`orbit_list_dns_domains`、`orbit_set_dns_domain_enabled`、`orbit_list_dns_zones` 与 `orbit_*_dns_record`，无需环境或网关）。复制服务时校验目标项目环境和修订号。未选择项目时返回 `project_not_selected` |
| 项目已配置环境且当前节点已启用接入 | CI 触发、重试、取消、等待与阶段日志，有环境且当前节点启用接入即可在无网关项目使用。此级还包括服务状态核对及确认、部署、日志与运行时诊断 |
| 环境已绑定网关且有网关服务记录 | 网关、路由、证书、路由同步与 Traefik 诊断 |

缺少环境本体或网关记录时返回 `project_not_ready`；环境本体已存在但当前节点尚未启用接入时，`orbit_get_current_project` 返回 `environment_ready: false`，仍可调用 `orbit_get_project_environment`、`orbit_create_environment_access`、`orbit_activate_environment_access` 完成当前节点配置与启用，而执行类工具会返回 `environment_access_not_selected`。Web AI 助手固定在当前项目，跨项目选择会返回 `project_scope_fixed`。

## 工具集与调用契约

HTTP MCP、本地 stdio MCP 与 Web AI 助手使用同一套工具契约。会话以 `Toolsets` 选择注册的工具集，省略表示全部，显式空列表表示零工具。`ReadOnly` 会去掉数据库写、部署派发、环境探测、证书生成及外部 DNS 写等工具。只读会话仍可选择项目与预览。客户端通过 `tools/list` 获取该连接实际可调用的名称和参数。Web 上的工具范围和“只读排查”会传入助手的 MCP 会话，操作步骤见 [AI 助手](../guides/assistant.md)。

| 工具集 | 能力与常用工具 |
| --- | --- |
| `core` | 项目选择与回读、环境本体读取/更新、多接入增删改/节点启用与探测 |
| `cd_config` | 应用与版本、组件声明、服务配置与状态核对 |
| `cd_deploy` | 部署、停止、重启、取消、等待、日志、`orbit_runtime_*` 诊断与 `orbit_verify_deployment` |
| `cd_ingress` | 网关、路由、证书、Traefik、DNS |
| `ci_config` | 共享仓库、凭据元数据、制品库、阶段模板与流水线模板，以及项目流水线实例化、节点编辑、模板更新预览与应用、快照读取 |
| `ci_run` | 运行与制品查询、触发、重试、取消、删除、终态等待与阶段日志。只读会话保留五个查询工具、等待和日志工具 |

写入成功时，读取 `operation`、`resource_ids` 以及操作返回的业务对象。数据库多步写入在提交后返回结果。

| 操作 | 调用要点 |
| --- | --- |
| 环境与多接入 | `orbit_get_project_environment` 返回环境本体、`current_node_id`、`local_display`、`active_access_id` 与 `accesses`（永不返回 SSH 私钥）。`orbit_update_project_environment` 更新物理环境的 `platform` 与 `workspace_root`。`orbit_create_environment_access` 新增 `local` 或 `ssh` 接入（参数 `name`、`target_type`、可选 `ssh` 与 `activate`；单环境至多 1 条 `local`）；`orbit_update_environment_access` 按 `access_id` 修改名称、`ssh` 连接字段或通过 `bind_to_node` 认领未绑定的 `local` 接入；`orbit_delete_environment_access` 按 `access_id` 删除无活动任务的接入；`orbit_activate_environment_access` 按 `access_id` 设为当前节点启用接入（启用未绑定 `local` 时自动认领）。`orbit_probe_project_environment` 接收可选 `access_id`（省略时探测当前节点启用接入），属外部写工具，不在数据库事务内执行，`ReadOnly` 会话隐藏上述全部写与探测工具 |
| 更新应用 | `orbit_update_application` 接收 `application_id` 及要更新的 `name` 或 `code` |
| 版本生命周期 | `orbit_preview_version` 渲染 Compose，`orbit_fork_version` 接收来源 `version_id` 与新 `label`，`orbit_unpublish_version` 将版本改回草稿 |
| 组件配置 | `orbit_delete_version_component` 接收 `version_id` 与 `component_id`。`orbit_update_version_component_advanced` 整组替换 `resources`、`tmpfs`、`ulimits`，应先读取当前版本并保留需要的值 |
| 服务查询与删除 | `orbit_list_services` 在所选项目分页，支持 `application_id`、`status`、`search`。`orbit_get_service` 读取配置，`orbit_delete_service` 删除已停止或故障的服务 |
| 跨项目复制 | `orbit_copy_service` 接收源 `service_id`、`target_project_id`、`copy_all_versions`、目标 `deployment_directory` 和 `environment_target_revision` |
| 服务状态核对 | 先用 `orbit_preview_service_status_check` 读取观测差异，再用返回的 `token` 与选中的 `service_id` 调用 `orbit_confirm_service_status_check` |
| 部署记录 | `orbit_list_deployments` 支持分页以及应用、状态、搜索与日期过滤，`orbit_cancel_deployment` 接收活动操作的 `deployment_id` |
| 网关配置 | `orbit_get_gateway` / `orbit_list_gateways` 返回 `has_dns_api_token` 只读状态（反映项目级 Cloudflare DNS API Token 是否已配置）；`orbit_update_gateway` 管理网关域名、入口与 ACME profile/邮箱，不接收或清空 `dns_api_token` |
| 域名与 DNS | `orbit_get_dns_config` 只读返回当前项目 Cloudflare DNS 凭据状态（`provider`、`configured`、`gateway_uses_dns01`、`updated_at`，永不返回明文 Token）；`orbit_list_dns_domains` 列出 Token 可访问的全部域名及失效已选项；`orbit_set_dns_domain_enabled` 按 `zone_id` 与必填布尔 `enabled` 启用、禁用或移除白名单项；`orbit_list_dns_zones` 与 `orbit_*_dns_record` 仅列出和操作已启用域名（未启用返回 `dns_zone_not_enabled`）。上述 DNS 工具仅要求选定项目，不依赖环境或网关 |
| 路由、证书与发布 | `orbit_create_route` 与 `orbit_update_route` 统一管理规则、启用状态及 HTTPS/证书配置（`https_mode` 支持 `http`/`letsencrypt_http`/`letsencrypt_dns`/`mkcert`/`manual`，`manual` 需传 `pem_content`，`mkcert` 更新支持 `regenerate_cert`）；HTTP 路由支持可选 `strip_prefix`（仅 `path_prefix` 不为 `/` 时可开启；编辑将 `path_prefix` 改回 `/` 或切换协议为 `tcp` 时须显式传 `strip_prefix=false`）。`orbit_list_routes` / `orbit_get_route` 返回 `strip_prefix`、`sync_status`、`synced_at` 与 `cert_summary`（不返回私钥或 PEM 原文）。`orbit_enable_route` / `orbit_disable_route` 立即落库期望状态，`orbit_delete_route` 删除已禁用路由；同步仅支持单条操作：`orbit_preview_route_sync` 互斥接收 `route_id`（发布或撤下现有路由）或 `orphan_route_name`（预览清理状态检查发现的已删除 Orbit 孤儿发布），返回单条 `item` 与 `external_file_changed`，再将其 `route_id`、`business_hash` 与 `publication_hash` 传给 `orbit_confirm_route_sync`（支持 `force_overwrite`）完成提交 |
| Traefik 与状态检查 | `orbit_check_route_status` 通过单次 Traefik API 拉取 `@file` 资源并与数据库期望配置批量比对（含 `strip_prefix` 对应的 `stripPrefix` 中间件及前缀校验）；`orbit_list_traefik_routes` 查询运行中的路由器；`orbit_get_traefik_route_config` 读取网关面板域名、HTTPS 状态及 `http01_available`/`dns01_available`/`acme_challenge_hint` |

## CI 配置与运行结果

共享 CI 资源的变更会影响使用它们的项目。`orbit_list_credentials` 和 `orbit_get_credential` 仅返回凭据元数据。用 `orbit_instantiate_pipeline` 从共享模板创建项目流水线。同步模板时，先调用 `orbit_preview_pipeline_template_update` 或 `orbit_preview_pipeline_stage_template_update`，再把预览返回的版本号传给对应的 `apply` 工具。`orbit_get_pipeline_snapshot` 按 `snapshot_id` 回读运行使用的配置。

| 工具 | 参数与检查 |
| --- | --- |
| `orbit_list_pipeline_runs` | 可选 `pipeline_id`、`repository_id`、`date_from`、`date_to`（RFC 3339），以及 `page`、`per_page`。从 `runs` 读取结果 |
| `orbit_get_pipeline_run` | 传 `run_id`，读取 `run.pipeline_id`、`run.status` 和 `run.stages`。阶段日志使用 `stages[].id` |
| `orbit_trigger_pipeline`、`orbit_retry_pipeline_run` | 触发传 `pipeline_id` 和可选 `repository_ref`。重试前先读取来源运行，再传来源 `run_id`。两者都返回新运行的 `resource_ids.run_id` 和 `resource_ids.pipeline_id`，重试另返回 `source_run_id`。Web AI 助手每轮对同一流水线最多发起一次触发或重试 |
| `orbit_wait_pipeline_run` | 每次触发或重试后，把新 `run_id` 传给等待工具。可选 `timeout_seconds` 默认 300，范围 1–1800。核对 `run_id`、`timed_out` 和 `status`。`ran_to_completion` 表示成功，`faulted` 或 `canceled` 是其他终态，超时则报告当前状态并保留原 ID 继续查询 |
| `orbit_pipeline_stage_log` | 传 `run_id`、`stage_run_id` 和可选字节 `offset`、`max_bytes`（默认 65536，上限 262144）。用返回的 `offset` 续读。`truncated` 表示有剩余字节，`is_complete` 表示阶段终态。阶段终结且剩余日志读完后停止 |
| `orbit_list_pipeline_run_artifacts`、`orbit_list_artifacts`、`orbit_get_artifact` | `orbit_list_pipeline_run_artifacts` 按 `run_id` 同时返回本次构建的全部容器镜像制品 `artifacts`（远程推送与本地镜像，含 `storage_type`）与运行输出 `outputs`（`command`/`file`）；`orbit_list_artifacts` 分页检索当前项目的容器镜像制品（可选 `storage_type` 取 `registry`/`local`、`artifact_registry_id`、`repository_id`、`pipeline_id`、`image_name`、`search`、`page`、`per_page`）；`orbit_get_artifact` 用 `artifact_id` 回读单条镜像制品（含 `storage_type`、仓库坐标、远端 digest、本地 SHA256、源码提交与生成版本血缘）后再决定部署 |
| `orbit_cancel_pipeline_run`、`orbit_delete_pipeline_run` | 两者均传 `run_id`。取消用于等待中或运行中的记录，删除会移除终态记录及关联的本地或 SSH 运行文件 |

## 部署结果

先按[服务](../guides/services.md)准备版本、变量、预览和部署目录，再调用写入工具。

| 工具 | 检查结果 |
| --- | --- |
| `orbit_deploy` | 保存 `resource_ids.deployment_id`，在 `deployment.command_text` 查看部署命令 |
| `orbit_deployment_status` | 查询该次操作状态 |
| `orbit_deployment_logs` | 按 ID 和 `offset` 读取增量日志，保留新 offset |
| `orbit_wait_deployment` | 可选 `timeout_seconds` 默认 300（范围 1–1800）；等待期间 HTTP MCP 每 25s 发送 SSE 保活注释，客户端提供 `progressToken` 时同步推送进度通知；同时检查 `timed_out` 和实际终态 |

MCP 调用本身不执行数据库迁移，本地 stdio 模式也不启动 HTTP 服务或 Worker。异步构建与部署仍由实例 Worker 进程执行，停止客户端、HTTP 会话失效或等待超时后仍需查询原记录。

工具可进行真实写入，日志与 Compose 结果也可能包含秘密。发送给代理前明确授权范围和可共享内容。
