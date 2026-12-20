# Task T02: `home` / `layout` 前端壳层熵减与缺陷修复

- **状态**: Accepted
- **负责人**: `@前端开发` (`0SJ0T6H5401DJ`)
- **Conflua 任务 ID**: `0SJ8JAF0C02Y1`
- **分配编号**: `T02-r1-20261217-1430`
- **计划参考**: [20261217-task-shell-entropy.md](../../plan/20261217-task-shell-entropy.md)

## 写文件范围（严格边界，禁止触碰后端文件与 `web/src/gen/*`、`web/src/components/ui/*`）
- `web/src/api/repository/repository.ts`（仅 `list` 补可选 `signal?: AbortSignal`，未传省略键）
- `web/src/api/application/application.ts`（仅 `list` 补可选 `signal?: AbortSignal`，未传省略键）
- `web/src/api/deployment/deployment.ts`（仅 `list` 补可选 `signal?: AbortSignal`，未传省略键）
- `web/src/api/project/project.ts` & `web/src/stores/project.ts`（仅 `list`/`fetchProjects` 补可选 `signal?: AbortSignal`，未传省略键）
- `web/src/views/home/Home.vue`
- `web/src/views/home/Home.test.ts`（新增）
- `web/src/App.vue`
- `web/src/components/layout/AppTopBar.vue`
- `web/src/components/layout/AppTopBar.test.ts`（新增）
- `web/src/components/layout/AppUserMenu.vue`
- `web/src/components/layout/AppUserMenu.test.ts`（新增）
- `web/src/components/layout/passwordChangeForm.ts`（新增）
- `web/src/components/layout/passwordChangeForm.test.ts`（新增）
- `web/src/components/layout/AppVerticalNav.vue`
- `web/src/components/layout/AppVerticalNav.test.ts`（新增）
- `web/src/router/index.ts` & `web/src/i18n/index.ts`
- `web/src/navigation.ts` & `web/src/navigation.test.ts`
- `web/src/i18n/locales/zh-CN.ts`（仅限 `home.*`、`nav.*`、`app.*`、`user.profile`、`settings.passwordDialog.*`、`login.*` 涉及键）
- `web/src/i18n/locales/en-US.ts`（同上，1:1 双语对齐）
- 本任务文档回填：`docs/task/20261217-task-shell-entropy/T02-frontend-home-layout-entropy.md`

## 明确禁止修改
- `web/src/gen/*`、`web/src/components/ui/*`、`internal/`、`proto/`、`sql/`、`docs/intent/`、`docs/plan/`、`docs/verification/`
- 不要新开 git 分支，不要 `git commit` 或 `git push`
- **必须保持**：`repositoryApi`/`applicationApi`/`deploymentApi`/`projectApi` 未传 `signal` 时不添加 `signal` 键（确保全部既有单测 100% 通过）；`AppTopBar` 切项目详情退回列表 + `router.go(0)` 与初始化向导不刷新；登出按序清理 `projectStore` + `projectInitializationStore`；提交密码**不 `.trim()`**且修改密码弹窗不加冗余 `*`；14px 最小非代码 UI 字号。

## 实施清单（A04–A05）
1. **A04 — `Home.vue`、`AppUserMenu.vue`、`AppTopBar.vue`、`router/index.ts` 修复**：
   - `repositoryApi.list` / `applicationApi.list` / `deploymentApi.list` / `projectApi.list` / `projectStore.fetchProjects` 补可选 `signal?: AbortSignal`（未传省略键）。
   - `Home.vue`：脱离 `useStatusAsync()` 改独立状态 + `active`/`loadSeq`/`AbortController`/`onBeforeUnmount`；仅 `!authStore.user` 时调 `authStore.fetchUser(signal)`；监听 `() => projectStore.activeProjectId` 且避免首屏双拉、切项目先 `resetOverview()`；CI 与 CD 用 `Promise.allSettled` 独立降级并补内联重试按钮（`common.retry`）；清除硬编码中文（toast 与 `:aria-label`）；用稳定 `card.key`、`type="button"`、`encodeURIComponent`、`<AppEmptyState :message="t('home.noBuilds' | 'home.noDeploys')" />`，装饰图标/图片补 `aria-hidden="true"`/`alt=""`。
   - `AppUserMenu.vue` & `passwordChangeForm.ts`：密码校验对齐后端（`old_password` 非空、`new_password` 非空且非纯空白、长度 `6..36` 且不 `.trim()`、`confirm_password` 必填且一致）；`<AppDialog :open @update:open>` Busy 禁关且任何关闭均清表单与错误；改 `<form novalidate @submit.prevent>` + `useId()` `id`/`for`/`aria-invalid`/`aria-describedby`/`role="alert"` + `:disabled="passwordLoading"` + `:clearable="false"` + `autocomplete` + 按字段清错；脱离 `useStatusAsync` 改显式 `passwordLoading` + `AbortController` + `onBeforeUnmount` 中止并清密；`handleLogout` 补 `loggingOut` 防重入并 `await router.replace('/login')`；图标补 `aria-hidden="true"`。
   - `AppTopBar.vue` & `router/index.ts` & `i18n/index.ts`：项目菜单改 `@update:open` 支持键盘懒加载、补 `active` 卸载守卫、失败展示内联错误 + 重试按钮、切换补 `switchingProject` 防重入、去硬编码中文 fallback、主题按钮补 `:title`、装饰图标/Logo 补 `aria-hidden="true"`/`alt=""`；路由标题与两处 toast 全切至 i18n（切换语言同步更新 `document.title`）。
