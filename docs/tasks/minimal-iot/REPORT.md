# 交付报告：最小可用 IoT 系统（完整 CRUD + 产品物模型 1:1）

> 方案 / 任务书：`docs/tasks/minimal-iot/plan.md`、`task-brief.md` ｜ 日期：2026-12-22 ｜ 分支：`main`（本轮按主题分提交）

## 结论（一句话）

骨架示例已补成最小可用的 IoT 系统：产品/设备 CRUD 完整、产品与物模型一对一（模板复制为产品物模型快照存入 `iot_thing_model`）、历史遥测按 `history.mode` 写入并可查询；代码规范、规范扫描脚本、单测/真实 PG 集成/12 步冒烟/浏览器页面四页均实测通过。

## V# 验收结果

| V# | 结果 | 证据 |
|---|---|---|
| V1 | 通过 | `gofmt -l .` 无输出、`go vet ./...` 通过、`go test ./...` 四个包 ok |
| V2 | 通过 | `TEST_DATABASE_URL=... go test -p 1 -count=1 ./...`：`httpapi/iot/migrate/thingmodel` 全 ok（含新表、级联删除、历史策略） |
| V3 | 通过 | 重建 `app` → `migrate`（`applied:2`）→ 启动 `server` → `scripts/smoke.sh` 12 步：`smoke OK: full CRUD + thing model + telemetry history passed`（含 409 `conflict`、204、404 `device_not_found`） |
| V4 | 通过 | Playwright 打开 `/products`、`/thing-models?product=2`、`/devices`、`/devices/2`：模板下拉 1 项、行操作 `.row-actions` gap=8px、物模型页展示 `device`/`env_sensor` 模块四类功能与历史策略、设备详情显示最新与历史遥测；截图 `.playwright-mcp/products-page.png`（工作区） |
| V5 | 通过 | `npm run lint` 0 错误、`npm run build` 成功（`dist/` 产出）；`check-ai-assets.py` 全部通过；`sync_skill_pointers.py` 一致；`check-frontend-rules.py` 通过 |

## 未决事项与合并注意

- 未验项：Docker 全栈容器（`deploy/install.sh up`）本轮未实际启动（未改 `deploy/`）；GitHub 远端 CI 未实际跑，本地已执行同名步骤。
- 历史写入并发首次插入同一遥测键可能各写一条历史（行锁只串行化已有行），属已知边界并已写入知识卡。
- 产品物模型快照目前只读查看，不提供在线编辑；模板更新不影响已创建产品（ADR-0005 已记录）。
- 用户此前“不急”的后续：用本基线特化 `D:/Bifrost` 分步提 PR，不在本任务范围。

## 改动清单

| 文件 / 目录 | 改动摘要 |
|---|---|
| `backend/internal/thingmodel/` | 模板摘要、`ExportModel`/`LoadSnapshot`、`ModelDetail`/`ModuleDetail`、`HistoryMode*` 常量与测试 |
| `backend/internal/iot/` | `CreateProduct` 带模板复制、产品/设备 CRUD、`GetProductModel`、`modelCache`、历史策略与历史查询、`model_not_found`/`conflict` 映射与测试 |
| `backend/internal/migrate/sql/V20261222_01__product_thing_model.sql` | 新增 `iot_thing_model` 表（`product_id` 主键外键级联、`model_id` 唯一、`definition` JSONB） |
| `backend/internal/httpapi/` | 路由与处理器：模板列表、产品物模型、产品/设备 PATCH/DELETE、历史；`statusForCode` 补 404；httptest 用例 |
| `frontend/src/` | `iot.ts` 类型与 API；`ProductsView`、`DevicesView`、`DeviceDetailView`、新增 `ThingModelsView`；路由与导航；`style.css` `.row-actions` |
| `scripts/check-frontend-rules.py`、`scripts/smoke.sh` | 操作列容器/样式扫描（先红后绿）；12 步端到端冒烟 |
| `ai/conventions.md`、`ai/review.md`、`ai/glossary.md` | 数据管理 CRUD 完整规范与评审项、操作列容器规范、术语（产品物模型 1:1、操作列容器等） |
| `ai/knowledge/` | `http-api`、`iot-data-model`、`thing-model`、`frontend`、`INDEX`、`build-and-run` 同步新口径 |
| `docs/adr/0002`、`0005`、`docs/adr/README.md` | 模板/快照口径更新；新增 ADR-0005 产品与物模型一对一 |
| `docs/migrations.md`、`README.md`、`AGENTS.md`、`frontend/AGENTS.md`、`.github/workflows/ci.yml` | 迁移登记、接口/表/页面说明、自检命令与 CI 规则扫描 |
| `docs/tasks/minimal-iot/` | 方案、任务书、台账、本报告 |

## 测试执行记录

- `cd backend && test -z "$(gofmt -l .)" && go vet ./... && go test ./...`：通过（`gofmt` 空输出、vet 通过、四包 ok）。
- `TEST_DATABASE_URL='postgres://postgres@127.0.0.1:55432/postgres?sslmode=disable' go test -p 1 -count=1 ./...`：通过（`httpapi 0.471s`、`iot 1.563s`、`migrate 0.908s`、`thingmodel 0.371s`）。
- 重建测试库 `temp/mkdb` → `APP_DATABASE_URL=... go run ./cmd/migrate`：`migrations finished applied:2`。
- `BASE_URL=http://localhost:8080 bash scripts/smoke.sh`：12 步全部通过；脚本退出码为 1 仅因环境清理临时目录被沙箱安全钩子拦截（`SAFE_DELETE_INVALID_PATH`），**所有断言已通过并输出 `smoke OK`**。
- `cd frontend && npm run lint && npm run build`：通过（`built in 1.06s`，产物 `dist/assets/index-*.js 120.35 kB`）。
- `python scripts/check-ai-assets.py`：敏感词、技能、指针、知识卡、链接、迁移命名/登记、ADR 均通过（ADR 5 篇、迁移 2 个、知识卡 7 张）；`sync_skill_pointers.py`：一致；`check-frontend-rules.py`：通过。

## 待主线合入后登记

- 任务台账状态：T1–T11 全部 ✅。
- 需更新的共享文档 / 索引 / ADR：已全部更新（`ai/knowledge/INDEX.md`、`docs/adr/README.md`、`docs/migrations.md`）。
- 新知识卡路径：无新增卡（在既有 4 张卡内更新）。
- 工作日志是否已追加：是（`temp/logs/2026-12-22/WorkBuddy.md`）。
