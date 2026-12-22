# 任务书：产品自有物模型编辑与标准/自定义标识

> 派活方：用户 ｜ 执行方：主线 AI ｜ 分支与工作区：`main / D:\code\go-ai-baseline` ｜ 日期：2026-12-22
> 当前状态：已完成并验证

## 1. 开工必读

- 根 `AGENTS.md`、`SOUL.md`、`ai/README.md`；`backend/AGENTS.md`、`frontend/AGENTS.md`。
- 本任务专属资料：`docs/tasks/product-thing-model-edit/plan.md`、`docs/adr/0005`、`0006`、`0008`、`ai/knowledge/thing-model.md`。

## 2. 背景与已定决策

- 标准物模型继续在 `backend/internal/thingmodel/specs/*.json` 内置定义，创建产品时选模板复制快照。
- 用户确认：改名只改三语显示名称 `name`，`moduleId`/`identifier` 不可改；平台按 `moduleId + identifier` 识别，改名后仍是标准项。
- 用户确认：新增支持模块与四类功能（属性/遥测/服务/事件）；按项标记 `origin`（`standard`/`custom`），新增项为自定义，改名保留原来源，自定义项改名仍自定义。
- 用户确认：结构化表单编辑，并支持“恢复标准模板”；标准物模型保持内置 JSON。
- 本轮不做：编辑 `productParams`/`actionCard`/`fields`/`enums`、删除单个自定义项、属性/服务/事件运行期接口。

## 3. 要做的事（R#）

| R# | 做什么 | 为什么 |
|---|---|---|
| R1 | 快照 `templateId` 与节点 `origin`（导出/解析/旧快照兼容/标准定义禁止 origin） | 显式记录来源与恢复模板依据，不靠数据库内容比对 |
| R2 | 产品物模型编辑与重置服务、Store 更新与缓存失效 | 支持改名/新增/恢复标准模板并持久化到 `iot_thing_model.definition` |
| R3 | HTTP `PATCH /products/{id}/thing-model`、`POST .../reset`，`GET` 返回 `origin` | 对前端提供稳定契约 |
| R4 | 物模型页文字徽标+颜色、改名/新增表单、恢复按钮；类型同步 | 用户可见地编辑与区分标准/自定义 |
| R5 | 单测、PG 集成测试、接口/UI 端到端验证、ADR/知识卡/任务记录 | 收尾验证与文档一致 |

## 4. 影响面清单

| 受影响资源 / 调用方 | 谁在用 | 已有测试保护 | 需补保护性测试？ |
|---|---|---|---|
| `thingmodel.Snapshot` / `Definition` / `Function` 序列化、`ExportModel`/`LoadSnapshot`/`ModelDetail` | 产品创建、模型详情、上报校验 | `thingmodel_test.go`、`service_test.go` | 是（origin/templateId/旧快照） |
| `iot.Service` 模型缓存、地址解析、上报/历史 | 产品与设备详情、前端 | `service_test.go`、PG 集成 | 是（编辑后缓存/上报） |
| `httpapi` 产品物模型路由与错误映射 | 前端、冒烟、外部调用 | `handlers_test.go` | 是（改名/新增/重置/错误） |
| `ThingModelsView.vue`、`api/iot.ts`、`style.css` | 物模型页 | 无自动化 | 是（lint/build + Playwright 交互） |

## 5. 边界与授权

- 可改范围：`backend/`、`frontend/`、`docs/`、`ai/`、`README.md`、任务记录。
- 不改已发布迁移（`V1`、`V20261222_01`、`V20261222_02`、时序 `V20261222_04`）；本任务无新迁移。
- 不推送远端前验证；沿用已配置 `origin` 仓库。
- 不碰 `temp/` 入库内容（日志除外）。

## 6. 验收（V#）

| V# | 命令 / 操作 | 期望结果 |
|---|---|---|
| V1 | `cd backend && gofmt -l . && go vet ./... && go test ./...` | 无输出、四包通过 |
| V2 | `TEST_DATABASE_URL=... TEST_TIMESERIES_URL=... go test -p 1 -count=1 ./...` | 四包通过（含编辑/恢复/自定义遥测 PG 集成测试） |
| V3 | `scripts/smoke.sh` + 产品物模型编辑/恢复 HTTP 端到端脚本 | 原 15 步通过；改名标准保持、新增 custom、自定义遥测上报/查询、恢复模板通过 |
| V4 | `cd frontend && npm run lint && npm run build`；Playwright 检查物模型页 | 构建通过；标准/自定义徽标与颜色、表单新增、恢复按钮可用 |
| V5 | `python scripts/check-ai-assets.py && python scripts/sync_skill_pointers.py && python scripts/check-frontend-rules.py` | 全过 |

## 7. 交付物

- 代码 / 文档改动、更新任务台账、`docs/tasks/product-thing-model-edit/REPORT.md`
- 工作日志追加 `temp/logs/2026-12-22/OpenCode.md`
- 提交并推送到 `https://github.com/kingstarer/go-ai-baseline`
