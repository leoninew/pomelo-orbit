# Intent: 20261220-mysql-foreign-key-parity

最后修改时间: 2026-12-20 15:25:00

## 目标
实现 **M12（MySQL 39 条物理外键三方言对齐与删除约束冲突翻译）**，彻底消除 SQLite/Postgres（52 条物理 FK）与 MySQL 迁移态（仅 13 条物理 FK）之间的参照完整性鸿沟，并同步补齐 6 个仓储删除路径的外键冲突错误翻译。

## 问题与动机
1. 早期 MySQL 迁移省略了 39 条物理外键（25 条 `ON DELETE CASCADE`、14 条 `ON DELETE NO ACTION`），导致 MySQL 部署环境在数据库层既无法级联清理从属子表，也无法阻止悬挂父记录删除，与 SQLite/Postgres 行为严重分裂。
2. `sql/schema/mysql.sql` 与实际 MySQL 迁移态存在漂移（如 `user_role.role_id` 仍写为 `ON DELETE CASCADE`，而 SQLite/Postgres 在 `000046` 已收紧为 `NO ACTION`）。
3. 6 个仓储删除方法（`project`/`environment`/`service`/`gateway`/`user`/`route`）尚未切换到 `sqlcommon.TranslateDeleteError`（其中 `user.DeleteUser` 甚至误调 `TranslateWriteError` 将外键冲突映射为 `ErrMissingReference`），当数据库层严格执行外键约束时会泄露 500 而非 409 Conflict。

## 非目标与边界
- 严禁修改历史迁移 `000001`–`000073`；仅新增三方言 `000074_mysql_foreign_key_parity.{up,down}.sql`。
- 不改动任何业务接口协议与前端代码。
- 对 `NO ACTION` 跨领域引用关系，绝不静默删业务行，遇到存量损坏引用必须 fail-fast 中止迁移。
