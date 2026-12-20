# Intent: `settings` 领域架构与代码熵减（2026-12-17）

- **状态**: Accepted
- **工作区 / 分支基线**: `D:/SourceCodes/mywork/pomelo-orbit`，直接基于 `develop` @ `df7c0d9c` 推进（不新开分支）
- **背景与目标**:
  1. 消除 `settings` 后端与配置覆盖链中的真实安全、校验与运维隐患：HTTP 日志中间件未对 `/api/setting/config` 跳过请求/响应体抓取导致 `jwt__secret_key`/`database__url`/`llm__api_key` 等主密钥明文落盘、`config/runtime` 读取基础/环境 YAML 失败时向客户端泄露宿主机绝对路径且在 `Update()` 被误归类为 400、`Config.Validate()` 漏校 `server.port`/`turnstile.verify_url`/`server.host`/`logging.file`/`logging.level` 导致可持久化启动/登录致死配置、`envfile` 超 64KiB 值返回 500 而非 400、`settingssvc` 缺 nil 依赖保护、`settingshandler` 存在 Protobuf `DoNotCopy` 值拷贝与无用 `logger` 字段，以及 Handler/Unit/Codec 单测空白。
  2. 消除 `settings` 前端的秘密暴露、数据损坏、竞态与维护性隐患：`settingApi` 缺可选 `AbortSignal`、`Settings.vue` 无取消/序号/卸载/重入守卫、加载失败死胡同（无重试按钮+重复 toast）且 409 `settings_revision_conflict` 无刷新入口、无脏值追踪导致打开秘密编辑后保存他项意外将 ENV 秘密写入 `overwrite.env`、空秘密被误掩码为 `********`、清空布尔选择器静默变 `false`、搜索隐藏的非法草稿导致保存静默失效、缺 `<form>` 与 `type="button"` / a11y 绑定与 `duration`/`integer`/CRLF 校验、直接导入 `reka-ui` `ToolbarRoot` 与硬编码中文 `aria-label`、残留 10 个死 i18n 键且 0 前端单测。

## 控制边界与保护不变量（严禁破坏）
1. **不动历史迁移、协议与共享底层**：不修改 `sql/`、`proto/orbit/v1/settings/settings.proto`、`web/src/gen/*`、`web/src/components/ui/*`。
2. **`envfile` 就地写与 inode/WAL 协议不变**：严禁将 `writeInPlace` 替换为 `os.Rename` 覆盖 `overwrite.env`（Docker 单文件 bind-mount 保护）；保持 `data/config/<file>.lock` + `prepared` → `writeInPlace` → `committed` 恢复协议、字面量 `.env` 编解码（不做 `$VAR` 插值）及对 `.env`/进程环境变量零修改。
3. **配置优先级与重启生效语义不变**：保持 `config.yaml < config.<profile>.yaml < .env(.<profile>) < 启动 ENV < overwrite.env`、`Runtime.OverridePath()` 锚定进程 `cwd`、`Runtime.Effective()/Initial()` 运行期不可变、`worker__id == ""` 推导语义，以及 `PUT`/`DELETE /api/setting/config` 继续位于 `MutatingUnitOfWork` `skipPaths`。
4. **API 契约与权限不变**：保持单数路由 `GET/PUT/DELETE /api/setting/config`、`setting:read` / `setting:write` RBAC 鉴权、批量原子更新（`revision` 乐观锁 + 同请求禁止 key 同时出现在 `updates` 与 `reset_keys`）、授权管理员可读配置项（由 HTTP 日志豁免与前端秘密最小化编辑共同防护），以及 `settings` 保持不暴露给 MCP。
5. **跨领域 i18n 与规范边界**：保留 `web/src/components/layout/AppUserMenu.vue` 使用的 12 个 `settings.passwordDialog.*` 键；仅对代码/配置键/输入编辑器使用 12px（`.app-code-content`），其余文本保持 >=14px；不引入兼容层或直接 `reka-ui` 原语；提交前必须通过全部 4 项全量门禁。
