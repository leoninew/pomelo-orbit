# T04 版本部署拉取与环境凭据
最后修改时间: 2026-11-20 18:02:16

## Review status / 方案状态

Accepted，方案修订 2；当前不可分配，需先接受 T03。权威依据见[总计划](../../plan/20261120-image-registry.md)。

## Goal and acceptance / 目标与验收

交付 A04：成功归档且映射到应用组件的 artifact 派生版本固定为远端 digest image ref；部署仍只选择应用版本和 Environment。环境首次部署私有 Registry 前，管理员在环境设置为 Registry 绑定只读 `registry_token`。

- Pipeline 版本派生写入 `host/namespace/name@sha256:…`；未归档及手工配置组件维持原行为，不自动部署新版本。
- 读凭据与推送凭据是不同 Environment 绑定，可复用现有加密 credential record，但不能自动借用 Registry 上登记的推送 credential。
- 本机/SSH 部署在实际 Docker daemon 上用临时 config 登录拉取，并无论成功失败都清理。多个 Registry host 同时部署时认证互不覆盖。
- 同一旧版本回滚使用版本内 digest；部署不读取现行流水线配置或 tag 解析结果。

## Inputs and eligibility / 输入与可开始条件

T03 accepted 的 artifact digest/image ref model、版本派生输入输出和持久化迁移可访问。接受前不得编辑相关应用/部署模型。

## Scope and files / 范围与文件

后端：pipeline_run 版本派生、application version component、environment registry credential association、deployment execution/port、local/SSH Docker lifecycle 以及 SQL/Proto/API/bootstrap。前端：Environment 页面 credential binding、版本 artifact 显示（如 T03 未包含）及轻量测试。拆分共享生成文件前与主责协调，不改 Compose 的普通版本/手工镜像流程。

## Technical decisions / 技术设计

Environment 按 Registry ID 关联只读 credential ID；不在 Environment 或运行记录存一份明文秘密。部署通过受控临时 Docker config 作用于本次 `compose up`，完成后清理 config。若项目部署模型不支持一个环境绑定多个 host，需在实施记录说明并按 Registry ID 建关系，不把凭据并入单个全局 Docker config。

## Implementation outline / 实施安排

1. 在 artifact 到版本组件 mapper 中采用 digest ref 并验证必须有 digest。
2. 增加 Environment Registry read credential 读写与 UI，并检查凭据类型。
3. 让部署 runtime 在 Compose 拉取前建立隔离认证上下文、结束后释放；支持本机及 SSH 执行。
4. 补版本派生和认证选择测试，以及旧版本固定引用的部署契约测试。

## Checks and delivery / 检查与交付

测试 registry credential 缺失/选择正确/多 host、不继承写凭据、临时认证清理、Compose 使用 digest 与旧版本回滚引用。真实无缓存 SSH 部署若环境不可用必须如实标未运行，不以 runner unit tests 替代真实验证。

## Risks / 风险

Compose 客户端和 SSH Windows/Linux 远程 Docker config 生命周期复杂；不能将凭据写入长期 `~/.docker/config.json` 或透过 SSH shell command 明文暴露。

## Reception and progress / 接收与进展

尚未分配；不适用当前接收记录。

## Delivery and review / 交付与审查

尚无交付。
