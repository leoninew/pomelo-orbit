# Plan: `artifact_registry` 领域单点架构与代码熵减

- **ID**: `20261217-artifact-registry-entropy`
- **Intent**: `docs/intent/20261217-artifact-registry-entropy.md`
- **Status**: `Accepted`
- **Base**: `develop` @ `361c8d71`

## 1. 任务与写范围切分（严格互斥）

| Task | Owner | Conflua Task | 验收项 | 允许写范围 |
|---|---|---|---|---|
| `T01` | `@后端开发` | `0SJ7GSVJW02KS` | `A01`–`A02` | `sql/query/artifact_registry/`、`internal/gen/sqlc/artifact_registry/`、`internal/repository/impl/sqlc/artifact_registry/`、`internal/application/artifact_registry/`、`internal/api/http/handler/artifact_registry/`、`docs/task/20261217-artifact-registry-entropy/T01-backend-artifact-registry-entropy.md` |
| `T02` | `@前端开发` | `0SJ7GSW7W03FT` | `A03`–`A04` | `web/src/api/artifact_registry/`、`web/src/components/artifact_registry/`、`web/src/views/artifact_registry/`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `artifactRegistry.*` 段）、`docs/task/20261217-artifact-registry-entropy/T02-frontend-artifact-registry-entropy.md` |
| `T03` | `@产品` | `0SJ7H0KBW01J8` | 跨端审查、全量门禁与提交 | `docs/plan/20261217-artifact-registry-entropy.md`、`docs/task/20261217-artifact-registry-entropy/T03-integration-review-verification.md`、`docs/verification/20261217-artifact-registry-entropy.md` |

## 2. 验收项（Acceptance Criteria）

- **A01（后端 P0：分页溢出短路、SQLite PK 冲突、大小写无关搜索与参数 trim）**：
  - `sql/query/artifact_registry/artifact_registry.sql`：`CountArtifactRegistries` / `ListArtifactRegistries` 将 `namespace` 改为 `LOWER(...) LIKE sqlc.narg(search_pattern)` 并重跑 `task sqlc`。
  - `artifactregistryrepo`：`ListArtifactRegistries` 与 `ListRegistryArtifacts` 使用 `int64` 计算 offset，校验 `total == 0 || offset < 0 || offset > math.MaxInt32 || offset >= int64(total)` 短路返回空切片；`translateWriteError` 补齐 `SQLITE_CONSTRAINT_PRIMARYKEY`→`repository.ErrDuplicate`；`ListArtifactRegistries` 及写路径补齐错误上下文包装与 `sqlcommon.TranslateError`；规范 `CreatedAt`/`UpdatedAt` 零值与 `.UTC()`、`optionalStringPtr` 返回 trim 值。
  - `handler/artifact_registry/handler.go`：全部接口 trim `project_id` 与 `registry_id`，列表分页字段安全夹紧 `clampInt32`。
  - `artifactregistrysvc`：`ensureProjectMembership` 及 `Get`/`Update`/`Delete` 均 trim 并校验 `project_id` / `id` 非空（空白返 `KindValidation`）。
- **A02（后端 P1：宿主/端口校验、去 `Update` 冗余查库与单测补齐）**：
  - `fields.go`：`validHost` 对全数字/点分段主机使用 `netip.ParseAddr` 拒绝非法 IPv4（如 `999.999.999.999`），大小写不敏感匹配 `localhost`（不改变保存的 `Host` 原始大小写）；`validPort` 拒绝前导零端口（如 `05000`）。
  - `service.go`：`Update` 当 `CredentialId` 未变更（`nil` 或 trim 后与原值相等）时跳过冗余 `ArtifactRegistryCredentialExists` 与写后 `s.load`（复用已有 `CredentialName`）；变更时正常校验并重载。
  - 测试：显式启用 `PRAGMA foreign_keys = ON`，新建 `internal/api/http/handler/artifact_registry/handler_test.go`（覆盖全部 5 端点），扩展 `repository_test.go`（`ErrReferenced`、`ArtifactRegistriesByPipeline`、PK `ErrDuplicate`、`Update` `ErrNotFound`/`ErrMissingReference`、分页溢出/短路、大小写 `namespace` 搜索）与 `service_test.go`（`List`、空白 `project_id`/403/404、`validHost`/`validPort`/`namespace` 边界、`Update` 免重查、`writeError` 映射）。
