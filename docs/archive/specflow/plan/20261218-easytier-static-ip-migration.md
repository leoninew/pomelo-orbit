# Plan / 计划：20261218-easytier-static-ip-migration

最后修改时间: 2026-12-18 14:27:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：[20261218-easytier-static-ip-migration.md](../intent/20261218-easytier-static-ip-migration.md)（`Accepted`）
- 覆盖验收标准：`A01` ~ `A05`

## Technical decisions / 技术设计与决策

### 1. 方案 2 静态 IP 分配表（`10.126.126.0/24`）

| 分段 | 静态 IP | EasyTier Hostname | 对应 Orbit 项目 / 角色 | 迁移前 IP | 域名规划（`preflite.cn`） |
| --- | --- | --- | --- | --- | --- |
| 临时 DHCP | `.1 ~ .9` | — | 临时/未纳管设备（如 `Huis-MacBook-Pro.local`） | `.4` | — |
| 云主机 `.11~.19` | `10.126.126.11/24` | `lhins-osbhqjwm` | `tencent-cloud` 宿主机（Postgres 承载） | `.7` | `tencent.et.preflite.cn` |
| 云主机 `.11~.19` | `10.126.126.12/24` | `ubuntu-cn-east-3-4pg9` | `huawei-cloud`（公网 `121.36.229.119`） | `.6` | `huawei.et.preflite.cn` |
| 云主机 `.11~.19` | `10.126.126.13/24` | `0cafebdf-vm9agY` | `teleagent`（预留，本轮无 SSH） | `.1` | `teleagent.et.preflite.cn`（预留） |
| 本地机 `.21~.49` | `10.126.126.21/24` | `wh-zl-wangm25` | `wh-zl-wangm25`（当前本机 Windows） | `.2` | `*.wangm.preflite.cn` + `ssh.wangm.preflite.cn` |
| 本地机 `.21~.49` | `10.126.126.22/24` | `DESKTOP-5C03B03` | `desktop-5c03b03`（Windows） | `.5` | `*.leon.preflite.cn` + `ssh.leon.preflite.cn` |
| 本地机 `.21~.49` | `10.126.126.23/24` | `WIN-QRO2M48AF7N` | `orbit.think.preflite.cn`（Windows） | `.3` | `*.think.preflite.cn` + `ssh.think.preflite.cn` |
| 本地机 `.21~.49` | `10.126.126.24/24` | `Think-assistant` | `guohua`（`国华-claw`，Windows，已验证指纹匹配） | `.8` | `*.guohua.preflite.cn` + `ssh.guohua.preflite.cn` |

### 2. Config Server 与本地静态配置协同策略

- **实测先行**：先在公网 SSH 可达的 `huawei-cloud` 验证 `easytier-core --config-dir <dir> --config-server wss://easytier-ws.preflite.cn/<username>` 行为——确认本地 `config.d/*.toml`（静态 IP + `dhcp = false`）立即建链防失联，同时节点自动上线注册到 `easytier-web` 控制台并接受后续 Web 下发/覆盖。
- **Windows 端复用现有服务**：`wh-zl-wangm25`、`DESKTOP-5C03B03`、`WIN-QRO2M48AF7N` 均运行 Windows 系统服务 `easytier-gui`（`easytier-gui.exe --config-dir ... --rpc-portal 127.0.0.1:15999 ... --daemon`），已核实该二进制原生支持 `--config-server` 与 `--config-dir`；改造方式为备份并更新 `config.d/*.toml` 为静态 IP（并清理本机 `disable_p2p = true` / `need_p2p = true` 冲突项），同时按实测结果在服务 `binPath` 补加 `--config-server` 并平滑重启。
- **域名解耦避坑**：因 Cloudflare 存在 `*.preflite.cn -> 111.229.185.157`，而本地服务使用三级泛域名 `*.leon.preflite.cn`，Orbit SSH 不能直接填二级域 `leon.preflite.cn`（除非显式建二级 A 记录）；统一使用 `ssh.<alias>.preflite.cn`（由对应 `*.<alias>.preflite.cn` 直接覆盖，无需重复维护两套 A 记录，也可额外为云主机建 `*.et.preflite.cn`）。
  - *注*：`ssh.leon.preflite.cn` 天然命中 `*.leon.preflite.cn`！只维护一份 `*.leon/think/wangm/guohua.preflite.cn` 泛域名 A 记录即可同时服务 Traefik 应用与 Orbit SSH，零冗余且不与 `*.preflite.cn` 冲突。

### 3. 零锁死切换顺序与恢复安排

