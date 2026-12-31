# 数据库迁移

实现：`backend/internal/migrate/migrate.go`（纯 Go，不引 Flyway/JVM），语义对齐 Flyway 常用约束，决策见 `docs/adr/0004-自研迁移器对齐Flyway语义并独立执行.md`。

## 执行方式

- 两套独立迁移：业务库 `sql/`（`RunBusiness` / `VerifyBusiness`）与时序库 `timeseries/`（`RunTimeseries` / `VerifyTimeseries`），各自有自己的 `schema_migrations`、乱序校验与拒绝覆盖已有表检查；时间顺序是先业务后时序。
- `cmd/migrate` 独立执行两库迁移并输出 `businessApplied` / `timeseriesApplied`；`cmd/server` 启动**不迁移**，只做 `migrate.VerifyBusiness` 与 `migrate.VerifyTimeseries`：版本落后、校验和不符、缺少嵌入脚本都会让启动失败并提示先跑迁移。
- 容器：compose 的 `migrate` 服务（一次性）在 `server` 之前完成；也可 `bash deploy/install.sh migrate`。
- 本地：`cd backend && APP_DATABASE_URL=... APP_TIMESERIES_URL=... go run ./cmd/migrate`。

## 脚本与记录表

- 脚本内嵌在两个目录：业务库 `internal/migrate/sql/`（`//go:embed sql/*.sql`）、时序库 `internal/migrate/timeseries/`（`//go:embed timeseries/*.sql`）。
- 命名：基线 `V1__init.sql`；增量 `V{yyyyMMdd}_{两位序号}__{英文描述}.sql`（如 `V20261221_01__add_device_tag.sql`）。版本按数字段比较：`V1 < V2 < V20261221_01`。两套目录共用全局唯一版本号（`docs/migrations.md` 一张登记表），但各自目录内独立排序校验乱序；`timeseries/` 的 `V20261222_04` 是时序库基线，依赖 TimescaleDB 扩展。
- `schema_migrations(version PK, script, checksum, applied_at)`：`checksum` 是脚本内容的 sha256 hex；每库每个脚本单事务执行并记录（TimescaleDB 2.32.3 的扩展/超表/压缩与保留策略 DDL 实测可在单事务内提交）。

## 校验规则（`plan()`）

- 已应用版本在嵌入脚本里缺失 → 报错。
- 同一版本脚本名变了 → 报错（已发布脚本不能改名）。
- checksum 与记录不符 → 报错（已发布脚本不能改）。
- 待执行脚本版本小于已应用最大版本 → 报错（禁止乱序，对应 outOfOrder=false）。
- 库里已有表却没有 `schema_migrations` → 拒绝执行（不自动 baseline，避免把手工建表的库当空库）。

## 并行开发与取号

- 多人、多分支、多 worktree、一个人同时开多个 AI 会话，都算并行：同一天很容易取到同一个 `V{yyyyMMdd}_{两位序号}`。用 `scripts/migration_number.py` 防撞：
  - `next --task <任务>`：扫描当前仓库两套迁移目录（`sql/`、`timeseries/`）、所有 worktree、所有分支/标签里的 `V*.sql` 和登记表，取当日最大序号 +1，并在 `docs/migrations.md` 登记「已登记」；
  - `set <V...> --status 已建脚本|已合入|已取消|已改号`：状态流转，行不删（出现过的号不复用）；
  - `check <V...>`：合入前检查，号必须大于登记表已合入最大版本，以及在目标脚本所在迁移目录（业务或时序）中已有的最大版本，否则退出码 2；两库版本号只需全局唯一，互不比较大小；
  - `renumber <V...> --task <任务>`：改大版本号，同步改脚本文件名，旧号标「已改号」。
- 数据库里已执行的最大版本不需要脚本连库：`cmd/migrate` 的乱序校验会在执行时报错。
- 登记表 `docs/migrations.md` 入库；`scripts/check-ai-assets.py` 会校验两个目录的脚本命名、版本号全局唯一，且每个 `V*.sql` 都在表里、状态为「已建脚本 / 已合入」。

## 新增一条迁移

1. 先取号：`python scripts/migration_number.py next --task <任务>`。
2. 按库在 `sql/`（业务表）或 `timeseries/`（时序超表）新建 `V{取到的号}__描述.sql`；**不改旧文件**；建好后 `set <V...> --status 已建脚本`。
3. 脚本只做该迁移需要的变更；种子数据只 `INSERT ... ON CONFLICT DO NOTHING`，不对已有行 UPDATE/DELETE。
4. 已发布且需升级的库做破坏性变更（删列、改类型、收紧约束）分两步：先发兼容版本，再发清理脚本。
5. 跑 `go test ./internal/migrate/`（命名/排序/校验逻辑）；有 PG 时设 `TEST_DATABASE_URL`（业务）与 `TEST_TIMESERIES_URL`（TimescaleDB 时序，需要时）跑集成测试或用 `go run ./cmd/migrate` 验证真实执行。
6. 合入前 `python scripts/migration_number.py check <V...>`，不通过就 `renumber` 改大；合入后 `set <V...> --status 已合入`。
7. 不写 down 脚本；回滚靠恢复备份。

## 测试

- `internal/migrate/migrate_test.go`：版本解析、排序、`plan()` 的校验/乱序/缺脚本等纯逻辑。
- `internal/migrate/integration_test.go`、`internal/iot/store_pg_integration_test.go`：业务库侧设 `TEST_DATABASE_URL`、时序库侧设 `TEST_TIMESERIES_URL` 才跑（会清空两个库的 `public` schema，只指向专用测试库；`iot` 集成测试两者都需要），CI 用 postgres 与 timescaledb 两个 service 执行。

## 空库首装和中断恢复

首装依次应用 4 份业务脚本、2 份时序脚本。业务已成功而第二库失败时，先检查时序库扩展、已有对象和迁移表。启动校验将拒绝未完成的版本。排除实际阻因后重跑迁移，业务已完成时只补时序脚本。实库验证见 `TestIntegrationTwoDatabaseMigrationRecovery`。只在专用测试库构造占表场景。

TimescaleDB 2.32.3 已启用列存的超表直接增加无缺省的必填列会遇到 `0A000`。本基线在[时序迁移](../../backend/internal/migrate/timeseries/V20261231_02__tenant_history.sql)对空表先移除压缩策略并关闭压缩，补列和趋势索引后按新分段键重建策略。该脚本按空库设计。