- **A03（前端 P0：API 编码/取消、选择器竞态、页/详情/编辑弹窗全量守卫）**：
  - `artifactRegistry.ts`：`get`/`update`/`delete` 路径段使用 `encodeURIComponent(id)`，5 个方法均支持可选尾参 `signal?: AbortSignal`，`list` 的 `search` 改为可选 `search?: string`。
  - `ArtifactRegistrySelect.vue`：合并为单 watcher（防切项目误发 `get`），解耦 `selectionSeq` 与列表 `generation`，同步已加载 `rows` 到 `selected`，`refresh`/`!projectId` 清理 `loadError`/`loading`，`catch`/防抖补 `projectId`/卸载/`disabled` 守卫（保持 props/emits 100% 兼容）。
  - `ArtifactRegistryPage.vue`：`loadRegistries` 补递增序号/`AbortSignal`/卸载守卫与 `!projectId` 状态清理，拆分 `searchText`/`appliedSearch`，错误态补重试按钮，`<ListPagination>` 仅在 `!listLoading && !listError && projectId && registries.length > 0` 显示，补 `goPage` 边界；删除操作补 `deleting` 重入守卫、卸载/`projectId` 守卫与关闭清错；无搜索筛选编辑成功原地更新免多余重拉。
  - `ArtifactRegistryDetail.vue`：`fetchRegistry` 补递增序号/`AbortSignal`/卸载守卫（不靠 `useStatusAsync` 误清加载态），冷加载 `!projectId` 静默展示不弹 toast，加载失败展示内联 `role="alert"` 与重试按钮且不触发无意义 `fetchArtifacts`；`fetchArtifacts` 拆 `appliedArtifactSearch`、补卸载守卫/重试按钮/空态分页与 `goArtifactPage` 边界；删除弹窗受控 Busy 禁关并补卸载/路由/项目守卫。
  - `ArtifactRegistryEditorDialog.vue`：关闭时完整重置 `editingId`/`formErrors`/`saveError`/`credentialOptions`/`credentialsError`/`credentialsLoading`（防止中途关窗卡死加载态），补卸载与 `projectId` 守卫；凭据加载失败提供内联重试按钮；支持表单 Enter 提交、`credentialsError` 关联 `aria-describedby`、已删除凭据回退显示、`credential_id` trim。
- **A04（前端 P1：全量 i18n、共享删除弹窗与轻量零警告单测）**：
  - 在 `zh-CN.ts` / `en-US.ts` 新增完整 `artifactRegistry.*` 区块（保持双语 1:1 对应与 `nav.artifactRegistries` 不变），`artifact_registry/` 非测试文件硬编码中文清零；`artifactRegistryForm.ts` 支持传入 `t` 翻译器。
  - 抽离共享 `ArtifactRegistryDeleteDialog.vue` 供 `Page` 与 `Detail` 复用；补齐链接 `encodeURIComponent`、单元格溢出保护与装饰图标 `aria-hidden="true"`。
  - 扩展 `artifactRegistry.test.ts` 与 `artifactRegistryForm.test.ts`，新增 `ArtifactRegistrySelect.test.ts`、`ArtifactRegistryPage.test.ts`、`ArtifactRegistryDetail.test.ts`、`ArtifactRegistryEditorDialog.test.ts`（轻量零警告）。

## 3. 全量收口门禁（`T03` 独立复跑）

1. `task check`
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
3. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
4. `git diff --check` 与硬编码中文零残留扫描
5. 更新 `docs/verification/20261217-artifact-registry-entropy.md`、`docs/plan/20261217-artifact-registry-entropy.md` 与任务文档状态为 `Accepted`，提交 `develop`（不推送）。
