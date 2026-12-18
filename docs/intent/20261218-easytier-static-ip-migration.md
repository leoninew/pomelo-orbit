# Intent / 意图：20261218-easytier-static-ip-migration

最后修改时间: 2026-12-18 14:27:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- 当前通过 `tencent-cloud` 部署的 EasyTier 中转节点（`11010/tcp`）连接了多台云主机与本地 Windows 机器，但绝大多数节点使用默认 `dhcp = true` 共享 `10.126.126.0/24` 地址池。节点上下线或重连时 IP 会频繁漂移，直接导致：
  1. Pomelo Orbit 中写死裸 IP 的 SSH Environment Access 失联或触发主机指纹校验失败；
  2. Cloudflare `preflite.cn` 下的内网泛域名 A 记录（`*.wangm` / `*.leon` / `*.think` / `*.guohua`）指向错乱，影响各机 Traefik + HTTPS 服务访问；
  3. 本机开发 Orbit 直连腾讯云 Postgres（原 `10.126.126.7:5432`）存在跳 IP 断连风险。
- 目标：在 `tencent-cloud` 部署并加固独立的 `easytier-web-embed` 中心控制台与 Config Server（WSS 经 Traefik 443 代理），按「方案 2（整齐分段）」为全部受控云主机与本地机分配固定静态 IP 并接入中心管控，同步完成 Cloudflare 泛域名 + 独立 SSH 主机名解耦与 Orbit SSH 域名接入收口。

## Scope / 范围

- **本轮交付**：
  1. 修复 `tencent-cloud` 宿主机 EasyTier 路由脑裂并锁定静态 IP；
  2. 在 `tencent-cloud` 通过 Orbit 部署独立的 `easytier-web` 应用（`easytier-web-default`）及两条 Traefik 443 路由（`easytier.preflite.cn`、`easytier-ws.preflite.cn`），完成安全加固（`--disable-registration`、清理内置默认弱口令账号 `admin`/`user`）；
  3. 按方案 2 静态分段迁移可控云主机（`lhins-osbhqjwm` -> `.11`、`ubuntu-cn-east-3-4pg9` -> `.12`）与可控 Windows 节点（`wh-zl-wangm25` -> `.21`、`DESKTOP-5C03B03` -> `.22`、`WIN-QRO2M48AF7N` -> `.23`、`Think-assistant/guohua` -> `.24`），并统一接入 `easytier-web` Config Server；
  4. 更新本地开发配置（`.env` / `.env.development`）对云端 Postgres 的指向（`.7` -> `.11`），更新 Cloudflare `preflite.cn` 泛域名与 SSH 主机 A 记录，切换 Orbit SSH Access 为域名并完成 `probe` 验指纹；
  5. 冻结发布 `easytier-web` 版本并评估/整理旧 `easytier-default` 中转服务。
- **范围边界**：
  - 不修改 Pomelo Orbit 后端业务代码（Orbit 原生支持 SSH 域名和主机指纹校验）；
  - 无 Orbit/SSH 权限的外部节点（如 `0cafebdf-vm9agY` 预留 `.13`）及临时设备（如 `Huis-MacBook-Pro.local` 留 `.1~.9` DHCP 区）不在本轮强制改造范围内，记录在案备查；
  - 所有仓库文档不记录任何网络密钥、数据库口令或登录凭据。

## Acceptance criteria / 验收标准

- A01：`easytier-web-default` 稳定运行且持久化 `et.db`，`https://easytier.preflite.cn/` 返回 200 且 `api_host` 正确，`wss://easytier-ws.preflite.cn/` 握手返回 101，注册接口返回 403 且无默认弱口令账号。
- A02：可控云主机与 Windows 节点均完成方案 2 静态 IP 迁移（`dhcp = false`）并稳定在线，重启/重连后 IP 不再跳动；已接入 Config Server 的节点在 `easytier-web` 可见在线。
- A03：本机到腾讯云 Postgres（`10.126.126.11:5432`）连通，本地 Orbit / `pomelo-orbit-mcp` / `task cli` 工作正常。
- A04：Cloudflare `preflite.cn` 的 `*.wangm` / `*.leon` / `*.think` / `*.guohua` 泛域名与显式 SSH 主机 A 记录全部指向新静态 IP，不命中 `*.preflite.cn`。
- A05：Orbit 中各内网项目的 SSH Environment Access 均已切换为稳定域名并通过 `probe`（主机指纹匹配）。

## Workload and decomposition / 工作量与拆分

- 属于单主责（`架构`）连续实施的运维与基础设施治理变更，不拆分子任务文档；使用同一套 `intent` / `plan` / `verification` 记录，并在 Conflua 频道 `0SJJ69S9803SQ` 通过频道 `Task` 维护各阶段动态状态与依赖。

## Questions and decisions / 未决问题与决定

- **应用归属与传输协议**（频道 `0SJJ69S9803SQ` `seq: 5, 7, 15`）：新建独立应用 `easytier-web`（因 Orbit `remapServiceComponents` 禁止 1 组件服务直切 2 组件版本），Config Server 走 `ws` 经 Traefik 443 反代为 `wss://easytier-ws.preflite.cn/`，控制台走 `https://easytier.preflite.cn/`，无需新开云端端口。
- **安全加固**（频道 `0SJJ69S9803SQ` `seq: 19`）：完成管理员注册后关闭公开注册（`--disable-registration`），提权新账号为管理员并删除默认 `admin`/`user`。
- **静态 IP 规划**（频道 `0SJJ69S9803SQ` `seq: 24`）：采用方案 2（整齐分段）：`.1~.9` 临时 DHCP 保留；`.11~.19` 云主机；`.21~.49` 本地/办公 Windows 节点。

## Risks and review / 风险与审查记录

- **切换顺序风险**：本机 Orbit 依赖腾讯云 Postgres（EasyTier IP），切换 `tencent-cloud` 宿主机（`.7 -> .11`）和本机（`.2 -> .21`）时会短暂中断数据库连接；已确认公网 `ssh tencent` 和 `ssh huawei` 随时可带外兜底。
- **远程 Windows 失联风险**：`DESKTOP-5C03B03`、`WIN-QRO2M48AF7N`、`guohua` 仅通过 EasyTier 提供 SSH，必须在改动前保留本地静态 TOML 兜底并验证 `--config-dir` + `--config-server` 协同工作机制（先在公网可达的 `huawei-cloud` 试跑验证）。
- **用户授权来源**：Conflua 频道 `0SJJ69S9803SQ` 消息 `seq: 7, 12, 15, 19, 23, 24` 明确授权连续实施并采用 SpecFlow 记录整体进度。
