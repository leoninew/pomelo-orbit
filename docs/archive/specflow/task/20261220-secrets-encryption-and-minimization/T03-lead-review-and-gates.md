# Task T03: 20261220-secrets-encryption-and-minimization — Lead 双端审查、全量门禁与提交收口

最后修改时间: 2026-12-20 15:18:00

## 元信息
- **状态**: `Accepted`
- **负责人**: `@产品`
- **关联 Plan**: [20261220-secrets-encryption-and-minimization.md](../../plan/20261220-secrets-encryption-and-minimization.md)

## 验收清单
1. 核对未触碰历史迁移 `000001`–`000072`；核对 `000073` 三方言对称、启动回填具备 `IsFernetToken` 错密钥 fail-fast 与幂等性；核对 `gateway_config.dns_api_token`/`route.cert_key` 零明文降级兜底、`deployment.options_json` 零 `DNSApiToken`、`project_handover` 导出零明文且导入无条件解密、`logging.go` 脱敏 `pem_content`、compose 权限 `0o600`。
2. 核对 `GatewayResp`/`ProjectInitializationDefaults` 零明文 `dns_api_token` 字段残留，前端 Gateway/ProjectInitialization 全部切为秘密最小化写专用表单。
3. 独立复跑 4 项全量门禁：`task check`（`0 issues.`）、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`、`web` Vitest（0 warnings）、`git diff --check`。
4. 落盘 `docs/verification/20261220-secrets-encryption-and-minimization.md`（`Accepted`），更新任务状态并在 `develop` 上原子提交（不推送），向 `@用户` 汇报。
