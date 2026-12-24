# 资源关系

先用下图确认资源归属，再进入各主题的操作页。

```mermaid
flowchart TD
  accTitle: 实例与项目资源关系
  accDescr: 仓库和模板由实例共享；项目拥有环境、应用流水线、应用、服务与执行记录。
  subgraph Shared[实例共享]
    R[仓库与仓库凭据]
    T[阶段与流水线模板]
  end
  subgraph Project[项目]
    E[唯一物理环境] --> EA[多接入方式与节点启用]
    E --> G[网关]
    P[应用流水线] --> Run[运行记录与制品]
    A[应用] --> V[版本]
    V --> C[组件定义]
    S[服务] -->|选择| V
    S --> D[部署记录]
    D -->|经当前节点启用接入执行于| E
  end
  R --> P
  T -->|复用| P
  Run -->|映射镜像| V
```

## 三组容易混淆的对象

| 对象 | 含义 | 示例 |
| --- | --- | --- |
| [项目](../guides/projects.md) / [环境](../guides/environments.md) | 成员和资源的归属 / 唯一物理环境与多接入方式 | 订单项目 / 本机直连与多条 SSH 接入 |
| [应用](../guides/applications.md) / [版本](../guides/versions.md) / [组件](../guides/components.md) | 业务定义 / 某版配置 / 其中一个容器声明 | 订单系统 / `v1.0` / `api` |
| [服务](../guides/services.md) / [部署记录](../guides/deployments.md) | 长期运行绑定 / 一次操作 | `orders-main` / 本次升级 |

同一应用的多个服务可以选不同版本，但仍共用项目环境，需分别安排端口、目录和数据。

多台运行 Orbit 的主机共用同一数据库时，每台主机通过 `orbit.node_id`（默认规范化宿主机名）标识自身，各自为项目环境启用适合本节点的接入方式；提交的后台部署和 CI 任务只由发起节点认领执行。历史流水线运行的日志读取与清理只需物理环境和工作区修订一致，可在任一已启用有效接入的节点完成。

## 身份各管一处

| 身份 | 用途 |
| --- | --- |
| 仓库凭据 | 获取源码或访问容器仓库，跨项目共享 |
| 环境 SSH 凭据 | 连接执行主机，按 `access_id` 归属单条 SSH 接入 |
| [个人访问令牌](../guides/access-tokens.md) | 以用户身份调用 HTTP MCP（`/api/mcp`）、本地 stdio MCP 与环境 CLI |
| [Cloudflare Token](../guides/dns.md) | 管理授权 Zone 的 DNS 和 DNS-01 挑战 |

用户通过系统角色获得权限，通过项目成员关系获得项目访问资格。详见[角色与权限](../guides/roles.md)。
