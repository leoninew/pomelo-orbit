# Intent: `artifact_registry` 领域单点架构与代码熵减

- **ID**: `20261217-artifact-registry-entropy`
- **Status**: `Accepted`
- **Base**: `develop` @ `361c8d71`（不新开分支，不擅自推送）
- **Owner**: `@产品`（Lead）
- **Participants**: `@后端开发`（`T01`）、`@前端开发`（`T02`）

## 1. 目标与背景

完成 Pomelo Orbit `artifact_registry`（制品仓库 CRUD、宿主/命名空间校验、仓储查询、HTTP 接口、制品仓库选择器与前端管理/详情/编辑弹窗）的单点架构与代码熵减，解决分页 `int32` 溢出、SQLite 主键冲突翻译缺失、大小写敏感搜索、输入 trim 边界以及前端选择器竞态、编辑弹窗加载卡死、错误/重试/删除弹窗保护缺失和 100% 硬编码中文问题，并补齐前后端单测。

## 2. 问题清单（P0 / P1）

### 后端 P0
1. **P0-1（分页 `int32` offset 溢出与缺失空/越界短路）**：
   - `ListArtifactRegistries` 与 `ListRegistryArtifacts` 直接计算 `int32((page - 1) * perPage)`，超大 `page` 溢出为负数（MySQL/Postgres 500，SQLite 退回第 1 页），且未对 `total == 0 || offset >= total` 短路（`ListRegistryArtifacts` 仍执行 5 表 JOIN + 关联子查询）；HTTP Handler 的 `int32(...)` 转换未夹紧。
2. **P0-2（SQLite 主键冲突翻译缺失）**：
   - `artifactregistryrepo.translateWriteError` 仅依赖 `sqlcommon.IsUniqueViolation`（遗漏 `SQLITE_CONSTRAINT_PRIMARYKEY`），主键重复插入泄露 500 而非 `repository.ErrDuplicate`。
3. **P0-3（`namespace` 搜索大小写敏感与未 trim 参数）**：
   - `CountArtifactRegistries` / `ListArtifactRegistries` 对 `namespace` 遗漏 `LOWER(...)` 导致 PostgreSQL 大小写不对称。
   - HTTP Handler 与 Service 未 trim `project_id` / `registry_id`，空白 `project_id` 越过空值校验返回 404 而非 400。

### 后端 P1
- **P1-1**：修复 `validHost` / `validPort` 边界（拒绝非法全数字 IPv4 如 `999.999.999.999`、拒绝前导零端口如 `05000`、不区分大小写识别 `localhost` 同时保持写入时原始 `Host` 大小写不变）。
- **P1-2**：消除 `Service.Update` 在 `CredentialId` 未变更时的冗余凭据校验与写后回查；补齐仓储零/非 UTC 时间戳规范、错误上下文包装与 `optionalStringPtr` trim；测试显式开启 `PRAGMA foreign_keys = ON`，新建 `handler/artifact_registry/handler_test.go`（目前 0 单测）并补齐 repo/usecase 单测。

### 前端 P0
1. **P0-4（API 编码/取消与 `ArtifactRegistrySelect` 选择器竞态）**：
   - `artifactRegistryApi` 的 `get`/`update`/`delete` 未 `encodeURIComponent(id)`，且 5 个方法均缺可选 `signal?: AbortSignal`、`list` 将 `search` 标为必填。
   - `ArtifactRegistrySelect.vue` 将 `get()` 与列表 `generation` 耦合（搜索取消选中拉取），双 immediate watcher 切项目触发跨项目 `get()`，缺 `selectionSeq`/卸载守卫/`rows` 同步与 `loadError` 清理。
2. **P0-5（列表/详情页异步竞态、错误重试、分页与删除弹窗 Busy 保护）**：
   - `ArtifactRegistryPage.vue` 缺列表序号/`AbortSignal`/卸载/`deleting` 重入守卫、分页耦合实时 `searchText`、错误态无重试按钮、`<ListPagination>` 缺空态保护、`goPage` 缺边界检查。
   - `ArtifactRegistryDetail.vue` `fetchRegistry()` 缺序号/`AbortSignal`/卸载守卫且 `useStatusAsync` 覆写加载态、加载失败/冷加载无项目仅弹 toast 留空卡片（无错误态/重试）、删除弹窗缺 Busy 禁关与切路由/卸载守卫、`fetchArtifacts` 耦合实时搜索与缺重试/空态分页保护。
3. **P0-6（`ArtifactRegistryEditorDialog` 关窗卡死加载态、提交竞态与凭据失败死锁）**：
   - 凭据加载期间关闭弹窗导致 `credentialsLoading` 永久卡死 `true` 且未清理错误/选项状态；`saveRegistry` 缺卸载/`projectId` 守卫；凭据列表拉取失败禁用确定按钮且无重试入口。

### 前端 P1
- **P1-3**：补齐 `artifactRegistry.*` 完整双语 i18n（清零 100% 硬编码中文）；抽离共享 `ArtifactRegistryDeleteDialog.vue`；修复编辑弹窗 Enter 提交、凭据错误 `aria-describedby`、已删除凭据回退显示、`credential_id` trim、编辑保存条件原地更新免多余重拉与装饰图标 `aria-hidden`；补齐 6 组轻量零警告单测（覆盖 API、表单、选择器、列表、详情、编辑弹窗）。

## 3. 控制边界与不可破坏不变量

- **禁止修改**：`sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、其他域视图（`artifact`/`pipeline`/`credential`）及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
- **保持契约不变**：
  - `/api/ci/artifact-registry[/:registry_id]` 路由、项目成员鉴权与 proto 线格式不变；保留 `validHost` 对 `localhost`/`127.0.0.1`/`[::1]:5000`/`registry:5000` 及写入时原始大小写的兼容；保留 `ArtifactRegistriesByPipeline` 精简投影。
  - 保留 `ArtifactRegistrySelect.vue` 对 `ArtifactPage.vue` 的 props/emits 契约、`artifactRegistryApi` 对 `PipelineImagePushCard.vue` 的向后兼容、`namespace: ''` 清空语义与 `nav.artifactRegistries` i18n 键。