2. **A05 — `AppVerticalNav`/`App.vue`/`navigation.ts`/死 i18n 清理与轻量零警告单测**：
   - `AppVerticalNav.vue`：`<nav :aria-label="t('app.secondaryNavAria')">`、折叠链接补 `:aria-label`、子/折叠项补 `:aria-current="... ? 'page' : undefined"`、图标补 `aria-hidden="true"` 与 `motion-reduce:transition-none`、移除 `deep: true` 监听。
   - `App.vue`：折叠按钮补 `type="button"` 与 `aria-controls`、图标补 `aria-hidden="true"`、移动端不应用桌面折叠态。
   - `navigation.ts` 移除未读取的静态中文 `label` 字段；对齐 `app.versionLabel`；在 `zh-CN.ts`/`en-US.ts` 清理确认 0 引用的 7 个死键（`home.title`/`home.subtitle`/`nav.pipeline`/`nav.deployment`/`nav.buildStages`/`nav.pipelineTemplates`/`user.profile`），新增所需本地化键并保持双语 1:1 对齐；确认 `Home.vue`/`App.vue`/`components/layout/*`/`router/index.ts` 非测试文件硬编码中文 0 命中。
   - 新增 5 个单测文件（`passwordChangeForm.test.ts`、`AppUserMenu.test.ts`、`AppTopBar.test.ts`、`AppVerticalNav.test.ts`、`Home.test.ts`）并扩展 `navigation.test.ts` 覆盖 `getProjectSwitchListPath`（全部轻量零警告）。

## 必跑自验命令（在 `web/` 目录执行）
1. `corepack pnpm format`
2. `corepack pnpm lint:fix`
3. `corepack pnpm typecheck`
4. `corepack pnpm test --reporter=default --silent=false --no-color src/views/home src/components/layout src/navigation.test.ts src/router/index.test.ts src/stores/project.test.ts src/api/project/project.test.ts src/api/repository/repository.test.ts src/api/deployment/deployment.test.ts`（必须 0 warnings）
5. `git diff --check`

## 交付回填区

### 接收与工作区记录
- **分配编号**：`T02-r1-20261217-1430`
- **频道任务**：`0SJ8JAF0C02Y1`（已置为并保持 `in_progress` 待验收）
- **工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `e5c1248f`（未新开分支，未执行 `git commit`/`push`）

