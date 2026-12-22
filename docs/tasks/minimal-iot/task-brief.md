# 任务书：最小可用 IoT 系统（完整 CRUD + 产品物模型 1:1）

> 派活方：用户 ｜ 执行方：主线 AI（本会话） ｜ 分支与工作区：`main` / `D:/code/go-ai-baseline` ｜ 日期：2026-12-22
> 当前状态：2026-12-22 已完成并验证

## 1. 开工必读

- 根 `AGENTS.md`、`SOUL.md`、`ai/README.md`；按关键词检索 `ai/knowledge/INDEX.md`；改子目录前读 `backend/AGENTS.md`、`frontend/AGENTS.md`。
- 本任务专属资料：`docs/tasks/minimal-iot/plan.md`、`docs/adr/0002-*.md`、`0003-*.md`、`0005-*.md`、`ai/knowledge/{http-api,iot-data-model,thing-model,frontend}.md`

## 2. 背景与已定决策

- 起点（`ac7b450`）：产品只读、设备不可编辑/删除、`history.mode` 未区分 1/2、无历史查询；物模型按内置 `modelId` 多对一共享，页面无物模型查看入口。
- 已定决策：产品与物模型**一对一**（创建时从模板复制快照存 `iot_thing_model`，`modelId = 产品编码`）；数据管理页面 CRUD 完整；被引用删除返回 409 `conflict`，成功 204；`lifecycle_state` 1 启用 / 2 停用；历史查询默认 100、最大 1000；表格操作列统一 `.row-actions` 并有扫描脚本。

## 3. 要做的事（R#）

| R# | 做什么 | 为什么 |
|---|---|---|
| R1 | `thingmodel`：模板摘要、`ExportModel`/`LoadSnapshot` 快照、`ModelDetail` 展开、历史模式常量 | 支撑产品自有物模型与物模型查看页 |
| R2 | 迁移 `V20261222_01__product_thing_model.sql` + `PostgresStore` 产品/物模型/设备 CRUD 与历史查询、策略写入 | 真实持久化与数据完整性 |
| R3 | `iot.Service`：产品创建（模板复制）、编辑/删除、设备编辑/删除、历史策略 0/1/2、`model_not_found` | 业务规则与错误码 |
| R4 | HTTP 路由与处理器：模板、产品 CRUD 与物模型、设备 CRUD、历史 | 对外接口 |
| R5 | 前端：api 封装、产品页、设备页、设备详情页、物模型页、统一 `.row-actions` 样式 | 页面完整可用 |
| R6 | 规范与扫描：CRUD 规范/评审项/术语、`.row-actions` 规范与 `check-frontend-rules.py`、CI 接入 | 防止后续开发再犯同类问题 |
| R7 | 测试：`thingmodel`/`iot`/`httpapi` 单测、真实 PG 集成测试、`scripts/smoke.sh` 12 步 | 验证行为并防回归 |
| R8 | 文档：知识卡、INDEX、术语表、ADR 0002/0005、README、AGENTS/frontend AGENTS、自检说明 | 单一权威同步 |
| R9 | 端到端自测与任务记录：起 PG/后端/前端、接口冒烟、页面验证、台账与报告、工作日志 | 交付证据 |

## 4. 影响面清单

| 受影响资源 / 调用方 | 谁在用 | 已有测试保护 | 需补保护性测试？ |
|---|---|---|---|
| `iot.Store` 接口 | `store_pg.go`、`service_test.go:fakeStore`、`handlers_test.go:memStore` | 三处编译期约束与既有用例 | 否（同步扩展三处实现） |
| `thingmodel.Registry` | `iot.Service`、`thingmodel_test.go` | `thingmodel_test.go` | 是，新增快照与详情用例 |
| 前端 `style.css` 表格样式 | 四个页面 | `check-frontend-rules.py` | 是，规则扫描先红后绿 |
| `scripts/smoke.sh`、`README.md` | CI、使用者 | CI 冒烟步骤 | 重写为新流程 |
| 路由与知识卡/ADR | `httpapi`、文档读者 | `handlers_test.go`、`check-ai-assets.py` | 是 |

## 5. 边界与授权

- 可改范围：`backend/internal/{thingmodel,iot,httpapi,migrate/sql}`、`frontend/src`、`frontend/AGENTS.md`、`scripts/{smoke.sh,check-frontend-rules.py}`、`ai/{conventions,review,glossary}.md`、`ai/knowledge/`、`docs/adr/`、`docs/migrations.md`、`docs/tasks/minimal-iot/`、`README.md`、`AGENTS.md`、`.github/workflows/ci.yml`、`backend/**/*_test.go`。
- 不可改：`V1__init.sql`（已发布）、`deploy/`、技能正文与指针、无关文件。
- 需先确认的操作：无（仅本地临时 PG 与本地服务）。
- 分支 / 提交权限：在 `main` 上按文件精确提交。
- 迁移版本号：`V20261222_01`（已取号登记）。

## 6. 验收（V#，真实动作）

| V# | 命令 / 操作 | 期望结果 |
|---|---|---|
| V1 | `cd backend && gofmt -l . && go vet ./... && go test ./...` | 全绿 |
| V2 | `TEST_DATABASE_URL=... go test -p 1 -count=1 ./...` | 集成测试通过 |
| V3 | 重建 `app` → `go run ./cmd/migrate` → 启动 `server` → `BASE_URL=http://localhost:8080 bash scripts/smoke.sh` | 12 步通过，输出 `smoke OK` |
| V4 | 浏览器打开 `/products`、`/thing-models?product=<id>`、`/devices`、`/devices/<id>` | 页面渲染、下拉无重复、操作列有间距 |
| V5 | `cd frontend && npm run lint && npm run build`；`python scripts/check-ai-assets.py`；`python scripts/sync_skill_pointers.py`；`python scripts/check-frontend-rules.py` | 均通过 |

## 7. 交付物

- 代码与文档改动、`docs/tasks/minimal-iot/task-ledger.md`（原地更新状态）、`docs/tasks/minimal-iot/REPORT.md`、工作日志 `temp/logs/2026-12-22/<AI工具名>.md`。

## 8. 变更记录

| 日期 | 变更 | 原因 |
|---|---|---|
| 2026-12-22 | 初始版本 | 用户指示做成最小可用 IoT 系统并自测 |
| 2026-12-22 | 扩展：数据管理 CRUD 完整规范、产品与物模型 1:1 快照、操作列 `.row-actions` 与扫描脚本 | 用户追加需求 |
