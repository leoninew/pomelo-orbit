# Verification: `artifact_registry` 领域单点架构与代码熵减

- **ID**: `20261217-artifact-registry-entropy`
- **Status**: `Accepted`
- **Base**: `develop` @ `361c8d71`
- **Plan**: `docs/plan/20261217-artifact-registry-entropy.md`
- **Verified By**: `@产品`（Lead）
- **Date**: `2026-12-17`

## 1. 验收项核验结论

| 验收项 | 归属 | 结论 | 关键证据 |
|---|---|---|---|
| `A01` | `T01` (`@后端开发`) | `Accepted` | `sql/query/artifact_registry/artifact_registry.sql` 补 `LOWER(namespace)`/`LOWER(registry.namespace)` 并重跑 `task sqlc`；`artifactregistryrepo` 为 `ListArtifactRegistries`/`ListRegistryArtifacts` 补 `int64` offset 防溢出与空/越界短路、`translateWriteError` 补 SQLite `PRIMARYKEY`→`ErrDuplicate`、补齐错误上下文/UTC 零时间戳/`optionalStringPtr` trim；`handler` 5 接口统一 trim `project_id`/`registry_id` 并夹紧 `clampInt32`；`service` 均 trim 并校验非空。 |
| `A02` | `T01` (`@后端开发`) | `Accepted` | `fields.go` 收紧 `validHost`（全数字点主机走 `netip.ParseAddr`、大小写不敏感匹配 `localhost` 且保留写入原始 `Host` 大小写）与 `validPort`（拒前导零端口）；`Update` 未改 `CredentialId` 时跳过冗余凭据检查与写后回查；测试显式启用 `PRAGMA foreign_keys = ON`，新建 `handler/artifact_registry/handler_test.go`（5 端点）并补齐 `repository_test.go`/`service_test.go`。 |
| `A03` | `T02` (`@前端开发`) | `Accepted` | `artifactRegistry.ts` 补 `encodeURIComponent(id)`、可选 `signal?: AbortSignal` 与 `search?: string`；`ArtifactRegistrySelect.vue` 合并为单 watcher、解耦 `selectionSeq` 与列表 `generation`、同步 `rows`、清 `loadError`/`loading` 与补 `disabled`/卸载守卫；`Page`/`Detail` 全量补序号/`AbortSignal`/卸载/`operating` 守卫、拆 `appliedSearch`/`appliedArtifactSearch`、补错态重试与空态分页保护、`Detail` 冷加载静默且仓库失败不发无效 `fetchArtifacts`、接入受控 Busy 禁关删除弹窗；`EditorDialog` 修复关窗卡死 `credentialsLoading`、补凭据失败重试/已删凭据回退/Enter 提交/`aria-describedby` 与卸载守卫。 |
| `A04` | `T02` (`@前端开发`) | `Accepted` | 在 `zh-CN.ts`/`en-US.ts` 新增 1:1 `artifactRegistry.*`（保留 `nav.artifactRegistries`），非测试文件硬编码中文零残留，`artifactRegistryForm.ts` 支持 `t` 并 trim `credential_id`；抽离共享 `ArtifactRegistryDeleteDialog.vue`；无搜索编辑原地更新；扩展/新增 6 组轻量零警告单测。 |

## 2. 边界与残留扫描

- **禁区核验**：未触碰 `sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/views/artifact/*`、`web/src/views/pipeline/*` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
- **残留扫描**：
  - `rg -n "[\u4e00-\u9fff]" web/src/api/artifact_registry/ web/src/components/artifact_registry/ web/src/views/artifact_registry/ --glob "!*.test.ts"`：0 命中。

## 3. 独立全量门禁复跑结果

1. `task check`：**PASS**（1m37s — `vue-tsc --noEmit`、`eslint src --cache`、`prettier --check`、`golangci-lint run`: `0 issues.`）
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**PASS**（53s — 全部包通过，含 `handler/artifact_registry` 0.202s、`artifact_registry/usecase` 0.678s、`artifactregistryrepo` 0.663s、`mcp/orbit` 7.383s、`database` 4.607s、`e2e` 0.779s）
3. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：**PASS**（12.33s — `Test Files 130 passed (130)`、`Tests 440 passed (440)`，**0 warnings**）
4. `git diff --check`：**PASS**（提交前复验 exit 0）

## 4. 建议提交信息

```text
refactor(artifact_registry): harden pagination/host validation, i18n, combobox/dialog races, and tests

- Guard ListArtifactRegistries and ListRegistryArtifacts against int32 offset overflow with empty/out-of-range short-circuits, clamp handler int32 pagination fields, translate SQLite PRIMARYKEY violations to ErrDuplicate, lowercase namespace search, normalize UTC timestamps, and trim project_id/registry_id across handler and usecase
- Reject invalid numeric-dot IPv4 hosts and leading-zero ports while preserving stored host casing, skip redundant credential lookup and reload when Update keeps CredentialId unchanged, enable PRAGMA foreign_keys in repo tests, and add full 5-endpoint handler tests plus expanded repo/usecase coverage
- Encode artifactRegistryApi paths with AbortSignal support, decouple selectionSeq and merge watchers in ArtifactRegistrySelect, guard async races/unmount/appliedSearch/retry/empty pagination across Page and Detail, fix EditorDialog stuck credentialsLoading on close with credential retry and Enter submit
- Adopt full artifactRegistry.* i18n across views/components, extract shared ArtifactRegistryDeleteDialog, and add 6 lightweight zero-warning unit test suites
```
