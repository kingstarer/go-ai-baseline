# 交付报告：两库基线与遥测裁剪项恢复

> 方案 / 任务书：`docs/tasks/two-database-baseline/plan.md`、`task-brief.md` ｜ 日期：2026-12-22 ｜ 分支：`main`（按主题提交）

## 结论（一句话）

已把遥测历史拆回独立 TimescaleDB 时序库：业务库只留产品/物模型/设备/最新值，时序库建按天分块、7 天压缩、180 天保留的超表；历史在业务事务提交后异步写入（失败重试一次、熔断与限流日志，不阻断上报）；历史查询必填时间范围并按 `raw/5m/1h/1d` 降采样且时间条件写 SQL 字面量供裁块；值映射改回 `enum/date → long_val`、`struct/array → json_val`、`text → str_val` 并补齐 `specs` 校验。单测、真实 PG 18.7 + TimescaleDB 2.32.3 迁移与集成测试、15 步冒烟、前端 lint/build 与三个仓库自检全部通过。

## V# 验收结果

| V# | 结果 | 证据 |
|---|---|---|
| V1 | 通过 | `cd backend && gofmt -l .` 无输出；`go vet ./...` 通过；`go test ./...` 四包 ok（`httpapi`、`iot`、`migrate`、`thingmodel`，无测试连接串时集成测试自动 skip） |
| V2 | 通过 | 本机 PG 18.7 + TimescaleDB 2.32.3：重建本地示例库 `app`/`app_timeseries` 后执行 `go run ./cmd/migrate` 输出 `{"businessApplied":3,"timeseriesApplied":1}`；再次执行输出 `{"businessApplied":0,"timeseriesApplied":0}`；查询 `schema_migrations` 业务 3 条（`V1`/`V20261222_01`/`V20261222_02`）、时序 1 条；`pg_extension` timescaledb `2.32.3`；`timescaledb_information.hypertables` 1、`dimensions` 列 `observed_at`、策略 `policy_compression,policy_retention`、索引 `idx_iot_telemetry_history_trend` 1，业务表仅 `iot_device`/`iot_product`/`iot_telemetry_latest`/`iot_thing_model`（`V1` 直接建最终结构，无历史表、`str_val VARCHAR(1024)`） |
| V3 | 通过 | `TEST_DATABASE_URL='postgres://postgres@127.0.0.1:55432/app_test?sslmode=disable' TEST_TIMESERIES_URL='postgres://postgres@127.0.0.1:55432/app_timeseries_test?sslmode=disable' go test -p 1 -count=1 ./...` 四包 ok（含时序基线扩展/超表/策略、异步历史写入与 mode2 节流、raw 1000 点上限、5m 聚合 avg/min/max、EXPLAIN 计划只引用 1 个 chunk 的裁块断言、删除设备后历史保留、值校验单测） |
| V4 | 通过 | 用新迁移初始化的 `app`/`app_timeseries` 启动 `cmd/server`（`:18080`），`BASE_URL=http://localhost:18080 bash scripts/smoke.sh`（Git Bash）15 步全过：`smoke assertions OK: ...`、`smoke OK: full CRUD + thing model contract + multi-instance addressing + telemetry history passed`（含历史轮询等待、raw 与 5m 降采样断言）；服务日志无错误 |
| V5 | 通过 | `cd frontend && npm run lint` 0 错误、`npm run build` 成功；`check-ai-assets.py` 全项通过（知识卡 7 张、ADR 7 篇、迁移 4 个：业务 3 + 时序 1）；`sync_skill_pointers.py` 一致；`check-frontend-rules.py` 通过；`bash -n scripts/smoke.sh deploy/install.sh` 通过；compose YAML 可解析 |
| V6 | 通过 | `python scripts/migration_number.py check V20261222_04` 通过（两库各自目录内排序、版本号全局唯一；`V20261222_03` 已取消，不发布删除迁移） |

## 未决事项与合并注意

