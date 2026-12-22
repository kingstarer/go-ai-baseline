# 任务书：two-database-baseline

> 派活方：主线 AI ｜ 执行方：主线 AI ｜ 分支与工作区：`main / D:\code\go-ai-baseline` ｜ 日期：2026-12-22
> 当前状态：已完成并验证（2026-12-22）

## 1. 开工必读

- 根 `AGENTS.md`、`SOUL.md`、`ai/README.md`；`backend/AGENTS.md`、`frontend/AGENTS.md`。
- 本任务专属资料：`docs/tasks/two-database-baseline/plan.md`、`docs/adr/0003-遥测分列存储与最新值upsert.md`、`docs/adr/0004-自研迁移器对齐Flyway语义并独立执行.md`、`ai/knowledge/db-migrations.md`。

## 2. 背景与已定决策

- 现状（`main` `68399fe`）：单库 `app`；`SaveSamples` 单事务写最新值+历史；`ListHistoryTelemetry` 时间可选、动态参数；无 TimescaleDB。
- 已定决策（照做，不重议）：
  - 两库：业务库 `APP_DATABASE_URL` + 时序库 `APP_TIMESERIES_URL`（同实例第二库）；各自迁移目录与 `schema_migrations`；`cmd/migrate` 先业务后时序；`cmd/server` 校验两库。
  - 时序库 V20261222_04：TimescaleDB 扩展、超表（按天）、压缩（7 天，`did, module_instance, identifier` / `observed_at DESC`）、保留（180 天）；普通表不进时序库。
  - 历史写入在业务事务提交后异步执行，失败记日志不阻断上报；跨库不 JOIN。
  - 历史查询 `moduleInstance`+`identifier`+`from`+`to` 必填，`interval` 为 `raw/5m/1h/1d`，自动选最细粒度使点数 ≤1000，总跨度 ≤31 天，raw ≤1 天且 >1000 点 400；非数值仅 raw；时间条件写 SQL 字面量。
  - 设备删除不级联历史；本轮不做 `iot_device_history.snapshot`；不带租户/来源/审计列。
  - 值映射：`enum`/`date`→`long_val`（date 毫秒），`struct`/`array`→`json_val`，`text`→`str_val(varchar(1024))`；补 `int32` 范围、enum 命中枚举、text 长度、float 有限数、array 元素校验。
  - 迁移取号：时序 V20261222_04（已登记 `docs/migrations.md`）；原业务 V20261222_03 删除迁移取消，新基线业务库 `V1` 直接定义最终表结构（不建历史表、`str_val VARCHAR(1024)`）。

## 3. 要做的事（R#）

| R# | 做什么 | 为什么 |
|---|---|---|
| R1 | 配置与迁移器双库化；业务库 `V1` 直接定义最终表结构、时序 V20261222_04 | 恢复两库与独立迁移（裁剪项 1–3） |
| R2 | 拆 `BusinessStore`/`TimeseriesStore`；提交后异步写历史；删除语义；历史查询新契约与降采样 | 裁剪项 4–7 |
| R3 | 值映射与 `specs` 校验 | 裁剪项 8 |
| R4 | 前端历史查询与值输入、冒烟脚本、部署/CI | 契约同步 |
| R5 | ADR-0007、修订 ADR-0003、知识卡/README/backend AGENTS | 文档一致 |
| R6 | 全量验证（单测/集成/TimescaleDB/冒烟/前端/自检）并提交 | 收尾闸门 |

## 4. 影响面清单

| 受影响资源 / 调用方（grep 证据） | 谁在用 | 已有测试保护 | 需补保护性测试？ |
|---|---|---|---|
| `internal/iot` Store 接口与 PG 实现 | `Service`、`cmd/server`、集成测试 | `service_test.go`、`store_pg_integration_test.go` | 是（改写 fake/集成） |
| 历史查询路由与参数 | 前端、`smoke.sh`、`ai/knowledge/http-api.md` | `handlers_test.go`、`smoke.sh` | 是 |
| `internal/migrate` 嵌入目录与 `cmd/migrate`/`cmd/server` | 部署、CI、本地 | `migrate_test.go`、`migrate/integration_test.go` | 是（时序迁移集成） |
| `scripts/migration_number.py`、`check-ai-assets.py` | 迁移取号与自检 | 自检脚本 | 是（扫描两目录） |
| `DeviceDetailView.vue`、`api/iot.ts` | 设备详情页 | 无自动化 | 前端 lint/build + 冒烟人工口径 |

## 5. 边界与授权

- 可改范围：`backend/`、`frontend/`、`deploy/`、`.github/`、`scripts/`、`docs/`、`ai/`、`README.md`、任务记录。
- 不可改文件：已发布迁移 `V1__init.sql`、`V20261222_01`、`V20261222_02`；`temp/` 不入库。
- 需先确认的操作：真实设备/第三方系统写入（本轮无）；删库重建仅用于本地示例库 `app`/`app_timeseries`（已确认推进实施）。
- 分支 / 提交 / 推送权限：在 `main` 精确 `git add` 分主题提交，不推送远端。
- 迁移版本号：业务库沿用 `V1`/`V20261222_01`/`V20261222_02`（`V20261222_03` 已取消）；时序 `V20261222_04`，合入前 `check`。

## 6. 验收（V#，写成真实动作）

| V# | 命令 / 操作 | 期望结果 |
|---|---|---|
| V1 | `cd backend && gofmt -l . && go vet ./... && go test ./...` | 无输出、通过 |
| V2 | 本机 PG 18.7 + TimescaleDB 2.32.3：`go run ./cmd/migrate` 跑 `app` 与 `app_timeseries` | 业务 `applied:3`、时序 `applied:1`，二次 0；扩展/超表/策略存在 |
| V3 | `TEST_DATABASE_URL=... TEST_TIMESERIES_URL=... go test -p 1 -count=1 ./...` | 全过（含异步历史、降采样、裁块、删除后历史保留、值校验） |
| V4 | `BASE_URL=http://localhost:8080 bash scripts/smoke.sh` | 全过 |
| V5 | `cd frontend && npm run lint && npm run build`；三个自检脚本 | 全过 |
| V6 | `python scripts/migration_number.py check V20261222_04` | 通过 |

## 7. 交付物

- 代码 / 配置 / 文档改动 + 更新 `docs/tasks/two-database-baseline/task-ledger.md`
- 交付报告 `docs/tasks/two-database-baseline/REPORT.md`
- 工作日志追加 `temp/logs/2026-12-22/WorkBuddy.md`（或实际 AI 工具名文件）
- 结论同步知识卡并登记 `ai/knowledge/INDEX.md`
