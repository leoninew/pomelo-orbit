# Task / 子任务 T02：docker-auth-and-cd-deploy

最后修改时间: 2026-12-30 12:04:00

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261230-artifact-registry-first-class.md`（`Accepted`）、`docs/plan/20261230-artifact-registry-first-class.md`（Rev 1，`Accepted`），对应频道任务 `T3`
- 交付目标与验收：完成 `A03`（共享 Docker Auth 底座抽离、CI 复用重构、CD 部署/重启/网关受理期冻结与本机/SSH Linux & Windows 隔离鉴权执行与全路径清理）
- 可写范围与前置依赖：
  - 前置依赖：`T01` 合流通过
  - 可写文件边界：`internal/infrastructure/runner/**`、`internal/application/deployment/**`、`internal/bootstrap/http.go`、`internal/bootstrap/worker.go`、`internal/bootstrap/stores.go`
  - **禁止修改**：`web/**`、`sql/**`、`proto/**`、`docs/README.md`
- 实施步骤与检查入口：
  1. 新建 `internal/infrastructure/runner/dockerauth/`，提供 `Credential`、`FileStoreConfig(hosts ...string)`（多 host 隔离 `config.json`，无 `credsStore`）、`LoginAll`（非敏感日志 + stdin 传密）。重构 `internal/infrastructure/runner/pipeline/docker.go` 与 `internal/infrastructure/runner/ssh/pipeline.go` 复用之。
  2. 在 `deploymentport` 新增 `RegistryCredential`、`DeploySettings.RegistryCredentials`，在 `dockerrunner.LifecycleRunner` / `deploymentport.Runtime` / `localrunner.Runtime` / `sshrunner.Runtime` / `targetrunner.Runtime` 扩展 `RunWithDockerAuth`：
     - 本机：`os.MkdirTemp("", "pomelo-orbit-docker-config-*")` + `defer os.RemoveAll` + `0600` `config.json` + 逐个 stdin `docker --config <dir> login` + 在 `serviceDir` 运行 `docker --config <dir> compose ...`。
     - SSH（Linux & Windows）：在环境工作根创建 `.orbit-docker-config-<ulid>`（Linux `0700`）+ `defer` 使用 `context.WithoutCancel(ctx)`（30s 超时）`client.RemoveAll` + SFTP `0600` `config.json` + 逐个经 SSH stdin 运行 `docker --config <dir> login` + 在 `serviceDir` 运行 `docker --config <dir> compose ...`。
     - 严禁明文密码出现在命令行参数、`display` 字符串、部署日志或错误包装中。
  3. 在 `deploymentdto.DeployOptionsJSON` 新增非敏感冻结结构 `RegistryAuthTargets`（`registry_id`, `registry_name`, `host`, `credential_id`, `credential_revision`）。
  4. 在 `deploymentsvc` 受理期（`deployService`、`restartApplication`，同步覆盖网关）：收集 `EffectiveServicePlan` 中所有非空 `ArtifactRegistryId`，校验仓库存在、拉取凭据有效、检测同规范化 `host` 绑定不同 `credential_id` 冲突并 Fail-Fast，冻结写入 `options_json`（`PullCredentialId == nil` 的无鉴权仓库跳过登录）。
  5. 在 `ExecutionService.executeUp` 解密冻结的 `RegistryAuthTargets` 并注入 `DeploySettings.RegistryCredentials`；补齐 `bootstrap/http.go` 与 `bootstrap/worker.go` 装配。
  6. 补充轻量单元测试覆盖：`dockerauth`、`command.go`（单/多仓库、无凭据公开仓库、缺失凭据、同 host 不同凭据冲突）、`deployment_execution.go`（解密传递、缺失凭据报错、无凭据跳过）、`localrunner` / `sshrunner`（隔离目录创建/登录 stdin/compose `--config`/成功与失败清理）。
  7. 运行 `go test -count=1 ./cmd/... ./internal/...` 与 `./bin/golangci-lint run ./cmd/... ./internal/... ./sql`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`（基线 `c4e0f481` + 已合流 `T01`）
- 实际变更与偏差：
  - 新增 `internal/infrastructure/runner/dockerauth/`（`dockerauth.go`、`dockerauth_test.go`）：提供 `Credential`、`FileStoreConfig(hosts ...string)`（规范化去重、无 `credsStore`）、`LoginAll`（排序去重、非敏感日志、stdin 传密、冲突拒止、脱敏）、`RedactSecrets` 与 `RedactingWriter`。重构 `internal/infrastructure/runner/pipeline/docker.go` 与 `internal/infrastructure/runner/ssh/pipeline.go` 复用 `dockerauth.FileStoreConfig`。
  - 扩展 `internal/application/deployment/port/{lifecycle,port}.go` 与 `dto/deployment.go`：新增 `RegistryCredential`、`DeploySettings.RegistryCredentials`、`ArtifactRegistryReader`、`RegistryCredentialReader`、`RegistryAuthTarget` 与 `DeployOptionsJSON.RegistryAuthTargets`；在 `deploymentport.Runtime` 与 `dockerrunner.LifecycleRunner` 增加 `RunWithDockerAuth`。
  - 实现 `dockerrunner.Lifecycle.Deploy`（有凭据走 `RunWithDockerAuth`，否则走 `Run`）、`targetrunner.Runtime.RunWithDockerAuth`、`localrunner.Runtime.RunWithDockerAuth`（`os.MkdirTemp("pomelo-orbit-docker-config-*")` + `0600 config.json` + `defer os.RemoveAll` + stdin login + `--config <dir>` + `RedactingWriter` 脱敏）、`sshrunner.Runtime.RunWithDockerAuth`（Linux/Windows 工作根 `.orbit-docker-config-<ulid>`、Linux `0700`、SFTP `0600 config.json`、`defer` 使用 `context.WithoutCancel(ctx)` 30s 超时 `RemoveAll`、SSH stdin login、`--config <dir>`、`RedactingWriter` 脱敏）。
  - 新增 `internal/application/deployment/usecase/registry_auth.go` 并接入 `command.go`（`deployService` / `restartApplication`，覆盖网关）、`service.go`（`WithRegistryAuth(registries, credentials, secretKey)`）、`execution_service.go`（`WithRegistryAuth(credentials, secretKey)`）、`deployment_execution.go`（`renderAndDeployWithOptions` 前置解密凭据并在缺失/损坏时在 `StageWorkspace` 之前失败）；同步更新 `internal/bootstrap/{http,worker}.go` 装配。
  - **边界说明（最小编译适配）**：因 `deploymentport.Runtime` 新增 `RunWithDockerAuth`，在 `internal/infrastructure/external/traefik/route_test.go` 的 `routeRuntimeFake` 补充了 3 行空实现；未改动 `web/**`、`sql/**`、`proto/**`、`docs/README.md`。
  - **加固项**：受理期 `WithRegistryAuth` 额外注入 `cfg.Jwt.SecretKey`，在冻结非敏感 `RegistryAuthTargets` 前立即解密并校验 `username:token` 格式，避免损坏凭据绕过受理期 Fail-Fast；`options_json` 仅保存非敏感元数据。
- 检查结果：
  - `./bin/golangci-lint fmt ./cmd/... ./internal/... ./sql && ./bin/golangci-lint run ./cmd/... ./internal/... ./sql`：`0 issues`（退出码 `0`）
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：全部通过（退出码 `0`，耗时 `2m32s`），含新增 `dockerauth_test.go`、`lifecycle_test.go`、`local/runtime_auth_test.go`、`ssh/runtime_auth_test.go`、`deployment/usecase/registry_auth_test.go`。
  - `git diff --check`（变更文件）：通过（退出码 `0`）。
- 风险与阻塞：无
