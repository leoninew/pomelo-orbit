# Task T02: 20261220-frontend-dialog-and-route-correctness — Lead 审查、全量门禁与提交收口

最后修改时间: 2026-12-20 15:41:00

## 元信息
- **状态**: `Accepted`
- **负责人**: `@产品`
- **关联 Plan**: [20261220-frontend-dialog-and-route-correctness.md](../../plan/20261220-frontend-dialog-and-route-correctness.md)

## 验收清单
1. 核对 `AppDialog.vue` `busy` 护栏实现与全仓扫描确认 0 个无 `:busy` 护栏的写操作 `v-model:open` `<AppDialog>`。
2. 核对 `RouteDetail.vue` 响应式 `routeId`、`watch`、冷加载/卸载/切项目守卫与新增单测。
3. 核对 `ApplicationDetail`/`PipelineDetail`/`PipelinePage`/`PipelineInstantiateDialog` 写操作 post-await 上下文守卫与测试覆盖，确认未触碰后端与 `gen/proto`。
4. 独立复跑 4 项全量门禁：`task check`、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`、`web` Vitest（0 warnings）、`git diff --check`。
5. 落盘 `docs/verification/20261220-frontend-dialog-and-route-correctness.md`（`Accepted`），在 `develop` 原子提交并向 `@用户` 汇报。