- **新基线无旧表删除迁移**：业务库 `V1__init.sql` 直接定义最终表结构（不建历史表、`str_val VARCHAR(1024)`）；原 `V20261222_03` 已取消，不发布 `DROP TABLE`。新 clone 空库执行 `cmd/migrate` 即得到最终两库结构。
- **时序写入是尽力而为**：队列满、时序库不可用或连续失败熔断期间历史会丢失并只记限流错误日志，上报仍成功；`history.mode=2` 的上次写入时间在各实例进程内缓存（单实例基线，重启最多多写一行）。
- **部署文件未在容器实跑**：本机未安装 Docker，`deploy/docker-compose.yml`（TimescaleDB 2.32.3-pg18、`app_timeseries` 初始化脚本）只做了 YAML/文本与脚本语法核对，镜像构建与容器启动需在有 Docker 的机器或 CI 上确认。
- **`-race` 未在本机执行**：Windows 本机 Go 报 `go: -race requires cgo`；普通集成测试全过，CI 工作流配置了 `go test -race -p 1 ./...`（Linux 环境执行，本地未验）。
- **浏览器人工/Playwright 未重跑**：前端改动通过 `eslint`、`vue-tsc --noEmit`、`vite build`，并与后端接口契约用冒烟脚本验证；页面交互未做浏览器截图验证（本机无 Playwright MCP 会话）。
- **仓库无 git remote**：CI 不会自动触发，工作流命令已在本地逐项执行（除上述未验项）。
- **范围边界**：未做 `iot_device_history.snapshot`、`tenant_id`/审计/`source`/`reporter`/`received_at`、属性/服务/事件运行时（按用户已确认范围裁剪）。

## 改动清单

| 文件 / 目录 | 改动摘要 |
|---|---|
| `backend/internal/config/config.go` | 新增 `TimeseriesURL`（`APP_TIMESERIES_URL`，默认本地 `app_timeseries`） |
| `backend/internal/migrate/` | 双嵌入目录（`sql/`、`timeseries/`）；`RunBusiness`/`VerifyBusiness`、`RunTimeseries`/`VerifyTimeseries`；集成测试覆盖两库迁移、超表/策略、业务库最终表结构与 `str_val(1024)` |
| `backend/internal/migrate/sql/V1__init.sql` | 直接定义业务库最终结构：不建历史表、`iot_telemetry_latest.str_val` 为 `VARCHAR(1024)` |
| `backend/internal/migrate/integration_test.go` | 两库迁移集成测试：业务 `applied=3`/表 4/无历史表/`str_val=1024`、时序 `applied=1`/扩展/超表/时间维/策略/趋势索引/校验和 tamper |
| `backend/internal/migrate/timeseries/V20261222_04__timeseries_baseline.sql` | TimescaleDB 扩展、序列、超表（按天）、趋势索引、压缩（7 天）、保留（180 天） |
| `backend/cmd/{migrate,server}/main.go` | 连接两库、先业务后时序迁移、双侧校验；server 退出调用 `svc.Close()` 排空历史队列 |
| `backend/internal/iot/{store.go,store_pg.go,types.go,service.go,history.go,timeseries_pg.go}` | 拆 `BusinessStore`/`TimeseriesStore`；`SaveSamples` 事务内 upsert + 候选行；提交后异步历史写入（有界队列/重试一次/熔断/限流日志/mode2 缓存）；新历史查询契约与自动粒度；`buildSample` 新列映射与校验；`TimeseriesPG` 批量写入、raw 字面量 `LIMIT 1001`、`time_bucket` 聚合；删除语义注释同步 |
| `backend/internal/thingmodel/{validate.go,validate_test.go}` | `ValidateTelemetryValue`（整数范围/枚举命中/文本长度 1024/有限数/struct/array item 校验）与单测 |
| `backend/internal/iot/{service_test.go,store_pg_integration_test.go}` | fake 拆分；值映射/校验、mode2 节流、写入失败重试、历史查询参数错误；真实 PG/TimescaleDB 集成（聚合、点数超限、裁块、删除后历史保留） |
| `backend/internal/httpapi/{handlers.go,handlers_test.go}` | 历史查询必填参数与响应契约；测试用 `memTimeseries` 适配 |
| `backend/internal/iot/service_test.go`、`backend/internal/httpapi/handlers_test.go` | 适配新 Service 签名、新历史契约与异步 Flush |
| `frontend/src/api/iot.ts`、`frontend/src/views/DeviceDetailView.vue` | 新历史请求/响应类型；时间范围、粒度、查询按钮与按 `interval` 展示；模拟上报 `enum/date` 整数、`struct/array` JSON、非有限数拒绝；删除确认文案更新 |
| `scripts/smoke.sh` | 历史查询适配必填范围（轮询等待异步写入）、5m 降采样断言、异常实例查询带时间范围 |
| `scripts/migration_number.py`、`scripts/check-ai-assets.py` | 扫描两套迁移目录、版本号全局唯一、`check` 按目标所在目录比较大小；自检校验两目录脚本与登记状态 |
| `deploy/docker-compose.yml`、`deploy/.env.example`、`deploy/db-init/01-create-timeseries-db.sql` | `timescale/timescaledb:2.32.3-pg18`、自动创建 `app_timeseries` 库、两连接串注入 migrate/server |
| `.github/workflows/ci.yml` | 新增 timescaledb service、`APP_TIMESERIES_URL`/`TEST_TIMESERIES_URL`、`go test -race -p 1 ./...` |
| `docs/adr/0007-双库遥测架构与异步历史写入.md`、`docs/adr/README.md`、`docs/adr/0003`、`0004`、`0006` | 新增两库遥测 ADR，同步旧 ADR 中历史表位置/写入时机/查询契约/函数名/实例收缩边界 |
| `README.md`、`AGENTS.md`、`AGENTS.local.example.md`、`backend/AGENTS.md`、`frontend/AGENTS.md`、`ai/knowledge/*.md`、`ai/{conventions,glossary,workflow,review}.md` | 两库、环境变量、迁移双目录、历史契约、值校验、部署/CI/前端约定同步；INDEX 更新 |
| `docs/migrations.md` | `V20261222_04` 已合入；`V20261222_03` 标记为已取消（不发布删除迁移） |
| `docs/tasks/two-database-baseline/{plan,task-brief,task-ledger,REPORT}.md` | 方案状态、任务书/台账与交付报告 |

