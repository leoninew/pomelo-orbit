# Intent: 20261220-frontend-shared-primitives-unification

最后修改时间: 2026-12-20 13:49:00

## 背景与问题
在完成 M3（前端 URL 级项目作用域）之后，`web/src/` 仍有三类高熵跨领域重复基础设施与架构边界违规问题：
1. **SSE 流式读取逻辑双份实现与流泄漏**：`web/src/api/log/log.ts`（174 行）与 `web/src/api/assistant/assistant.ts`（269 行）重复实现了鉴权头拼接、`AbortSignal` 转发、非 OK HTTP 错误归一化与 401 `handleUnauthorized`、大小写无关 `text/event-stream` 校验、`ReadableStream` + `TextDecoder` + `EventStreamParser` 读取循环与 `finally` 资源释放；且 `assistant.ts` 在 `Content-Type` 不匹配时遗漏取消 `response.body`，存在连接泄漏。
2. **远程搜索选择器三份 95% 复制粘贴（744 行）且旧副本缺失竞态/中止/禁用守卫**：`ArtifactRegistrySelect.vue`（281 行）、`RepositorySelect.vue`（229 行）与 `RepositoryCredentialSelect.vue`（234 行）实现同一套远端分页搜索 + 已选详情回查模式，但后两者缺失 `AbortController`、`isAbortError` 过滤与 `disabled` 守卫，且 `repositoryApi.get` 缺少可选 `signal?: AbortSignal`。
3. **20 个生产文件绕过 `web/src/components/ui/` 直接散落导入 `reka-ui` 原语**：直接违背项目规范 `AGENTS.md`（“前端位于 `web/`，使用共享组件和现有样式；不散落底层 Reka primitives”），且 `web/eslint.config.js` 缺少永久门禁规则阻止回流。

## 目标与价值
- 抽取共享 SSE 客户端 `web/src/utils/sse-client.ts`，在不破坏 `api/log` 与 `api/assistant` 对外契约和单测的前提下消除传输层重复并修复 `response.body` 未取消泄漏。
- 抽取共享组合式函数 `web/src/composables/useRemoteSelect.ts`（并加固规范 `utils/request.ts:isAbortError` 与 `repositoryApi.get` 可选 `signal`），将 3 个远程选择器收拢为薄包装组件（净删 ~450 行）并补齐中止/禁用守卫。
- 在 `web/src/components/ui/` 补齐薄共享封装组件（复用 `style.css` 既有样式类），将全部 20 个非 `components/ui/` 生产文件的 `reka-ui` 直接导入归零，并在 `web/eslint.config.js` 固化 `no-restricted-imports` 永久防回流门禁。

## 范围与控制边界
- **包含**：
  - `web/src/utils/sse-client.ts`（及单测）、`web/src/api/log/log.ts`、`web/src/api/assistant/assistant.ts`；
  - `web/src/utils/request.ts`（`isAbortError` 覆盖任意对象 `name === 'AbortError' | 'CanceledError'` 及 `request.test.ts`）、`web/src/api/repository/repository.ts`（`get` 补可选 `signal`）、`web/src/composables/useRemoteSelect.ts`（及单测）、3 个远程选择器及 2 份对应单测微调；
  - `web/src/components/ui/` 共享封装组件及 `uiWrappers.test.ts`、全部 20 个非 `components/ui/` 生产消费文件、`web/eslint.config.js`。
- **不包含**：
  - 不改动后端代码（`internal/`、`cmd/`、`sql/`、`proto/`）；
  - 不在本模块批量迁移其余 10 份历史 `isAbortError` 副本或 `useStatusAsync.ts`（已独立规划为下一紧邻模块 M7，保持单模块变更紧凑可控）；
  - 不改动 `RouteManagedTargetSelect.vue`（纯本地级联选择）、不改动历史 pipeline/artifact/`ServiceComponentDetail` i18n；
  - 不新增第三方 npm 依赖，不引入新视觉风格或兼容性 re-export 别名。

## 成功标准
1. `rg -n "from ['\"]reka-ui['\"]" web/src/ --glob '!**/components/ui/**' --glob '!**/*.test.ts'` 返回 **0 条**，且 `web/eslint.config.js` 对违规直接导入报错。
2. `api/log/log.test.ts` 与 `api/assistant/assistant.test.ts` 零破坏全绿，新增 `sse-client.test.ts` 覆盖超时/中止/401/非 SSE `body.cancel()`/提前 `stop()`/回调异常隔离。
3. 3 个远程选择器统一复用 `useRemoteSelect.ts`，`RepositorySelect` 与 `RepositoryCredentialSelect` 具备完整 `AbortController`、`isAbortError` 与 `disabled` 守卫。
4. 全量门禁零错误零警告通过：`corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test`（0 warnings）、`task check`（0 issues）、`git diff --check`。
