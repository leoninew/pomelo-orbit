# Task / 子任务 T02：frontend-environment-entropy

最后修改时间: 2026-12-16 17:52:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- **总意图与权威总计划**：`D:/SourceCodes/mywork/pomelo-orbit/docs/intent/20261216-environment-entropy.md`、`D:/SourceCodes/mywork/pomelo-orbit/docs/plan/20261216-environment-entropy.md`（任务 ID `T02` / 频道任务 `0SHZQ0EPG03M6`，方案修订 `r1`）
- **交付与验收**：完成 `environment` 领域前端 P1-1 熵减与轻量单测更新，全量前端检查零警告通过；对应意图验收标准 `A06`。
- **工作范围与直接依赖**：
  - **可写文件**：
    - `web/src/components/environment/...`（含新增 `sshInitCommand.ts` / `sshInitCommand.test.ts`、`environmentAccessGuards.ts` / `environmentAccessGuards.test.ts` 及更新 `environmentForm.ts` / `environmentForm.test.ts` / 对应 Vue 组件 import）
    - `web/src/views/environment/EnvironmentPage.vue`
    - `web/src/views/project/ProjectInitializationPage.vue`
    - 本任务文档 `docs/task/20261216-environment-entropy/T02-frontend-environment-entropy.md` 的接收与交付章节
  - **禁止修改**：
    - `web/src/gen/...`（由 `T01` 刷新 Proto TS 产物，严禁碰撞）
    - 任何 Go / SQL / Proto / 后端文件
    - 不强行合并 `EnvironmentTargetFields.vue` 与 `EnvironmentAccessDialog.vue` 的 UI 模板（控制边界）
    - 不在 `environmentForm.ts` 留下兼容 re-export 别名层（直接更新所有调用方 import）
    - 不执行 `git commit` / `git push`
    - 不触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216` 工作区
- **技术方案与检查**：
  1. **共享 SSH 初始化命令拼装**：
     - 新增 `web/src/components/environment/sshInitCommand.ts`：统一封装 `buildSshKeyComment` + 缺失元数据时报错/返回约定 + 按 `platform` 分流 `buildWindowsSshInitializationCommand` / `buildLinuxSshInitializationCommand`。
     - `EnvironmentPage.vue`（`574-600`）与 `ProjectInitializationPage.vue`（`792-818`）直接复用该共享函数，消除 ~30 行重复拼装与重复 import；保留两页原有的错误文案映射与弹窗交互行为。
     - 新增轻量单测 `web/src/components/environment/sshInitCommand.test.ts`，覆盖 Linux / Windows 拼装与元数据缺失边界。
  2. **拆分与去重 `environmentForm.ts`**：
     - 新增 `web/src/components/environment/environmentAccessGuards.ts`：迁入 `AccessActivationDisabledReason`、`AccessProbeDisabledReason`、`findActiveEnvironmentAccess`、`hasLocalEnvironmentAccess`、`localPlatformMatchesEnvironment`、`canCreateLocalAccess`、`accessActivationDisabledReason`、`canProbeEnvironmentAccess`、`accessProbeDisabledReason`。
     - 更新所有调用方（`EnvironmentAccessTable.vue`、`EnvironmentAccessDialog.vue`、`EnvironmentPage.vue`、`ProjectInitializationPage.vue` 等）直接从 `environmentAccessGuards` 导入，不在 `environmentForm.ts` 保留兼容 re-export。
     - 在 `environmentForm.ts` 内部抽取共享 SSH 字段校验 helper（消除 `validateEnvironmentAccessForm` 与 `validateEnvironmentForm` 中重复的 `host`/`port`/`username` 校验）与共享本机 SSH 预填 helper（消除 4 处重复的 `localDisplay` + 平台匹配判断），顺手精简同构的 `HasErrors` / `assign*Errors` 样板。
     - 新增 `environmentAccessGuards.test.ts` 并精简更新 `environmentForm.test.ts`，遵循 `best-practices:frontend-unit-testing`（轻量纯函数单测，零警告，无多余集成/串联测试）。
  - **必跑检查**（均在 `D:/SourceCodes/mywork/pomelo-orbit/web` 执行）：
    - `corepack pnpm format`
    - `corepack pnpm lint:fix`
    - `corepack pnpm typecheck`
    - `corepack pnpm test --reporter=default --silent=false --no-color`
    - `git diff --check -- web/src/components/environment web/src/views/environment web/src/views/project`

## Handoff and reception / 交接与接收

- **分配与授权**：总计划 `r1` / 分配编号 `T02-r1-20261216-1752` / 执行者 `前端开发`（`0SHXMMQ1G02YJ`） / 频道任务 `0SHZQ0EPG03M6` / 授权依据 Conflua 频道 `0SHXCV9H8036B` `seq: 41`
- **工作区、基线和前置版本**：主目录 `D:/SourceCodes/mywork/pomelo-orbit`，分支 `refactor/environment-entropy`，基线 `ead054c4`，无前置任务依赖
- **回报位置与渠道**：写回本文件「接收记录」与「Progress and submission / 进展与交付」，并通过 Conflua `message_publish` 在频道 `0SHXCV9H8036B` 定向汇报 `@产品`（`0SHXCXVQM00W5`）并引用派发消息
- **接收记录**：2026-12-16 17:53 由 `前端开发（0SHXMMQ1G02YJ）` 接收分配编号 `T02-r1-20261216-1752`，已核对权威工作目录 `D:/SourceCodes/mywork/pomelo-orbit`（分支 `refactor/environment-entropy`，基线 `ead054c4`）及写入边界，并将频道任务 `0SHZQ0EPG03M6` 更新为 `in_progress`。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `T02`（`environment` 领域前端熵减 P1-1）全部代码拆分、去重、轻量单测更新与全量验证，无阻塞，等待主责验收。
- 交付：
  - **共享 SSH 初始化命令拼装**：
    - `web/src/components/environment/sshInitCommand.ts`（新增）：统一封装 `buildSshKeyComment`、元数据缺失判定（返回 `{ ok: false, reason: 'metadata_missing' }`）及按 `platform` 分流 `buildWindowsSshInitializationCommand` / `buildLinuxSshInitializationCommand`。
    - `web/src/components/environment/sshInitCommand.test.ts`（新增）：轻量单测覆盖 Linux / Windows 命令拼装与 `keyCreatedAt` / `sourceHost` 缺失边界（3 tests）。
    - `web/src/views/environment/EnvironmentPage.vue` 与 `web/src/views/project/ProjectInitializationPage.vue`：直接复用 `buildSshInitializationCommand`，移除 3 个底层 SSH 工具的重复 import 与重复拼装逻辑，保留原有错误文案映射与弹窗交互。
  - **拆分节点访问能力守卫与去重表单逻辑**：
    - `web/src/components/environment/environmentAccessGuards.ts`（新增）：迁入 `AccessActivationDisabledReason`、`AccessProbeDisabledReason`、`findActiveEnvironmentAccess`、`hasLocalEnvironmentAccess`、`localPlatformMatchesEnvironment`、`canCreateLocalAccess`、`accessActivationDisabledReason`、`canProbeEnvironmentAccess`、`accessProbeDisabledReason`。
    - `web/src/components/environment/environmentAccessGuards.test.ts`（新增）：迁移并补齐节点本地创建、激活与探测能力守卫轻量单测（2 tests）。
    - `web/src/components/environment/environmentForm.ts`：彻底移除已迁出的守卫函数（**不保留兼容 re-export**）；抽取内部 `validateSshTargetFields`、`prefillLocalSshFields`、`sshConfigRequestFromForm` 消除 SSH 字段校验、4 处本机 SSH 预填及 SSH payload 组装重复；以通用 `hasFormErrors` + `Object.assign` 精简重复的 `HasErrors` / `assign*Errors` 样板。
    - `web/src/components/environment/environmentForm.test.ts`：移除已迁至 `environmentAccessGuards.test.ts` 的守卫断言，聚焦基础表单、接入表单、初始化表单校验（含共享 SSH 校验）、dirty 状态与本机 SSH 预填条件（5 tests）。
    - 直接更新全部调用方 import：`EnvironmentAccessTable.vue`、`EnvironmentAccessDialog.vue`、`EnvironmentPage.vue`、`ProjectInitializationPage.vue`。
- 版本和证据：
  - 权威工作目录：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `refactor/environment-entropy`（基线 `ead054c4`）。未触碰 `pomelo-orbit-1216`、`web/src/gen/` 或任何 Go/SQL/Proto/后端文件，未合并 `EnvironmentTargetFields.vue` 与 `EnvironmentAccessDialog.vue` UI 模板，未执行 `git commit`/`git push`。
  - 变更范围：修改 6 个既有前端文件（`+167 / -299` 行）+ 新增 4 个文件（`sshInitCommand.ts`、`sshInitCommand.test.ts`、`environmentAccessGuards.ts`、`environmentAccessGuards.test.ts`）+ 回填本任务文档。
- 检查和验收（均在 `D:/SourceCodes/mywork/pomelo-orbit/web` 执行）：
  - `corepack pnpm format`：通过（`All matched files use Prettier code style!`，exit 0）。
  - `corepack pnpm lint:fix`：通过（`eslint src --fix --fix-type=problem --cache`，exit 0）。
  - `corepack pnpm typecheck`：通过（`vue-tsc --noEmit`，exit 0）。
  - `corepack pnpm test --reporter=default --silent=false --no-color`：通过（`Test Files 70 passed (70)`，`Tests 290 passed (290)`，零警告；含 `sshInitCommand.test.ts` 3 passed、`environmentAccessGuards.test.ts` 2 passed、`environmentForm.test.ts` 5 passed、`EnvironmentAccessTable.test.ts` 1 passed、`EnvironmentAccessDialog.test.ts` 1 passed）。
  - `git diff --check -- web/src/components/environment web/src/views/environment web/src/views/project`：通过（exit 0）。
- 风险与未完成项：无未完成项；待主责 `产品` 验收。
