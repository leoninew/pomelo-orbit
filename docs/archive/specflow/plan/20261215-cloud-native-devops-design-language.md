# Plan / 计划：现代云原生 DevOps 前端设计语言升级（方案 A）

最后修改时间: 2026-12-15 22:30:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 依据 [意图](../intent/20261215-cloud-native-devops-design-language.md)（`Accepted`）与频道 `0SHPVXV0M01HN` 授权消息 `seq: 17`、`seq: 19`（任务 `T1`–`T3`），覆盖验收标准 `A01`–`A06`。

## Technical decisions / 技术设计与决策

1. **主题变量集中于 `web/src/style.css`**：
   - 浅色 `:root` 使用纯白 `#FFFFFF` 画布/表面、无色偏中性发丝线（`--border: 220 13% 91%`、`--input: 220 13% 86%`）、统一轨道钴蓝（`--primary` 与 `--workspace-brand: #2663ff`）及五组 DevOps 信号色变量（`--orbit-signal-{info,success,warning,danger,neutral}` 含主色/文字/柔底/边框）。
   - 深色 `.dark` 使用 Obsidian Carbon（`--background: 240 13% 4%`、`--card: 225 14% 7%`、`--popover: 225 14% 9%`、`--border: 225 12% 16%`）与高明度钴蓝 `#4d8bff` 及对应暗色信号变量。
2. **排版层级收敛于 `web/tailwind.config.js` 与共享类**：
   - 增补 `fontFamily.mono`（`JetBrains Mono` 栈）与 `fontSize.metric`（`1.75rem / 2.125rem`），避免组件内散落 `text-[...]` 任意值。
   - 保持 `14px` 默认 UI 字号与 `12px` 代码/命令/日志/终端约束；正文、表头、单元格、徽标与次级按钮采用 `400` 常规体；`500` 字重仅用于品牌名、标题、主按钮与激活导航；KPI 数字用 `28px font-semibold tabular-nums`。
3. **外壳、表格与共享组件样式统一**：
   - 桌面顶栏 `56px`，展开侧栏 `220px`（与主画布共享 `--background`，顶部菜单、左导航与左下用户区统一采用 `20px` 缩进的不封口发丝线，互不顶边与交叉；侧栏激活项左侧 `3px` 钴蓝导轨 + 淡蓝底色，子项左内边距 `34px` 对齐分组标题），主工作区 `px-8 py-7`（桌面）。
   - 标准表单输入、下拉、搜索框、按钮、分段控件统一 `h-9`（`36px`）；开放表格 `.app-data-table` 采用纯白/主画布表头 + 上下 `1px` 发丝线 + `46px`（`h-11.5`）普通行高；新增 `.app-code-chip` 用于仓库编码等无边框轻量中性标签。
   - `AppBadge`（`variant="status"`）与 `ServiceStatusBadge` 统一为 `7px` 信号圆点 + 柔底 + 细边胶囊；`AppToaster` 复用意图信号变量；`utils/status.ts` 同步 DAG 边与节点状态色；`StageNode.vue` 增加左侧 `4px` 状态色导轨。
4. 典型页面与静态设计文档并行推进：
   - `T2`（`前端开发`，仅写 `web/`）：落地 `AppBadge`、`ServiceStatusBadge`、`AppToaster`、`status.ts`、`StageNode`、`Home.vue`（保留原 4 张首页图 `assets/images/1..4.png` 并融合 `2px` 信号色短标与 `28px` 指标数字）、`RepositoryPage.vue`、`EnvironmentTerminalDrawer.vue`、`Login.vue`、排查全站局部 `h-10` 冲突并补充轻量单测与验证。
   - `T3`（`设计归档`，仅写 `docs/design/`）：通过 `ardot-local` MCP 读取 `01 - Pomelo Orbit - 设计系统` 的 `01`/`02`/`03`/`04` 四页结构，结合方案 A 变量（`Orbit Cloud A`、`docs/frontend-design.md`、`web/src/style.css`），复刻 4 个支持亮/暗切换的自包含静态 HTML 至 `docs/design/`。
5. **回退与边界**：所有变更限定于前端样式、指定组件与文档，无后端或持久化变更；若需回退直接撤回对应提交即可。

## Implementation steps / 实施步骤

1. 更新 [前端界面规范](../../../frontend-design.md)、[文档索引](../../../README.md) 与 `docs/.vitepress/theme/style.css`。
2. 更新 `web/tailwind.config.js`、`web/src/style.css` 与 `web/src/styles/workspace.css`（双主题变量、控件/表格密度、导航与首页/仓库/对话样式）。
3. 更新外壳与共享组件：`App.vue`、`AppTopBar.vue`、`AppVerticalNav.vue`、`AppBadge.vue`、`ServiceStatusBadge.vue`、`AppToaster.vue`、`utils/status.ts`、`StageNode.vue`。
4. 更新典型页面：`Home.vue`（保留原 4 张图 `assets/images/1..4.png` 并融合 `2px` 信号色短标与 `28px` 指标数字）、`RepositoryPage.vue`、`EnvironmentTerminalDrawer.vue`、`Login.vue`，并补充 `AppBadge` / `status` 轻量单测覆盖新状态契约。
5. 运行 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test`、`corepack pnpm build` 与 `git diff --check`，回填验证记录与频道任务状态。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：`产品`（`0SHPVZTTC02ED`），频道 `0SHPVXV0M01HN`，工作目录 `d:/sourcecodes/mywork/pomelo-orbit`。
- 阶段授权：用户于消息 `seq: 17`、`seq: 19` 授权按路线 1 实施并拉起 `antigravity / gemini-4-neon`（默认 `high` 推理强度）并行推进，动态状态维护在频道任务 `T1`–`T3`。

| ID | 任务目标 | 直接前置 | 负责成员与可写范围 | 验收归属 |
| --- | --- | --- | --- | --- |
| T1 | 总统筹：主题变量、外壳底座、规范文档与集成验收 | 无 | `产品`（主责；`docs/frontend-design.md`、`docs/README.md`、`docs/intent\|plan\|verification`、已完结 `web/` 基础层） | A01–A06 |
| T2 | 完成 `web/` 方案 A 剩余共享组件、典型页面、密度一致性与前端检查 | 主责已写入的 `web/` 基础层 | `前端开发`（仅写 `web/`） | A01–A05 |
| T3 | 从 Ardot MCP 复刻 `01`–`04` 四个静态设计语言 HTML | `docs/frontend-design.md` 与 `web/src/style.css` | `设计归档`（仅写 `docs/design/`） | A06 |

- 集成顺序与责任：`T2` 与 `T3` 文件边界完全不重叠，并行实施；双方交付后由主责审查真实 `git diff` 并独立复跑前端检查与链接/HTML 核验，收口 `docs/verification/` 与频道任务。

## Checks and review / 检查与审查记录

- 检查入口（`web/`）：`corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test`、`corepack pnpm build`，以及仓库根 `git diff --check`。
- 未改动 Go 后端，不运行后端测试；不启动或重启开发服务器。