1. **前置已完成**：`easytier-web-default` 已上线加固，腾讯云宿主机已暂锁 `.7` 保住数据库链路。
2. **先验云端试水节点**：迁移 `huawei-cloud`（`ssh huawei` 带外可达）到 `.12` + `--config-server`，实测验证 `--config-dir` + `--config-server` 协同效果及 `easytier-web` 设备上线。
3. **迁移远程 Windows 节点（由远及近）**：先在 `tencent-cloud` 仍在 `.7`（本机 Orbit / `task cli` 全程在线）的窗口内，逐台迁移：
   - `WIN-QRO2M48AF7N`（`.3 -> .23`）-> 立刻验证 `10.126.126.23:22` 可达；
   - `DESKTOP-5C03B03`（`.5 -> .22`）-> 立刻验证 `10.126.126.22:22` 可达；
   - `guohua` / `Think-assistant`（`.8 -> .24`，先更新 Orbit SSH 为 `.8` 验通再切 `.24`，或确认访问权限）；
4. **更新 Cloudflare 泛域名与 Orbit SSH 域名**：更新 `*.leon` / `*.think` / `*.wangm` / `*.guohua`（以及云主机 `tencent.et` / `huawei.et`），将对应 Orbit SSH Access `host` 切为 `ssh.<alias>.preflite.cn` 并 `probe` 验指纹。
5. **切换本机 `wh-zl-wangm25`（`.2 -> .21`）与 `tencent-cloud` 宿主机（`.7 -> .11`）**：
   - 先切本机 `wh-zl-wangm25` 到 `.21` 并清理矛盾 P2P flag，验证本机仍能连 `.7:5432` 与各远程节点；
   - 最后通过 `ssh tencent` 将 `lhins-osbhqjwm` 切到 `.11` + `--config-server`，同步更新本机项目 `.env` / `.env.development` 中的 `10.126.126.7` -> `10.126.126.11`（不提交到 Git），提示用户重启本地开发 Orbit 进程（按仓库规则不擅自重启开发服务器）或验证 `task cli` 直连 `.11:5432` 正常。
6. **收尾整理**：冻结发布 `easytier-web` 版本 `2.6.4-ws`，评估旧 `easytier-default` 中转服务元数据对齐，完成整体验证记录。

## Implementation steps / 实施步骤

1. **T1（已完成）**：现状摸排与 `tencent-cloud` 宿主机路由脑裂修复（暂锁 `.7`）。
2. **T2（已完成）**：部署独立 `easytier-web` 应用与 `easytier.preflite.cn` / `easytier-ws.preflite.cn` 443 路由。
3. **T3（已完成）**：启用 `--disable-registration`、提权管理员账号并清除默认弱口令 `admin`/`user`。
4. **T4（进行中）**：建立 SpecFlow `intent` / `plan` / `verification` 记录与 Conflua 频道任务树。
5. **T5**：迁移 `huawei-cloud`（`.12`）验证 `--config-dir` + `--config-server` 模式；按序在最后阶段迁移 `tencent-cloud` 宿主机（`.11`）并同步更新本机 `.env*`。
6. **T6**：逐台迁移 Windows 节点（`WIN-QRO2M48AF7N` `.23`、`DESKTOP-5C03B03` `.22`、`Think-assistant/guohua` `.24`、`wh-zl-wangm25` `.21`）到静态 IP 并接入 `easytier-web`。
7. **T7**：更新 Cloudflare `preflite.cn` DNS 记录，切换 Orbit SSH Access 为 `ssh.<alias>.preflite.cn` 并执行 `probe` 验指纹。
8. **T8**：冻结发布 `easytier-web` 版本、核对旧 `easytier-default` 收尾项、补齐验证文档与频道总汇报。

## Tasks and coordination / 子任务与协调

本变更采用单主责（`架构`）与 Conflua 频道 `0SJJ69S9803SQ` 任务板协同，动态进度以频道 `Task`（`T1`~`T8`）为准。

- 方案修订、权威协调根与主责：`r1` / `d:/sourcecodes/mywork/pomelo-orbit` / `架构`（`0SJJ6BZN4015B`）
- 阶段授权：Conflua 频道 `0SJJ69S9803SQ` `seq: 7, 12, 15, 19, 23, 24`（用户连续授权自主决策推进并采用方案 2）

## Checks and review / 检查与审查记录

- 每个节点切换后均通过 `easytier-easytier` 的 `easytier-cli peer`、`ssh-keyscan` / Orbit `probe` 以及 `easytier-web` 实测连接记录验证；
- 最终检查项汇总写入 [20261218-easytier-static-ip-migration.md](../verification/20261218-easytier-static-ip-migration.md)。