### 改动清单（A04–A05）
1. **A04 — API/Store 可选 `signal`、`Home.vue`、`AppUserMenu.vue`、`AppTopBar.vue` 与 `router/index.ts` 修复**：
   - `web/src/api/repository/repository.ts`、`web/src/api/application/application.ts`、`web/src/api/deployment/deployment.ts`、`web/src/api/project/project.ts`、`web/src/stores/project.ts`：`list`/`fetchProjects` 增加可选 `signal?: AbortSignal`（未传时严格省略 `signal` 键，跨领域既有单测 100% 兼容）。
   - `web/src/views/home/Home.vue`：脱离 `useStatusAsync()` 改独立 CI/CD 状态、`active`/`projectsSeq`/`buildsSeq`/`deploysSeq`/`AbortController`/`onBeforeUnmount`；仅 `!authStore.user` 时调用 `authStore.fetchUser(signal)`；监听 `() => projectStore.activeProjectId` 并通过 `loadedProjectId` 避免首屏双拉、切项目先 `resetOverview()`；CI 与 CD 通过 `Promise.allSettled` 独立降级并补内联 `role="alert"` 错误态与独立 `common.retry` 重试按钮；清理硬编码中文 toast 与 `:aria-label`；改稳定 `card.key`、`type="button"`、`encodeURIComponent`、`<AppEmptyState :message="t('home.noBuilds' | 'home.noDeploys')" />`，装饰图标与图片补 `aria-hidden="true"`/`alt=""`。
   - `web/src/components/layout/passwordChangeForm.ts` & `web/src/components/layout/AppUserMenu.vue`：抽离纯校验模块对齐后端规则（`old_password` 非空、`new_password` 非空且非纯空白、长度 `6..36` 且不 `.trim()`、`confirm_password` 必填且一致，弹窗不加冗余 `*`）；`<AppDialog :open @update:open>` 阻止 `passwordLoading` 时关闭、任何关闭均清表单与错误；改 `<form novalidate @submit.prevent>` + `useId()` `id`/`for`/`aria-invalid`/`aria-describedby`/`role="alert"` + `:disabled="passwordLoading"` + `:clearable="false"` + `autocomplete` + 按字段清错；脱离 `useStatusAsync()` 改显式 `passwordLoading` + `AbortController` + `onBeforeUnmount` 中止并清密；`handleLogout` 补 `loggingOut` 防重入并保持清理 `projectStore` -> `projectInitializationStore` -> `authStore.logout()` -> `await router.replace('/login')` 顺序；图标与 Logo 补 `aria-hidden="true"`/`alt=""`。
   - `web/src/components/layout/AppTopBar.vue`、`web/src/router/index.ts`、`web/src/i18n/index.ts`：项目菜单改 `@update:open` 支持键盘打开懒加载，补 `active` 卸载守卫、加载失败内联 `role="alert"` + 重试按钮、切换防重入 `switchingProject`（保留详情页退回列表 + `router.go(0)` 与初始化向导不刷新）、去硬编码中文 fallback、主题按钮补 `:title`、装饰图标/Logo 补 `aria-hidden="true"`/`alt=""`；`router/index.ts` 移除死硬编码中文标题并切至 `titleKey` 与 i18n toast，`i18n/index.ts` 新增 `onLocaleChange` 在切语言时同步更新 `document.title`。
2. **A05 — `AppVerticalNav`/`App.vue`/`navigation.ts`/死 i18n 清理与轻量零警告单测**：
   - `web/src/components/layout/AppVerticalNav.vue`：`<nav :aria-label="t('app.secondaryNavAria')">`、折叠链接补 `:aria-label`、子/折叠项补 `:aria-current="... ? 'page' : undefined"`、图标补 `aria-hidden="true"` 与 `motion-reduce:transition-none`、移除 `watch` `deep: true`。
   - `web/src/App.vue`：折叠按钮补 `type="button"`、`aria-controls` 与图标 `aria-hidden="true"`；基于 `(min-width: 768px)` 媒体查询确保移动端不应用桌面折叠态。
   - `web/src/navigation.ts`：移除未读取的静态硬编码中文 `label` 字段。
   - `web/src/i18n/locales/{zh-CN,en-US}.ts`：对齐 `app.versionLabel`，清理 7 个确认 0 引用死键（`home.title`/`home.subtitle`/`nav.pipeline`/`nav.deployment`/`nav.buildStages`/`nav.pipelineTemplates`/`user.profile`），双语 1:1 补齐新增键。
   - 单测（全部轻量零警告）：新增 `passwordChangeForm.test.ts`、`AppUserMenu.test.ts`、`AppTopBar.test.ts`、`AppVerticalNav.test.ts`、`Home.test.ts`，并扩展 `navigation.test.ts` 覆盖 `getProjectSwitchListPath`。

### 验证命令与实跑结果
1. `cd web && corepack pnpm format` → **PASS**（`All matched files use Prettier code style!`）
2. `cd web && corepack pnpm lint:fix` → **PASS**（0 errors, 0 warnings）
3. `cd web && corepack pnpm typecheck` → **PASS**（`vue-tsc --noEmit` 0 errors）
4. `cd web && corepack pnpm test --reporter=default --silent=false --no-color src/views/home src/components/layout src/navigation.test.ts src/router/index.test.ts src/stores/project.test.ts src/api/project/project.test.ts src/api/repository/repository.test.ts src/api/deployment/deployment.test.ts` → **PASS**（`11 passed (11)` / `60 passed (60)`，0 warnings, 0 stderr）
5. `cd web && corepack pnpm test --reporter=default --silent=false --no-color` → **PASS**（`158 passed (158)` / `523 passed (523)`，0 warnings, 0 stderr）
6. `git diff --check`（仓库根目录）→ **PASS**（0 issues）
7. **边界与合规核查**：
   - `Home.vue`/`App.vue`/`components/layout/*`/`router/index.ts`/`i18n/index.ts`/`navigation.ts` 非测试文件硬编码中文提示/标签 0 命中（仅 `AppTopBar.vue` 语言切换短标 `'中'` 保留）。
   - 未触碰 `web/src/gen/*`、`web/src/components/ui/*`、后端文件及其他禁止目录；未新开分支、未 `git commit`/`push`。
