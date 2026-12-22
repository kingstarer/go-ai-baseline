# ADR-0004 自研迁移器对齐 Flyway 语义并独立执行

- 状态：已接受（2026-12-21）

## 背景

Go 单二进制部署不想引入 JVM 与 Flyway 本体；但迁移又不能只是"按名字跑没跑过"——已经踩过的问题包括：脚本被改过没人发现、乱序补脚本跳版本、手工建过表的库被当空库、应用多实例启动时抢跑迁移。

## 决定

- 自研纯 Go 迁移器 `internal/migrate`（约两百行），语义对齐 Flyway 常用约束：
  - 命名 `V{版本}__{英文描述}.sql`，版本按数字段比较（`V1` < `V20261221_01`）；
  - `schema_migrations` 记录 version / script / sha256 checksum / applied_at；
  - 校验已应用脚本未被修改、未被改名、嵌入脚本未缺失（对应 validateOnMigrate）；
  - 禁止乱序：待执行版本小于已应用最大版本时报错（对应 outOfOrder=false）；
  - 不自动 baseline：库里已有表却没有 `schema_migrations` 时拒绝执行；
  - 每个脚本单事务执行并记录。
- **迁移独立执行**：`cmd/migrate` 单独跑；`cmd/server` 启动只做 `migrate.VerifyBusiness` / `VerifyTimeseries`（检查版本最新、校验和一致），不落后才启动。业务库（`sql/`）与时序库（`timeseries/`）各有一套嵌入脚本与 `schema_migrations`，共用全局唯一的版本号与 `docs/migrations.md` 登记表（见 [ADR-0007](0007-双库遥测架构与异步历史写入.md)）。容器化后由 compose 的一次性 `migrate` 服务在 server 之前完成。
- 不提供 down 脚本；回滚 = 恢复数据库备份。

- **并行取号**：`scripts/migration_number.py` + `docs/migrations.md` 登记表。扫描仓库、全部 worktree、全部分支/标签的 `V*.sql` 与登记表，当日最大序号 +1；`check` 在合入前确认号大于已合入/已存在的最大版本，`renumber` 改大并同步改文件名。多人、多分支、多 AI 会话并行时都按此防撞（数据库已执行版本由迁移器乱序校验收底，脚本不连库）。

## 代价与边界

- 不支持 Java 迁移（数据回填只能用 SQL）；暂不支持 Flyway 的占位符、回调钩子。
- 取号与改号需要人工执行脚本并提交登记表（没有集成到 git hook / CI 强制拦截合入顺序）。

## 重新评估条件

需要 Java 侧数据迁移、多人并行提交迁移号冲突频繁、或需要按数据库分支/多库版本管理时。
