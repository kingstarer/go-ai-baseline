# 交付报告：产品自有物模型编辑与标准/自定义标识

> 方案 / 任务书：`docs/tasks/product-thing-model-edit/plan.md`、`task-brief.md` ｜ 日期：2026-12-22 ｜ 分支：`main`（提交见 git log）

## 结论（一句话）

产品在创建时选择内置标准物模型模板后，现可在物模型页编辑自己的物模型快照：改名三语显示名称（标识符不可改、改名仍是标准）、新增模块与四类功能（属性/遥测/服务/事件，标记为自定义）、一键恢复标准模板；标准与自定义用文字徽标 + 蓝/橙颜色按项区分。后端校验/接口、前端表单、单测、真实 PG 集成测试、HTTP 与 Playwright 端到端验证全部通过，无新增数据库迁移。

## V# 验收结果

| V# | 结果 | 证据 |
|---|---|---|
| V1 | 通过 | `cd backend && gofmt -l .` 无输出；`go vet ./...` 通过；`go test ./...` 四包 ok（`httpapi`、`iot`、`migrate`、`thingmodel`） |
| V2 | 通过 | `TEST_DATABASE_URL='postgres://postgres@127.0.0.1:55432/app_test?sslmode=disable' TEST_TIMESERIES_URL='postgres://postgres@127.0.0.1:55432/app_timeseries_test?sslmode=disable' go test -p 1 -count=1 ./...` 四包 ok（新增 `TestIntegrationThingModelEditAndReset`：改名保持 standard、新增模块与遥测 custom、更新 JSONB 持久化、自定义遥测可上报/查历史、恢复模板后回到标准并清除自定义） |
| V3 | 通过 | 新二进制起服务（`:8080`）后 `BASE_URL=http://localhost:8080 bash scripts/smoke.sh` 原 15 步全过：`smoke OK: full CRUD + thing model contract + multi-instance addressing + telemetry history passed`；另跑 `temp/e2e_edit.py` 对旧快照产品 env-demo 验证：初读 origin standard → 改名标准属性仍 standard → 新增模块/属性/遥测/服务/事件为 custom → 自定义遥测上报并查到历史 → 恢复标准模板清除自定义并恢复原名、旧遥测寻址返回 `unknown_telemetry` → 非法 op/缺失产品返回 400/404，全部通过（`E2E thing-model edit OK`） |
| V4 | 通过 | `cd frontend && npm run lint && npm run build` 通过；`temp/ui_check.py` 用 Playwright 打开 `/thing-models?product=...` 验证标准/自定义徽标与颜色、工具栏按钮存在，页面表单新增模块后出现自定义徽标与 `.module-custom` 边框，点击“恢复标准模板”后自定义项消失；截图 `temp/2026-12-22/product-thing-model-edit/thing-models.png` |
| V5 | 通过 | `python scripts/check-ai-assets.py` 全项通过（知识卡 7、ADR 8、迁移 4）；`sync_skill_pointers.py` 一致；`check-frontend-rules.py` 通过；`migration_number.py check V20261222_04` 通过 |

## 未决事项与合并注意

- 现有部署/容器未重新实跑（本机无 Docker）；本轮未改 `deploy/`，后端/前端变更已在本地真实服务与 PG/TimescaleDB 上验证。
- `-race` 本机仍因无 cgo 未执行；CI 工作流已配置 Linux `go test -race -p 1 ./...`。
- 本轮明确不做：编辑 `productParams`/`actionCard`/`fields`/`enums`、删除单个自定义项（只支持恢复标准模板）、属性/服务/事件运行期接口；新增服务/事件只能引用模型已有 `fields`，枚举属性只能引用所属模块已有 `enums`。
- 多实例并发编辑无版本冲突检测（单实例内互斥，最后写入生效），已在 ADR-0008 记录边界。
- 旧快照无 `templateId` 时恢复模板按内置模板内容匹配；编辑旧快照前会自动补齐可匹配的 `templateId`，匹配不到时恢复接口返回 400 `invalid_request`。

## 改动清单

