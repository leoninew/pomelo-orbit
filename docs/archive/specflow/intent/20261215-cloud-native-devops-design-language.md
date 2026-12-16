# Intent / 意图：现代云原生 DevOps 前端设计语言升级（方案 A）

最后修改时间: 2026-12-15 22:17:30

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- 将 Pomelo Orbit 既有前端视觉升级为「现代云原生 DevOps 风格（方案 A）」，在保留现有路由、页面结构、业务字段与交互流程的前提下，通过色彩、字体层级、壳层比例与运行态信号组件提升工程辨识度与扫视效率。
- 解决当前界面的核心张力：主按钮（纯黑/纯白）与导航/链接（紫蓝 `#526fe8`）双主色割裂、浅色灰底偏闷、文字层级过平、首页 3D 糖果色白底插画与深色模式及 DevOps 语境脱节、状态徽标与 DAG 节点信号表达偏弱。
- 设计基线已在 Ardot 文件 `01 - Pomelo Orbit - 设计系统`（`fileId: 740581635936559`，变量集 `Orbit Cloud A`，样例页 `07 · 方案A · 首页概览` 与 `08 · 方案A · 代码仓库`）确认。

## Scope / 范围

- 覆盖 `web/` 全站共享主题变量（浅色纯白开放画布 + 深色 Obsidian Carbon）、外壳（顶栏/侧栏/项目切换器）、共享 UI 控件（按钮、输入、选择、分页、状态徽标、Toast、详情卡片）、首页概览、仓库列表、流水线 DAG 节点、环境终端暗色对齐及登录页。
- 同步更新现行规范 [前端界面规范](../../../frontend-design.md)、文档索引 [文档](../../../README.md) 及文档站品牌色 `docs/.vitepress/theme/style.css`；并从 Ardot 设计文件（`01` / `02` / `03` / `04` 四页）复刻应用方案 A 令牌的静态设计语言 HTML 存档至 `docs/design/`。
- 不改动后端、Protobuf/HTTP API、权限模型、路由路径、业务表单校验及提交流程，不启动或重启开发服务器，不修改历史迁移或归档文档。

## Acceptance criteria / 验收标准

- A01（双主题与主色统一）：浅色采用 100% 纯白 `#FFFFFF` 开放画布 + 无色偏中性发丝线 `#E5E7EB`，深色采用 Obsidian Carbon（`#0A0A0D` / `#0F1014`）；主按钮、顶栏与侧栏激活态、链接、焦点环及选中页码统一为轨道钴蓝（Light `#2663FF` / Dark `#4D8BFF`），Portal/Teleport 浮层共用变量。
- A02（文字与等宽边界）：正文、表头、表格数据、分支、编码与状态徽标统一使用无衬线常规体（`400`），克制使用 `Medium (500)`（仅品牌名、页面/区块标题、激活导航与主按钮），首页 KPI 指标使用 `28px SemiBold tabular-nums`；`12px` 与等宽字体严格收敛在代码编辑器、命令、日志与终端（`.app-code-content`），ID 列保持完整展示不截断。
- A03（壳层与工程密度）：桌面顶栏 `56px`、展开侧栏 `220px`（激活项带左侧 `3px` 钴蓝导轨与淡蓝高亮面，子项文字与分组标题对齐）、标准表单与按钮控件 `36px`、开放表格纯白表头 + 上下发丝线 + `46px` 普通行高。
- A04（典型 DevOps 场景）：首页保留四项指标、四张原图与双最近记录表，指标卡结合 `2px` 信号色短标与 `28px` 大数字；仓库列表保留八列、搜索、分页与操作，编码使用无边框中性浅底标签、分支使用图标 + 文本；状态徽标统一为信号圆点 + 柔底细边胶囊；DAG 阶段节点带左侧状态色导轨；终端暗色底色与全局深色画布对齐；登录页补充品牌标识。
- A05（文档与质量门禁）：更新 [前端界面规范](../../../frontend-design.md) 与 SpecFlow 文档；`web/` 通过 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test` 与 `corepack pnpm build`。
- A06（本地静态设计语言 HTML 存档）：在 `docs/design/` 产出对应 Ardot `01`–`04` 的 4 个静态 HTML 页面，统一应用方案 A 双主题（Light/Dark 可切换），可直接本地打开浏览。

## Workload and decomposition / 工作量与拆分

- 拆分为两条无文件重叠的并行任务线由 `agy+neon` 成员执行：`web/` 前端落地（`T2`）与 `docs/design/` 静态 HTML 复刻（`T3`），由主责统筹验收收口（`T1`）。

## Questions and decisions / 未决问题与决定

- 视觉方向：用户选定现代云原生风，并在 A/B 对比后明确确认采用**方案 A（纯白开放极净画布 + Obsidian Carbon 深色）**，同时要求正文减少等宽与粗体使用、颜色更鲜明（Conflua 频道 `0SHPVXV0M01HN`，`seq: 6/7/8/14/16/17`）。
- 首页四张原图：按用户追加要求（`seq: 26`）完整保留 `web/src/assets/images/1..4.png`，与方案 A 的开放指标条（`2px` 信号色短标 + `28px` 数字）融合展示。

## Risks and review / 风险与审查记录

- 风险：收紧全局控件高度（`40px → 36px`）与表格行高（`52px → 46px`）可能影响个别写死 `h-10` 的局部视图对齐；实施中保持共享类名一致性并核查现有组件与测试。
- 授权来源：用户于 Conflua 频道 `0SHPVXV0M01HN` 消息 `seq: 17`、`seq: 19` 明确授权路线 1（不补 Ardot 样例页）、更新 `docs/frontend-design.md`、按需拉起 `agy+neon` 完成开发及复刻 `01`–`04` 静态 HTML 至 `docs/design/`，对应频道任务 `T1`–`T3`。
