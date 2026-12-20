# Task T02: 前端 URL 级项目作用域验收、门禁与提交收口

最后修改时间: 2026-12-20 12:55:00

- **状态**: Accepted（已完成逐文件审查、零残留扫描、独立 4 项全量门禁复跑与验证归档）
- **负责人**: `@产品` (`0SJ0T41HW03P3`)
- **Conflua 任务 ID**: `0SK6SGQV80094`
- **依赖任务**: `T01` (`0SK6SB6MW02PS`)

## 验收与收口清单
1. 逐文件审查 `T01` 真实 `git diff`，重点核对：
   - `router/projectScope.ts`、`router/index.ts`（13 全局 + 33 项目级、`beforeEach` 守卫顺序、0 活跃项目与非法 `:projectId` 回退、`ArtifactRegistryDetail`/`CredentialDetail` `props` 映射）、`navigation.ts`（`resolveProjectSwitchTarget` 判定逻辑与 `environment` 混合分组）、`App.vue` `<RouterView :key>`、`AppTopBar.vue` 无 `router.go(0)`、`handle-unauthorized.ts` 清缓存；
   - 7 处高风险跳转点位（`ServiceCopyDialog`、`ProjectDetail`、`VersionsPage`、`AssistantPage`、`CredentialPage`/`ArtifactRegistryPage`、`TraefikRoutePage`/`EnvironmentPage`、7 个子组件）；
   - 零残留扫描：`router.go(0)` 与未加前缀项目路径均为 0。
2. 独立复跑全部 4 项全量门禁：
   - `task check`
   - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
   - `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（零警告）
   - `git diff --check`
3. 落盘 `docs/verification/20261220-frontend-url-project-scope.md`（`Accepted`），回写文档状态为 `Accepted`，将 Conflua `T01`/`T02` 置为 `done`。
4. 仅暂存模块 3 相关路径，本地单域提交至 `develop`（严禁 `git push`），向 `@用户` 汇报后推进模块 4。
