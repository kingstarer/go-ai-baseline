# backend/：Go 服务端约定

> 先读仓库根 `AGENTS.md`、`SOUL.md`，再读本文件。这里只写 `backend/` 目录内的结构、命令与局部约束。

## 目录与分层

| 路径 | 职责 |
|---|---|
| `cmd/server` | 进程入口：配置、日志、连两库、`migrate.VerifyBusiness` / `VerifyTimeseries`、起 HTTP、优雅退出（`svc.Close` 排空历史队列） |
| `cmd/migrate` | 独立的数据库迁移命令：先业务库后时序库（server 启动不迁移） |
| `internal/config` | 环境变量配置与默认值（`APP_*`，含 `APP_TIMESERIES_URL`） |
| `internal/db` | `pgxpool` 连接与 Ping（5s 超时） |
| `internal/migrate` | 两套内嵌 SQL 迁移执行与校验（业务 `sql/`、时序 `timeseries/`；checksum、禁止乱序、拒绝覆盖已有表） |
| `internal/thingmodel` | 物模型加载与校验，spec `json` 内嵌在 `specs/`；遥测值 `ValidateTelemetryValue` |
| `internal/access` | 标准请求、回执、接入注册表和有状态模拟协议。新增厂家参考 `ai/knowledge/device-access.md` |
| `internal/iot` | 产品/设备/遥测领域模型：`Service`（规则、异步历史写入 `history.go`）+ `BusinessStore`（`store_pg.go`）+ `TimeseriesStore`（`timeseries_pg.go`） |
| `internal/httpapi` | 路由、中间件、JSON 编解码、统一错误体；不写 SQL 和业务规则 |

约束：`httpapi` 只依赖 `iot.Service`；`iot.Service` 依赖 `BusinessStore`、`RuntimeStore`、`AuthStore` 和 `TimeseriesStore` 接口及模型、接入注册表，不直接碰 `pgxpool`；跨库不 JOIN；领域错误用 `iot.Error{Code, Message}`，状态码映射集中在 `handlers.go`。细节见根 `ai/conventions.md`。

## 命令

```bash
cd backend
gofmt -l .          # 应无输出
go vet ./...
go test ./...       # 默认跳过真实 PG 集成测试
go build ./...
go run ./cmd/migrate   # 需 APP_DATABASE_URL 与 APP_TIMESERIES_URL
go run ./cmd/server
```

连接口令可用 `PGPASSWORD` 注入，演示初始化见根 README。真实 PG / TimescaleDB 集成测试（会清空两个库的 `public` schema，只能指向专用测试库）：

```bash
TEST_DATABASE_URL='postgres://postgres@localhost:5432/app_test?sslmode=disable' \
TEST_TIMESERIES_URL='postgres://postgres@localhost:5432/app_timeseries_test?sslmode=disable' \
go test -p 1 ./...
```

## 迁移规则（摘要）

- 已发布脚本不改；文件名 `V{版本}__{英文描述}.sql`，基线 `V1__init.sql`，增量 `V{yyyyMMdd}_{两位序号}__{描述}.sql`。
- 业务库脚本在 `internal/migrate/sql/`，时序库脚本在 `internal/migrate/timeseries/`；两套目录共用全局唯一的版本号与 `docs/migrations.md` 登记表，各自按所在目录排序校验乱序。
- 并行开发 / 多 AI 会话：写方案或建脚本前先 `python scripts/migration_number.py next --task <任务>` 取号（登记到 `docs/migrations.md`），脚本建好 `set <V...> --status 已建脚本`；合入前 `check <V...>`，号不够大就 `renumber` 改大。已有脚本必须已在登记表里（自检脚本会查）。
- 版本按数字段比较；`V1` 是最小版本，新加的日期版本一定比它大。
- 追加脚本后跑 `go test ./internal/migrate/`；有 PG 时用 `go run ./cmd/migrate` 验证真实执行。
- 种子数据只 `INSERT ... ON CONFLICT DO NOTHING`，不 UPDATE/DELETE 已有行。详见 `ai/knowledge/db-migrations.md`。

## 高频知识卡

- 物模型规则 / 新增遥测：`ai/knowledge/thing-model.md`
- 表结构与设备树：`ai/knowledge/iot-data-model.md`
- 接口与错误码：`ai/knowledge/http-api.md`
- 构建运行与测试口径：`ai/knowledge/build-and-run.md`
