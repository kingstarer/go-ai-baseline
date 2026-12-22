# 方案：两库基线与遥测裁剪项恢复

> 状态：已完成并验证 ｜ 日期：2026-12-22 ｜ 关联：ADR-0007（新增）

## 0. 一句话结论

把业务库与 TimescaleDB 时序库拆回两个库：业务库只留产品/设备/最新值，时序库建遥测历史超表（按天分块、7 天压缩、180 天保留）；历史在业务事务提交后异步写入、失败只记日志；历史查询必须带时间范围并按 `raw/5m/1h/1d` 降采样；值映射与校验按物模型 `specs` 补齐。

## 1. 目标与范围

- 目标：恢复裁剪清单第 1–8 项（两库、时序基线、独立迁移、跨库不 JOIN、时间范围与降采样、提交后异步写历史、删除语义、值列映射与校验）。
- 做：配置 `APP_TIMESERIES_URL`；迁移器拆业务/时序两套嵌入目录；业务库 `V1` 直接定义最终表结构（不建历史表、`str_val VARCHAR(1024)`）；时序迁移 V20261222_04 建扩展/超表/压缩/保留；Store 拆 `BusinessStore` 与 `TimeseriesStore`；历史查询新契约（`from/to/interval`、`raw/5m/1h/1d`、31 天跨度、1000 点、raw 1 天）；`enum/date→long_val`、`struct/array→json_val`、`text→str_val` 及 `specs` 校验；前端历史查询、部署/CI/冒烟、ADR/知识卡同步。
- 本轮不做（用户已确认）：`iot_device_history.snapshot` 快照表（归裁剪项 10 后续决定）；`tenant_id`/审计列/`source`/`reporter`/`received_at`（归裁剪项 9 后续决定）；属性/服务/事件运行时；降采样以外的聚合接口扩展。
- 依赖的既有能力 / 已接受 ADR：ADR-0003（分列存储与最新值 upsert）、ADR-0004（迁移器语义）、ADR-0006（多实例寻址）。
- 与 ADR 的核对：ADR-0003 的“历史普通表、单事务写历史、查询无聚合”三条由新增 ADR-0007 修订；其余（分列、最新值 upsert、history.mode 0/1/2）继续遵守。ADR-0004 的语义两侧共用，迁移仍是各自库的独立 `schema_migrations`。

## 2. 现状与影响面

- 现状（核对到 `main` `68399fe`）：单库 `app`，`SaveSamples` 单事务写最新值+历史，`ListHistoryTelemetry` 时间可选且动态绑定参数，`buildSample` 只校验基础类型；`migrate.go` 单目录 `//go:embed sql/*.sql`。
- 会碰到的共享资源与调用方（grep 证据）：
  - `backend/internal/config`、`internal/db`、`cmd/migrate`、`cmd/server`：新增第二连接与两侧校验。
  - `internal/migrate`（含 `sql/`、`integration_test.go`）、`scripts/migration_number.py`、`scripts/check-ai-assets.py`、`docs/migrations.md`：第二个嵌入目录 `timeseries/`。
  - `internal/iot/{store.go,store_pg.go,service.go,types.go}`：`Store` 接口、`ReportTelemetry`、`HistoryTelemetry`、`buildSample`。
  - `internal/httpapi/handlers.go` 与 `handlers_test.go`：历史查询参数与响应体。
  - `frontend/src/api/iot.ts`、`src/views/DeviceDetailView.vue`：历史查询控件与渲染。
  - `deploy/docker-compose.yml`（db 镜像与两个连接串）、`.github/workflows/ci.yml`（TimescaleDB service）、`scripts/smoke.sh`（历史断言）。
  - 文档：`README.md`、`backend/AGENTS.md`、`ai/knowledge/{iot-data-model,http-api,build-and-run,deploy,frontend,db-migrations}.md`、`ai/knowledge/INDEX.md`、`docs/adr/`。
- 已有测试保护：`iot/service_test.go`（fakeStore）、`httpapi/handlers_test.go`（memStore）、`migrate/migrate_test.go`、`iot/store_pg_integration_test.go`、`migrate/integration_test.go`；新增时序集成测试与值校验单测。

## 3. 方案

### 3.1 数据与存储

- **业务库**（`APP_DATABASE_URL`，默认 `.../app`）：
  - 基线 `V1__init.sql` 直接定义最终表结构：不创建 `iot_telemetry_history`，`iot_telemetry_latest.str_val` 为 `VARCHAR(1024)`；不发布删除旧表的迁移（新 clone 从空库执行即得到最终结构）。
  - 业务库只含 `iot_product`、`iot_thing_model`、`iot_device`、`iot_telemetry_latest`（加上 `V20261222_01`、`V20261222_02` 增量）；设备删除只删设备与最新值（外键级联仍在最新值上），不再级联历史。