## 测试执行记录

- `cd backend && gofmt -l . && go vet ./... && go test ./...`：通过（集成测试因未设测试库 skip）。
- `TEST_DATABASE_URL='postgres://postgres@127.0.0.1:55432/app_test?sslmode=disable' TEST_TIMESERIES_URL='postgres://postgres@127.0.0.1:55432/app_timeseries_test?sslmode=disable' go test -p 1 -count=1 ./...`：四包 ok（`httpapi`、`iot`、`migrate`、`thingmodel`）。
- 重建本地 `app` / `app_timeseries`（空库）→ `go run ./cmd/migrate`：`businessApplied=3`、`timeseriesApplied=1`，二次均为 0；查询扩展版本 `2.32.3`、超表 1、时间维 `observed_at`、策略 `policy_compression,policy_retention`、趋势索引 1；业务表 4 张、无 `iot_telemetry_history`。
- 启动 `cmd/server`（`APP_HTTP_ADDR=:18080`）→ `BASE_URL=http://localhost:18080 bash scripts/smoke.sh`：15 步全过，输出 `smoke OK: full CRUD + thing model contract + multi-instance addressing + telemetry history passed`。
- `cd frontend && npm run lint && npm run build`：通过。
- `python scripts/check-ai-assets.py`、`sync_skill_pointers.py`、`check-frontend-rules.py`、`migration_number.py check V20261222_04`：全部通过。
- `python -c "import yaml; yaml.safe_load(...)"`：compose YAML 解析通过。
- 未执行：`go test -race`（本机无 cgo，报 `-race requires cgo`）、Docker 构建与启动（本机无 Docker）、浏览器交互测试（本机无 Playwright 会话）。

## 待主线合入后登记

- 任务台账状态：T1–T6 ✅ 已完成并验证。
- 需更新的共享文档 / 索引 / ADR：已同步 `docs/adr/README.md`（ADR-0007）、`ai/knowledge/INDEX.md`、`README.md`、各 `AGENTS.md` 与知识卡。
- 新知识卡路径：无新增卡（更新既有 7 张知识卡，两库与时序结论并入 `ai/knowledge/iot-data-model.md` 与 `db-migrations.md`）。
- 工作日志是否已追加：是（`temp/logs/2026-12-22/OpenCode.md`，不入库）。
