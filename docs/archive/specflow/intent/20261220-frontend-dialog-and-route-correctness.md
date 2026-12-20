# Intent: 20261220-frontend-dialog-and-route-correctness

最后修改时间: 2026-12-20 15:38:00

## 目标
实现 **M13（前端 `RouteDetail` 响应式路由修复、`AppDialog` 原生 `busy` 防误关护栏全量接线与写操作陈旧上下文竞态防护）**，从基础弹窗组件与高频详情/列表页根除提交期误关弹窗、路由参数冻结与跨项目陈旧上下文竞态三类真实缺陷。

## 问题与动机
1. `web/src/views/route/RouteDetail.vue` 存在多个真实缺陷：`routeId` 为非响应式常量快照（同页切路由或切项目不重载，`provideLogStreamCache` 键滞后）；`fetchRoute` 缺少请求序号、卸载守卫与冷加载空项目静默等待，`catch` 中盲目调用 `selectedProjectId()` 会抛错或在卸载后强行跳转；`handleSetEnabled`/`handleDelete` 缺少后置上下文守卫。
2. `web/src/components/ui/AppDialog.vue` 缺少原生 `busy` 护栏，且 11 个业务文件中的 18 处写操作 `<AppDialog v-model:open>` 弹窗（外加 2 处 `:open` 确认弹窗）在提交中仍可被 Escape / 点击遮罩关闭，导致表单/状态被提前重置或重复触发写操作。
3. `ApplicationDetail.vue`、`PipelineDetail.vue`、`PipelinePage.vue`、`PipelineInstantiateDialog.vue` 的部分写操作（删除应用/版本/组件、删除/创建/实例化流水线）在 `await` 返回后未核对 `active` 与当次 `(projectId, targetId)`，切项目或切路由期间完成的旧请求可能污染新视图状态或触发跨项目误跳转；`ApplicationDetail.vue` 另存在缺失 `type="button"` 的操作按钮。

## 非目标与边界
- 严禁修改后端代码、`proto/` 或 `web/src/gen/proto/**`。
- 仅在 `AppDialog` 共享层及受影响业务视图/弹窗内做精准修复与轻量单测（遵循 `frontend-unit-testing`，0 warnings），不顺手重写无关页面逻辑。
- `AppDialog` 仅在 `busy === true` 时阻止用户关闭；纯信息只读弹窗（如 About、SSH 初始化命令）不强制传 `busy`。
