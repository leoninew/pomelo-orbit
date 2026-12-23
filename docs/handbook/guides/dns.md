# DNS 解析

“DNS 解析”页面（以及本地 [`pomelo-orbit cli dns`](../reference/cli.md#管理-cloudflare-dns) 与 [MCP](../reference/mcp.md)）直接调用 Cloudflare，管理当前项目已启用域名下的 A 和 CNAME 记录。它使用当前项目在域名管理中保存的 Cloudflare DNS API Token，不依赖网关开启 ACME，网关容器无需运行。

## 准备 Token 与可用域名

1. 在 Cloudflare 为所需 Zone 授予 `Zone Read` 和 `DNS Edit` 权限。
2. 打开“DNS 解析”，点击工具栏“新增解析”右侧的“域名管理”（或空态引导链接），进入域名管理页。
3. 点击域名管理页工具栏的“API Token”（或未配置时的“配置 API Token”），在页内模态窗中查看（默认遮罩、可显隐）、保存、更换或删空保存以清空项目级 Cloudflare DNS API Token（加密存储于当前项目；项目初始化选择 DNS-01 时填写或使用默认 Token 也会直接保存于此）。
4. 域名管理页列出该 Token 在 Cloudflare 托管的全部域名、Cloudflare 状态与项目启用状态，通过操作列的“启用 / 禁用”按钮即时生效（失效条目支持点击“移除”清理）；新增、删除域名等域级操作可点击链接跳回 Cloudflare 控制台完成。

可见域名范围取决于 Token 权限，可能覆盖多个项目或环境。通过项目级可用域名白名单隔离范围后，Web、CLI 与 MCP 仅允许列出和操作当前项目已启用的域名（未启用会返回 `dns_zone_not_enabled`）；若已启用域名在 Cloudflare 上游被移除或失权，可在域名管理页点击“移除”清理。

## 管理记录

1. 打开“DNS 解析”，选择已启用的可用域名（Zone）和记录类型，搜索现有记录。
2. 新建时填写名称、类型、记录值、TTL 和代理状态。
3. 编辑时可修改记录值、TTL 和代理状态，名称和类型只读。
4. 保存后重新查询，从实际客户端检查解析。删除前确认受影响的服务。

| 项目 | 当前规则 |
| --- | --- |
| 可用域名 | 仅加载当前项目在域名管理中已启用且 Cloudflare 仍可访问的 Zone；未启用任何域名时展示空状态并引导进入域名管理启用 |
| 记录类型 | 查询可筛选常见记录类型；新增、编辑和删除仅限 A 和 CNAME，记录内容与冲突由 Cloudflare 判断 |
| TTL | `1` 为自动，否则 30–86400 秒；实际可用值受上游套餐限制 |
| Cloudflare 代理 | 启用时使用自动 TTL；可代理的协议和端口受 Cloudflare 限制 |

## 写入与排障

DNS 创建、编辑和删除**立即写入 Cloudflare**，独立于路由同步。请求超时后先刷新上游记录，确认是否已写入，再决定是否重试。

| 症状 | 检查 |
| --- | --- |
| 提示未启用域名或列表为空 | 前往域名管理确认目标域名已启用，或核对当前项目 Token 的 Zone 授权 |
| 无 Zone 或权限不足 | 当前项目 Cloudflare DNS API Token、Zone 授权及 `Zone Read` / `DNS Edit` 权限 |
| 记录存在但解析仍旧 | 客户端缓存、TTL、代理及实际使用的解析器 |
| 地址正确但访问失败 | [路由](./routes.md)、端口、TLS 与下游服务 |

项目 Cloudflare DNS API Token 归属于项目级 DNS 配置，与[网关](./gateway.md) ACME 配置解耦：网关 ACME 切回 `http` 或未启用**不会**清空项目 Token；若当前网关正在使用 `dns` 或 `http-dns`，需先切换网关 ACME profile 后才允许清空 Token，更换 Token 后需重新部署网关以刷新 Traefik 容器中的 `CF_DNS_API_TOKEN`。
