# 开发约定

- 先读相关代码和测试，沿用项目职责边界；文档与代码冲突时以代码为准。
- 直接实现当前设计；不添加兼容层、别名、默认值兜底或新旧逻辑并存。
- 信任项目内部已定义的类型和数据契约，不对自行生成或持久化的数据重复校验、规范化或兜底；校验限于外部输入及真实业务、安全边界。
- 未经用户要求，不启动、停止或重启开发服务器，不修改已执行的迁移。
- API 路由使用单数形式，如 `/api/ci/repository`。
- 前端位于 `web/`，使用共享组件和现有样式；不散落底层 Reka primitives。时间展示使用 `web/src/utils/time.ts`。
- 代码编辑、代码与命令展示、日志及终端内容统一使用 12px；其他前端文字不使用 12px，除非用户明确要求。
- 页面表格的 ID 列完整展示，不使用截断组件。
- 后端遵循既有事务、仓储和日志边界。架构与测试依赖治理见 [后端技能](.agents/skills/backend-architecture-governance/SKILL.md)。
- 前后端优先用轻量单测覆盖当前业务的主要流程和真实失败边界，不新增耗时的集成测试或专门的并发、竞态测试，不保留已移除行为的断言。
- 前端只保留轻量单测，不做并发、性能、集成、端到端或整页串联测试；见 [前端测试技能](.agents/skills/frontend-unit-testing/SKILL.md)。后端持久化、事务及协议测试按实际边界分类。

## 验证

- 前端：在 `web/` 运行 `corepack pnpm lint:fix`、`corepack pnpm typecheck`，按变更补充单测。
- Go：运行 `task check` 和 `go test ./cmd/... ./internal/...`。
- 前后端单测：`task test`；完整 Go 测试：`go test ./cmd/... ./internal/... ./sql`。
- 使用项目现有工具；计时使用 `-count=1`，不依据缓存结果判断性能。

## 文档

- 入口为 [README](README.md) 和 [业务模型与文档](docs/README.md)。文档只记录必要约定与操作，不复述代码和工作过程。
- 进行中的 SpecFlow 文档位于 `docs/intent|spec|plan|verification`；完成后归档到 `docs/archive/specflow/`。
- `docs/archive/` 仅供历史追溯，不作为当前实现或验收依据。
- 项目技能维护于 `.agents/skills/`。
