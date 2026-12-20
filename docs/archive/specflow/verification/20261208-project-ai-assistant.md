# Verification / 验收记录：project-ai-assistant

最后修改时间: 2026-12-08 14:05:00

## 1. 验收范围与交付基线

- **总意图**：[docs/intent/20261208-project-ai-assistant.md](../intent/20261208-project-ai-assistant.md)（`Accepted`）
- **总计划**：[docs/plan/20261208-project-ai-assistant.md](../plan/20261208-project-ai-assistant.md)（`rev-2`，`Accepted`）
- **三阶段垂直闭环基线**：
  - **T01（闭环 1）**：`develop@9f01b9ab2a75ef40c840063743c8350c62f3ab36`（MCP Core 架构治理与 CD 全量缺口补齐，51 文件）
  - **T02（闭环 2）**：`develop@3b9038d9c49457761ea7986e645be33b3e73cf92`（CI 用例补齐、42 个 CI MCP 工具与 Dialogue CI+CD 护栏，29 文件）
  - **T03（闭环 3）**：基于 `develop@3b9038d9` 的工作树（OpenAI SSE 流式、三库迁移 `000063` 轨迹持久化、`/api/assistant/*` & `assistant.proto`、Web `/assistant` 一级入口与详情页一键排查、活文档收口）

## 2. 验收项核对矩阵（A01–A05）

| 验收编号 | 验收目标 | 实现与核验证据 | 结论 |
| --- | --- | --- | --- |
| `A01` | 统一 MCP Core、Toolset 裁剪、`readOnly` 过滤与三级作用域解耦 | `internal/api/mcp/orbit` + `internal/infrastructure/mcp/orbit` 替换旧 `delivery` 包；6 组 Toolset（`core`/`ci_config`/`ci_run`/`cd_config`/`cd_deploy`/`cd_ingress`）共 126 工具在注册期按 `Toolsets`/`ReadOnly` 强过滤；`scope.go` 实现成员级 / 环境就绪级 / 网关就绪级三级解耦，无网关项目可正常选择并运行 CI | 通过 |
| `A02` | 工具契约干净治理与事务边界严谨 | 全量统一 `orbit_*` 前缀，移除伪 HTTP `request_summary`/`steps`、Proto 入参耦合与 3 个重叠组件补丁工具；全量工具通过 `schema_test.go` JSON Schema 校验；纯 DB 写走 `addWriteTool` 短 UoW，异步/外部 I/O 走 `addExternalWriteTool`；`pipeline_run` 触发/重试/取消/删除均在应用层 `runInTransaction` 原子保护并通过真实 SQLite 故障注入与回滚测试 | 通过 |
| `A03` | 全域 CI+CD 能力与零成本安全底线 | 补齐 20 个 CD 缺口工具与 42 个 CI 工具，新增 `StageLog`（分页/UTF-8 边界/本地+SSH）与 `WaitPipelineRun`；凭据工具仅访问元数据接口（不碰解密/密文）；Dialogue 护栏与 `orbitInstructions` 明确 CI 成功绝不隐式触发 CD 部署，且单轮每流水线最多触发/重试一次 | 通过 |
| `A04` | 项目级 AI 助手全栈升级与去 `deployment-dialogue` 化 | `openai.Client.CompleteStream` 真流式（含 `function.name` 与 `arguments` 按 `index` 聚合、超长行、`context.Canceled`/`DeadlineExceeded` 透传）；三库迁移 `000063` 持久化 `tool_calls_json`（SQLite 62→63→62 实测通过）；Proto 收敛至 `proto/orbit/v1/assistant/assistant.proto`、HTTP 收敛至 `/api/assistant/*`（移除同步 `/turn`）；Web 升级为顶级一级入口 `/assistant`，支持范围/只读切换、实时流式渲染、主动停止生成、历史轨迹还原及 CI/CD 详情页「交给 AI 排查」一键带上下文跳转 | 通过 |
| `A05` | 活文档同步、旧契约零残留与全仓门禁全绿 | `docs/handbook/reference/mcp.md`、`docs/handbook/guides/assistant.md`（替代 `deployment-dialogue.md`）、`docs/.vitepress/config.mts` 及交叉链接全部更新且 VitePress 无死链构建通过；HTTP/Proto/Web/活文档旧命名零残留；`task sqlc`、`task proto` 幂等；前后端与 `./sql` 全量门禁全绿 | 通过 |

## 3. 质量双门禁与缺陷关闭记录

- **T01 独立审查（`T01.4` → `T01.5` → `T01.6`）**：发现并根治 4 项 P1（`tls.X509KeyPair` 下沉 `route/usecase`、清理 `jsonschema:"required"` 与必填子字段 tag、补全路由 ACME 字段、收敛 12 个控制面工具作用域至 `currentProjectId`），复审放行。
- **T02 独立核验与深度审查（`T02.3` + `T02.3.5`）**：发现并修复无外层 MCP 事务下 `pipeline_run` 触发/重试入队失败残留活动运行与取消非原子问题，通过真实 SQLite 回滚/故障注入回归与内存 MCP+Dialogue 联调；深度审查 0 项 P0/P1 放行，并收口 `StageLog` 空 `reader` 防御、5 个 CI 服务 `var _` 编译期断言与 `orbitInstructions` 边界提示。
- **T03 独立核验与深度审查（`T03.3` + `T03.3.5`）**：发现并修复 `openai/client.go` 同一 `index` 下 `function.name` 分片覆盖缺陷（回归先红后绿）；补齐 Gin 路由 SSE/权限/取消测试与前端断流测试；深度审查 0 项 P0/P1 放行，并在 `T03.4` 全部收口 4 项 P2：多轮流式衔接、清理未使用的 `openai.Client.Complete` 死代码与保留流内错误摘要、`AppTopBar.vue` 与 `DeploymentPage.vue` `DIALOGUE_READ` 权限守卫、`openai/client.go` 与 `dialogue/usecase/service.go` 错误文案收敛。

## 4. 最终实跑门禁证据

- `task check`（`vue-tsc`、`eslint`、`prettier`、`golangci-lint config verify / fmt --diff / run`）：退出 0，`0 issues.`
- `go test -count=1 ./cmd/... ./internal/... ./sql`：全部测试包通过
- `cd web && corepack pnpm lint && corepack pnpm typecheck && corepack pnpm test`：52 个测试文件 / 230 项测试全部通过，零警告
- `git diff --check -- ":!scripts/merge_orbit_databases.*"`：退出 0，无输出
- 原有未追踪无关文件 `scripts/merge_orbit_databases.{md,py}` 全程未修改、未暂存
