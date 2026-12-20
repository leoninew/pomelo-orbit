# Verification: 20261220-frontend-dialog-and-route-correctness

最后修改时间: 2026-12-20 15:41:00

## 结论
- **验收状态**: `Accepted`
- **基线提交**: `develop @ 23b0df39`
- **范围**: M13 — `AppDialog.vue` 原生 `busy` 防误关护栏全仓写弹窗接线、`RouteDetail.vue` 响应式路由/切项目与异步守卫修复，以及 4 个高频业务文件写操作陈旧上下文竞态防护。

## 代码审查与关键不变量核验
1. **A01（`AppDialog.vue` 原生 `busy` 护栏 + 全仓接线）**：
   - `web/src/components/ui/AppDialog.vue` 新增 `busy?: boolean`（默认 `false`），在 `busy === true` 时拦截 `openModel.set(false)` 并阻止 `escape-key-down`、`pointer-down-outside`、`interact-outside`；`AppDialog.test.ts` 已补齐验证。
   - 全部 12 个业务文件共 20 处写操作 `<AppDialog>` 均已接入 `:busy`；全仓扫描 `v-model:open` 无 `:busy` 的 `<AppDialog>` 仅剩 `AppUserMenu.vue:145`（About）与 `SshInitializationCommandDialog.vue:2` 两处纯只读信息弹窗，写弹窗零遗漏。
2. **A02（`RouteDetail.vue` 响应式与异步守卫修复）**：
   - `routeId` 改为响应式 `computed`，`provideLogStreamCache` 动态跟随 `activeProjectId:routeId`；`watch([routeId, () => projectStore.activeProjectId], ..., { immediate: true })` 切换时关闭全部弹窗/抽屉并清空状态。
   - `fetchRoute`/`loadGatewayForLogs`/`handleSetEnabled`/`handleDelete` 补齐请求序号、`active` 卸载守卫、冷加载静默等待与 post-await `(projectId, targetRouteId)` 上下文核对，移除可能抛错的 `selectedProjectId()`；新增 `RouteDetail.test.ts` 覆盖切路由重载、切项目关窗与陈旧失败不误跳。
3. **A03（4 文件写操作陈旧上下文竞态防护）**：
   - `ApplicationDetail.vue`（含补齐缺失 `type="button"`）、`PipelineDetail.vue:deletePipeline`、`PipelinePage.vue:{createTemplate,deletePipeline,openDeleteDialog}`、`PipelineInstantiateDialog.vue:submit`（+ 扩展 `PipelineInstantiateDialog.test.ts`）均已补齐 post-await 上下文校验；后端、`proto/` 与 `web/src/gen/proto/**` 零修改。

## 主责独立门禁实跑结果
- `task check`：**exit 0**（`vue-tsc` 0 errors、`eslint` 0 errors/warnings、`prettier --check` 全通过、`golangci-lint` `0 issues.`，56s）
- `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**exit 0**（全包通过，40s）
- `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`：**exit 0**（`178 passed (178)`，`584 passed (584)`，**0 warnings**，8.52s）
- `git diff --check`：**exit 0**（无输出）