- **时序库**（`APP_TIMESERIES_URL`，默认 `.../app_timeseries`，同实例第二库）：
  - 新嵌入目录 `backend/internal/migrate/timeseries/`，脚本 `V20261222_04__timeseries_baseline.sql`：
    - `CREATE EXTENSION IF NOT EXISTS timescaledb;`
    - `iot_telemetry_history(id BIGINT NOT NULL DEFAULT nextval(...), did BIGINT, module_instance VARCHAR(32), identifier VARCHAR(50), bool_val, long_val, double_val, str_val VARCHAR(1024), json_val JSONB, observed_at TIMESTAMP(6) NOT NULL, create_time TIMESTAMP(6) NOT NULL DEFAULT CURRENT_TIMESTAMP)`，无主键/外键（超表无唯一约束、跨库无外键）。
    - `create_hypertable('iot_telemetry_history','observed_at', chunk_time_interval => INTERVAL '1 day')`；索引 `(did, module_instance, identifier, observed_at DESC)`。
    - 压缩：`segmentby='did, module_instance, identifier'`、`orderby='observed_at DESC'`，`add_compression_policy(..., INTERVAL '7 days')`；保留 `add_retention_policy(..., INTERVAL '180 days')`。
    - 时间列统一存 UTC 墙钟（无时区），应用层写入/查询都按 UTC 格式化；普通表不进时序库。
- **时间字面量**：查询 SQL 不接受时间绑定变量，由服务端把已解析的 `time.Time` 格式化为 `TIMESTAMP 'YYYY-MM-DD HH:MM:SS.ffffff'` 字面量（仅此一处生成，不拼请求原始字符串），枚举粒度常量走白名单；`BETWEEN` 条件让 TimescaleDB 规划期裁块。
- **迁移器**：`//go:embed sql/*.sql`（业务）与 `//go:embed timeseries/*.sql`（时序）两套；`RunBusiness/VerifyBusiness`、`RunTimeseries/VerifyTimeseries`。`cmd/migrate` 先业务后时序并分别输出 `applied`；`cmd/server` 两侧都 `Verify`。两份 `docs/migrations.md` 仍共用一张登记表（版本号全局唯一）。脚本仍在单事务内执行（已实测 TimescaleDB 2.32.3 扩展/超表/策略 DDL 可在事务内提交）。

### 3.2 接口与行为

- **存储拆分**：`BusinessStore`（产品/设备/物模型/最新值 + 历史候选规划）、`TimeseriesStore`（追加历史、查询历史）。`PostgresStore` 实现业务库，`TimeseriesPG` 实现时序库；`iot.Service` 同时持有两者与异步历史写入器，不直接碰 `pgxpool`。
- **上报**：`ReportTelemetry` 校验通过后调 `BusinessStore.SaveSamples` 在业务事务内 upsert 最新值并按 `history.mode` 决定候选行：mode 1 比对本事务锁住的旧最新值（变化才写）；mode 2 用服务层内存缓存的上次成功写入时间（冷启动/重启按写一条，最多多一行；`observed_at` 倒退不写）。事务提交后把候选行投递到有界缓冲队列，由后台 worker 尽力写时序库：最多重试 1 次，仍失败丢弃本批并限流记 `slog.Error`（60 秒窗口汇总），连续失败 3 批熔断 30 秒；写入成功后更新内存缓存。上报接口不因历史失败失败。
- **历史查询**：`GET /api/v1/devices/{id}/telemetry/history?moduleInstance=&identifier=&from=&to=&interval=`：
  - `moduleInstance`、`identifier` 必填；`from`、`to` 必填 RFC3339，`from <= to`，总跨度 ≤ 31 天；否则 400 `invalid_request`。
  - 先在业务库查设备、产品与物模型校验遥测项（未知实例/项 400 `unknown_telemetry`，设备不存在 404）；再按 `did + moduleInstance + identifier + 时间范围` 查时序库；跨库不 JOIN。
  - `interval` 可选：`raw/5m/1h/1d`。不传时自动选最细粒度使聚合点数 ≤ 1000：跨度 ≤ 1 天选 `raw`，否则依次试 `5m/1h/1d`；非数值类型（非 `int32/int64/float/double`）只允许 `raw`。显式传时按同一规则校验并 400：`raw` 跨度 ≤ 1 天且点数 > 1000 拒绝（SQL `LIMIT 1001` 判定），聚合粒度跨度/桶 > 1000 拒绝。`raw` 按 `observed_at, id` 升序返回，聚合按 `time_bucket(..., UTC 原点)` 分组升序，数值列 `avg/min/max`。
  - 响应：`{"moduleInstance","identifier","dataType","unit","interval","points":[{"t":epochMillis,"value"?:...}|{"t":epochMillis,"avg":..,"min":..,"max":..}]}`。