| 文件 / 目录 | 改动摘要 |
|---|---|
| `backend/internal/thingmodel/types.go` | 新增 `OriginStandard`/`OriginCustom` 常量；`Function`/`Definition` 增加 `origin` 字段 |
| `backend/internal/thingmodel/thingmodel.go` | `Snapshot` 增加 `templateId`；`ExportModel` 写入 `templateId` 与模块/功能 `standard` origin；新增 `ParseSnapshot` 严格解析/规范化/校验 origin；`LoadSnapshot` 复用 |
| `backend/internal/thingmodel/loader.go` | 标准 `specs/` 定义禁止携带 `origin` |
| `backend/internal/thingmodel/catalog.go` | `ModuleDetail` 增加 `origin`，`ModelDetail` 直接返回模块/功能 origin |
| `backend/internal/thingmodel/origin_test.go` | 快照 templateId/origin、旧快照默认 standard、自定义 origin 透出、非法 origin/模型 origin 拒绝测试 |
| `backend/internal/iot/store.go`、`store_pg.go` | `BusinessStore.UpdateProductModel` 更新 `iot_thing_model.definition` 与 `updated_at` |
| `backend/internal/iot/model_edit.go` | `ThingModelEditInput`、`EditThingModel`（改名/新增四类功能与模块、校验保存、缓存更新、旧快照 templateId 补齐）、`ResetThingModel`（模板匹配/导出/恢复）、操作应用逻辑 |
| `backend/internal/iot/service.go` | 增加 `modelEditMu`；`ModelDetail` 复用 registry 详情 helper |
| `backend/internal/iot/model_edit_test.go` | 改名保持 standard、新增四类功能/模块 custom、自定义项改名仍 custom、新增遥测可上报、非法操作矩阵、恢复标准模板、无 templateId 旧快照恢复测试 |
| `backend/internal/iot/store_pg_integration_test.go` | 真实 PG 集成：编辑持久化 JSONB、自定义遥测上报/历史、恢复模板后标准项还原与自定义寻址失效 |
| `backend/internal/httpapi/handlers.go`、`router.go` | 新增 `PATCH /api/v1/products/{id}/thing-model`、`POST /api/v1/products/{id}/thing-model/reset`；返回完整 `{"model":...}` |
| `backend/internal/httpapi/handlers_test.go` | 新增编辑/恢复接口端到端 handler 测试（origin、四类功能、改名校验、恢复、错误码） |
| `frontend/src/api/iot.ts` | `origin` 类型、`ThingModelEditInput`、`editProductThingModel`/`resetProductThingModel` |
| `frontend/src/views/ThingModelsView.vue` | 图例与标准/自定义徽标颜色、模块与功能改名表单、新增模块/属性/遥测/服务/事件表单、恢复标准模板按钮 |
| `frontend/src/style.css` | 新增 `.origin-badge`/`.origin-standard`/`.origin-custom`、模块边框、`.edit-panel`、`.text-button` 样式 |
| `docs/adr/0008-产品物模型编辑与标准自定义标识.md`、`docs/adr/README.md`、`docs/adr/0005` | 新增 ADR-0008，登记并标注 ADR-0005 被扩展 |
| `ai/knowledge/{thing-model,http-api,frontend,iot-data-model,INDEX}.md`、`ai/glossary.md`、`README.md`、`frontend/AGENTS.md` | 同步产品物模型编辑、origin、恢复模板、接口、页面与术语 |
| `docs/tasks/product-thing-model-edit/` | 方案、任务书、任务台账、本报告 |

## 测试执行记录

- `cd backend && gofmt -l . && go vet ./... && go test ./...`：通过。
- `TEST_DATABASE_URL=... TEST_TIMESERIES_URL=... go test -p 1 -count=1 ./...`：四包 ok。
- `BASE_URL=http://localhost:8080 bash scripts/smoke.sh`：原 15 步全过。
- `python temp/e2e_edit.py`（旧快照产品改名/新增/上报/恢复/错误校验）：`E2E thing-model edit OK`。
- `python temp/ui_check.py`（Playwright 物模型页标准/自定义徽标、新增模块、恢复模板）：`UI CHECK OK`，截图 `temp/2026-12-22/product-thing-model-edit/thing-models.png`。
- `cd frontend && npm run lint && npm run build`：通过。
- `python scripts/check-ai-assets.py`、`sync_skill_pointers.py`、`check-frontend-rules.py`、`migration_number.py check V20261222_04`：全部通过。
- 未执行：`go test -race`（本机无 cgo；CI 配置），Docker 容器重建（本机无 Docker）。

## 待主线合入后登记

- 任务台账状态：T1–T6 ✅ 已完成并验证。
- 需更新的共享文档 / 索引 / ADR：已完成（ADR-0008、`docs/adr/README.md`、知识卡与 INDEX、README、frontend/AGENTS）。
- 新知识卡路径：无新增卡（更新既有知识卡）。
- 工作日志是否已追加：是（`temp/logs/2026-12-22/OpenCode.md`，不入库）。
