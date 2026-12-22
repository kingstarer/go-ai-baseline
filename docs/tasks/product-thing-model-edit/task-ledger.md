# 任务台账：产品自有物模型编辑与标准/自定义标识

> 方案：`docs/tasks/product-thing-model-edit/plan.md` ｜ 最近更新：2026-12-22
> 状态：⬜ 未开始 ｜ 🔄 进行中 ｜ ⏸ 已中断（写停在哪一步） ｜ ✅ 已完成并验证 ｜ ❌ 已放弃（写原因）

| T# | R# | 任务 | 分支 / 工作区 | owner(AI) | 验证方式 | 改动（路径） | 状态 | 备注 |
|---|---|---|---|---|---|---|---|---|
| T1 | R1 | 快照 `templateId` / `origin` 与导出/解析/校验 | main | 主线 AI | 单测 | `backend/internal/thingmodel/{types,thingmodel,loader,catalog}.go`、`origin_test.go` | ✅ | 旧快照默认 standard；标准 specs 禁止 origin |
| T2 | R2 | 编辑/重置服务、Store 更新、缓存失效、旧快照回退匹配 | main | 主线 AI | 单测 + PG 集成 | `backend/internal/iot/{store,store_pg,model_edit,service}.go`、`model_edit_test.go`、`store_pg_integration_test.go` | ✅ | 无新迁移，更新 `iot_thing_model.definition` |
| T3 | R3 | HTTP 编辑/重置接口与 `GET` origin | main | 主线 AI | handler 单测 + E2E | `backend/internal/httpapi/{handlers,router,handlers_test}.go` | ✅ | `PATCH /products/{id}/thing-model`、`POST .../reset` |
| T4 | R4 | 前端物模型页颜色/徽标、改名、新增模块与四类功能、恢复模板 | main | 主线 AI | lint/build + Playwright | `frontend/src/api/iot.ts`、`ThingModelsView.vue`、`style.css` | ✅ | 标准蓝/自定义橙 + 文字徽标 |
| T5 | R5 | ADR/知识卡/README/AGENTS 与任务记录 | main | 主线 AI | 自检脚本 | `docs/adr/`、`ai/knowledge/`、`ai/glossary.md`、`README.md`、`frontend/AGENTS.md`、`docs/tasks/product-thing-model-edit/` | ✅ | ADR-0008 新增，ADR-0005 修订 |
| T6 | — | 端到端验证（V1–V5）、提交推送 | main | 主线 AI | 全套命令输出 | `-` | ✅ | 见 REPORT |

## 中断记录

## 变更记录

| 日期 | 变更 | 原因 |
|---|---|---|
| 2026-12-22 | 建方案、任务书、台账 | 用户确认产品物模型可编辑范围与标准/自定义口径 |
| 2026-12-22 | T1–T6 全部完成 | 全套验证通过，提交并推送公开仓库 |
