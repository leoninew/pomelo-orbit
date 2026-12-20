# Task T02: 20261220-backend-bounds-dedup-and-n1 — Lead 审查、全量门禁与提交收口

最后修改时间: 2026-12-20 15:51:00

## 元信息
- **状态**: `Accepted`
- **负责人**: `@产品`
- **关联 Plan**: [20261220-backend-bounds-dedup-and-n1.md](../../plan/20261220-backend-bounds-dedup-and-n1.md)

## 验收清单
1. 核对 `DecodeJSON` 4 MiB→413 防双写、`IdleTimeout` 无 `WriteTimeout`、SSH 15s/30s 与 SFTP `ReadFile` 16 MiB 上限。
2. 核对 `projectaccess.EnsureMember` 替换全仓重复 `ensureProjectMembership`，确认零残余重复实现。
3. 核对 7 个死 Proto 清理彻底（全仓 0 引用）且 `web/src/{views,components,i18n,api}/` 零手动修改。
4. 核对 3 处 N+1 消除（`VersionComponentsByVersions`、`CountSoleMemberProjectsByUser`、`liveRouteIds` map）及单测覆盖。
5. 独立复跑 4 项全量门禁：`task check`、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`、`web` Vitest（0 warnings）、`git diff --check`，落盘 `docs/verification/20261220-backend-bounds-dedup-and-n1.md` 并原子提交至 `develop`。