- **删除**：`DELETE /api/v1/devices/{id}` 只删业务库设备与最新值；时序库历史保留到 180 天保留期整块清理（示例不引入快照表）。

### 3.3 前端与交互

- `DeviceDetailView.vue` 历史区改为：遥测项单选（默认第一个有历史的项）、`from`/`to`（`datetime-local`，默认最近 1 小时）、粒度（自动/raw/5m/1h/1d）、查询按钮；表格按响应 `interval` 显示（raw 显示时间/值，聚合显示时间/平均/最小/最大），时间按 `t` 毫秒渲染。模拟上报对 `enum`/`date` 使用整数输入并转数字，`struct/array` 用 JSON 文本。

### 3.4 边界与异常

- 值校验在 `iot.buildSample`（信任边界）：`int32` 范围 `-2147483648..2147483647` 与 `specs.min/max`；`int64/date` 整数与范围；`enum` 整数且必须命中 `specs.ref` 枚举；`float/double` 必须有限数且在 `specs.min/max`；`text` 长度满足 `specs.minLength/maxLength` 且 ≤ 1024 字；`struct` 必须是对象；`array` 必须数组、满足 `minSize` 且 `specs.item` 声明类型逐项校验（含嵌套 array/struct）。整数拒绝小数截断；失败 400 `invalid_value`。
- 查询参数错误统一 400 `invalid_request`（粒度不合法、跨度超限、点数超限、时间解析失败）；未知遥测 400 `unknown_telemetry`；设备不存在 404。

## 4. 取舍、风险与兼容

- 放弃：Redis（用进程内缓存替代上次历史写入时间，单实例基线；多实例时各实例独立节流，重启最多多一行）；雪花 ID（时序行 id 用库内序列，单库内唯一即可，超表不建唯一约束）；历史表迁移旧数据（示例数据，留在业务库删除）。
- 风险与回退：业务库不保留历史表，历史只在时序库保留 180 天；时序库不可用时上报仍成功但历史丢失，靠日志与熔断暴露；重建两库可恢复。
- 是否过度设防：校验只在服务层一处；时间字面量只由服务端已解析时间格式化；异步写入仅一次重试 + 熔断，不叠加多级重试。

## 5. 验证与验收（写成真实动作）

| V# | 动作（入口 / 命令 / 操作） | 期望结果 | 证据 |
|---|---|---|---|
| V1 | `cd backend && gofmt -l . && go vet ./... && go test ./...` | 无输出、通过 | 终端输出 |
| V2 | 本机 PG 18.7 + TimescaleDB 2.32.3 上 `go run ./cmd/migrate`（`app` 与 `app_timeseries`） | 业务 `applied:3`、时序 `applied:1`，二次执行均 0；`extversion=2.32.3`、超表 dims、压缩/保留策略存在 | 终端输出与 `timescaledb_information` 查询 |
| V3 | `TEST_DATABASE_URL=... TEST_TIMESERIES_URL=... go test -p 1 -count=1 ./...` | 业务/时序集成测试全过：超表分块、历史异步写入、策略、降采样、裁块、删除后历史仍在 | 终端输出 |
| V4 | `scripts/smoke.sh` 对起好的服务 | 15 步（含新历史查询契约与降采样参数）全过 | 终端输出 |
| V5 | `cd frontend && npm run lint && npm run build`；`python scripts/check-ai-assets.py && python scripts/sync_skill_pointers.py && python scripts/check-frontend-rules.py` | 全过 | 终端输出 |
| V6 | `python scripts/migration_number.py check V20261222_04` | 通过 | 终端输出 |

## 6. 待确认事项

- 无（用户已确认：完整恢复 raw/5m/1h/1d 与 31 天/1000 点上限；本轮不做 `iot_device_history.snapshot`；按当前模型裁剪列，不带租户/来源/审计字段）。

## 7. 评审记录

- 用户已通过范围问答确认方案边界（2026-12-22）；未指定独立评审方，本轮按主线自审 + 全套命令证据收尾。
