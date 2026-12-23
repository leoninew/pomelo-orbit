# 环境与运维 CLI

本地 CLI 提供环境管理（`cli env`）与 Cloudflare DNS 管理（`cli dns`）。它使用与实例匹配的程序和配置，[配置根目录与认证方式](./mcp.md#配置客户端)与本地 MCP 相同，当前节点按 `orbit.node_id`（默认规范化宿主机名）解析。

下面命令从本地 Bash 发起。在实例配置根目录运行，`pomelo-orbit` 表示已准备的程序；秘密通过可信环境注入。

## 查找目标与管理节点接入

```bash
pomelo-orbit cli env --help
pomelo-orbit cli env list --json
pomelo-orbit cli env access list --project demo --json
pomelo-orbit cli env access activate --project demo --access prod-ssh --json
```

- `cli env list` 只列出当前成员可见、且**当前 Orbit 节点当前启用的接入为 SSH** 的项目。文本模式输出 `code\tname\taccess_name\tuser@host:port`；`--json` 额外包含 `node_id`、`access_id` 与 `access_name`。列表可见不代表 SSH 已通过探测。
- `cli env access list --project CODE [--json]` 列出该项目环境的全部接入（含 `local` 与 `ssh`），标注当前节点启用状态、绑定节点、待认领状态及 SSH 凭据/指纹摘要。
- `cli env access activate --project CODE --access ID_OR_NAME [--json]` 将指定接入（按接入 ID 或名称匹配）设为当前 Orbit 节点的启用接入；若目标为未绑定节点的存量 `local` 接入且平台匹配，将同时完成认领。
- 后续 `--project` 使用**精确项目编码**，不同于 MCP 的项目 ID。

## 执行命令

```bash
# 将 demo 换为真实项目编码；目标需有对应程序
pomelo-orbit cli env exec --project demo --json -- whoami
# 可选通过 --access 临时指定该项目的某条 SSH 接入（ID 或名称），不改变当前节点默认启用接入
pomelo-orbit cli env exec --project demo --access vpn-ssh --json -- whoami
```

| 参数或结果 | 规则 |
| --- | --- |
| `--` 后的参数 | 按程序与字面参数执行；管道、重定向需显式调用 shell |
| `--access` | 可选，指定目标 SSH 接入的 ID 或名称；省略时使用当前节点已启用的 SSH 接入 |
| `--workdir` | 默认环境工作区，也可指定目标绝对路径或 `~/...` |
| `--timeout` | 默认 60 秒，范围 1–300 秒 |
| `--stdin` | 显式读取本地输入，最多 64 KiB；默认发送 EOF |
| 输出 | stdout 与 stderr 合计最多 1 MiB，超限状态为 `output_limit` |

Windows 目标按实际程序使用 `whoami.exe` 等名称。本地 Bash 不改变远端程序或解释器。

JSON 返回状态、远端退出码、时长和文本；非法 UTF-8 会被替换并标记，不用于无损二进制传输。自动化同时检查状态与进程退出码：

| 状态 | 直接运行二进制时的退出码 |
| --- | --- |
| `exited` | 远端 0–255，`exit_code=0` 为正常退出 |
| `timed_out` | 124 |
| `output_limit` / `access_or_target_changed` | 125 |
| `transport_lost` 或一般平台错误 | 255 |
| 参数 / 取消 / 配置错误 | 可能分别为 2 / 130 / 1 |

SSH 使用受管凭据并校验主机指纹，首次连接可能记录指纹。超时、连接丢失或本地取消后，先核对远端实际结果，再重试写入。

## 交互 SSH

```bash
pomelo-orbit cli env ssh --project demo
# 可选指定 SSH 接入（ID 或名称）
pomelo-orbit cli env ssh --project demo --access vpn-ssh
```

stdin 和 stdout 都需 TTY；省略项目时可交互选择，`--access` 省略时使用当前节点已启用的 SSH 接入。`Ctrl+]` 本地断开，`Ctrl+C` 通常传给远端 shell。会话有连接、空闲与总时长限制。

## 后台端口转发

```bash
pomelo-orbit cli env forward start --project demo -p 15432:5432
pomelo-orbit cli env forward start --project demo --access vpn-ssh -p 15432:5432
pomelo-orbit cli env forward status -p 15432 --json
pomelo-orbit cli env forward stop -p 15432
```

格式为 `LOCAL:REMOTE`，端口范围 1–65535；`--access` 可选指定 SSH 接入（ID 或名称），省略时使用当前节点已启用的 SSH 接入。远端连接 SSH 主机的回环端口，本地只监听回环地址。

启动会派生后台进程。使用相同 OS 用户、配置根目录运行 `status` / `stop`，本地记录在 `data/cli/forward/` 的用户隔离目录。管理命令不打开业务数据库或校验 PAT；PAT 撤销也不能代替停止转发。

## 管理 Cloudflare DNS

`cli dns` 管理当前项目的 Cloudflare DNS 凭据、可用域名白名单、Zone 与记录，不启动 WebAPI、Worker 或数据库迁移，也不依赖网关容器运行。`--project` 使用**精确项目编码**；成员权限与参数校验与 Web / MCP 同源。

```bash
pomelo-orbit cli dns --help
pomelo-orbit cli dns config get --project demo --json
printf '%s' "$CF_API_TOKEN" | pomelo-orbit cli dns config set --project demo --token-stdin --json
pomelo-orbit cli dns config clear --project demo --json
pomelo-orbit cli dns domains list --project demo --json
pomelo-orbit cli dns domains enable --project demo --zone <ZONE_ID> --json
pomelo-orbit cli dns domains disable --project demo --zone <ZONE_ID> --json
pomelo-orbit cli dns zones --project demo --json
pomelo-orbit cli dns records list --project demo --zone <ZONE_ID> --type A,CNAME --search api --page 1 --per-page 50 --json
pomelo-orbit cli dns records create --project demo --zone <ZONE_ID> --name api.example.test --type A --content 203.0.113.10 --ttl 1 --proxied=false --json
pomelo-orbit cli dns records update --project demo --zone <ZONE_ID> --record <RECORD_ID> --content 203.0.113.20 --ttl 1 --proxied=false --json
pomelo-orbit cli dns records delete --project demo --zone <ZONE_ID> --record <RECORD_ID> --json
```

| 子命令 / 参数 | 规则 |
| --- | --- |
| `dns config get` | 查询当前项目 Cloudflare DNS Token 配置状态（不输出明文 Token）；文本输出 `provider\tconfigured\tgateway_uses_dns01\tupdated_at`，`--json` 返回 `{"config":{...}}` |
| `dns config set` | 保存或更换项目级 Cloudflare DNS API Token；二选一传 `--token-stdin`（推荐，避免进 shell 历史）或 `--token`；若网关正在使用 DNS-01，提示重新部署网关生效 |
| `dns config clear` | 清空项目级 Cloudflare DNS API Token；若网关 ACME 当前使用 `dns` / `http-dns`，将返回冲突错误并拦截 |
| `dns domains list` | 列出当前项目 Token 可访问的全部 Cloudflare 域名及本地失效已启用条目；文本输出 `id\tname\tstatus\tenabled\tavailable\tupdated_at`，`--json` 返回 `{"domains":[...]}` |
| `dns domains enable` / `disable` | 启用或禁用目标 `--zone`（启用前会校验 Cloudflare 存在性；禁用可幂等移除上游已不可访问的失效项） |
| `dns zones` | 列出当前项目在域名管理中已启用且项目 Cloudflare Token 仍可访问的 Cloudflare Zone；文本输出 `id\tname`，`--json` 返回 `{"zones":[...]}` |
| `dns records list` | 仅限当前项目已启用的 Zone（未启用返回 `dns_zone_not_enabled`）；支持 `--type`（逗号分隔如 `A,CNAME` 或重复传参）、`--search`、`--page`（默认 `1`）与 `--per-page`（默认 `50`，范围 `1–100`）；文本输出 `id\tname\ttype\tcontent\tttl\tproxied\tproxiable` |
| `dns records create` / `update` | 仅限已启用 Zone 且仅支持 `A` 与 `CNAME` 记录；`--ttl 1` 表示自动，启用 `--proxied` 时强制使用自动 TTL；`update` 保留原名称与类型，仅改记录值、TTL 与代理状态 |
| `dns records delete` | 仅限已启用 Zone 且仅支持删除 `A` 与 `CNAME` 记录；操作**立即写入外部 Cloudflare** |
| 错误与退出码 | 参数缺失或校验失败返回退出码 `2`；其余权限、冲突、未配置 Token 或上游失败返回 `255`；传 `--json` 时在标准输出返回 `{"state":"platform_error","error":...}` |
