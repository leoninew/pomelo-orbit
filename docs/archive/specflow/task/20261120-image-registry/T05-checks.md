# T05 固定质量检查
最后修改时间: 2026-11-20 18:02:16

## Review status / 方案状态

Accepted，方案修订 2；当前不可分配，需先接受 T01–T04。权威依据见[总计划](../../plan/20261120-image-registry.md)。

## Goal and acceptance / 目标与验收

只运行并记录已指定检查，不修改产品代码、不新增用例、不诊断后自行修复。交付记录包含代码基线、完整命令、退出状态、失败摘要和未运行项。

## Inputs and eligibility / 输入与可开始条件

T01–T04 均 accepted，代码集成在同一可读 workspace，依赖已安装且目标服务未被要求启动。无真实 Registry 或 SSH 环境要求。

## Scope and files / 范围与文件

只修改本文 T05 的检查结果章节。遇到失败，保留输出要点并报告主责，不做实现、测试或格式修复。

## Fixed commands / 固定命令

1. 根目录：`task check`
2. 根目录：`task test`
3. 根目录：`go test ./cmd/... ./internal/...`

不运行 `lint:fix`，避免检查任务修改代码。真实 OCI Registry、无缓存 SSH 部署和 tag 漂移回滚联调不在此任务范围，作为整体验收证据单独记录。

## Checks and delivery / 检查与交付

按顺序执行三条命令；每条均报告 pass/fail、退出码和简短失败原因。依赖或环境不足时记为未运行及原因，不推断为通过。交付后由主责核对记录。

## Risks / 风险

仓库全量检查可能遇到与本功能无关的既有失败；只报告，不扩展修复范围。

## Reception and progress / 接收与进展

尚未分配；不适用当前接收记录。

## Delivery and review / 交付与审查

尚无交付。
