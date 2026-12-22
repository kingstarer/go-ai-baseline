# 任务台账：物模型完整契约补齐（不裁剪原设计）

> 方案：`docs/tasks/thing-model-contract/plan.md` ｜ 最近更新：2026-12-22
> 状态：⬜ 未开始 ｜ 🔄 进行中 ｜ ⏸ 已中断（写停在哪一步） ｜ ✅ 已完成并验证 ｜ ❌ 已放弃（写原因）

| T# | R# | 任务 | 分支 / 工作区 | owner(AI) | 验证方式 | 改动（路径） | 状态 | 备注 |
|---|---|---|---|---|---|---|---|---|
| T1 | R1 | `thingmodel` 完整契约：类型、实例规则、加载校验、查询、产品参数校验、快照导出回读 | main | 主线 AI | 单测 | `backend/internal/thingmodel/` | ✅ | 参照 `temp/ref/` 核对校验点 |
| T2 | R2 | `iot` 层产品参数与实例寻址（产品创建/更新、上报、历史、详情） | main | 主线 AI | 单测 | `backend/internal/iot/` | ✅ | 同步三处 Store 实现 |
| T3 | R3 | 迁移 `V20261222_02__product_params.sql` 与登记 | main | 主线 AI | `migrate` 执行 + 集成 | `backend/internal/migrate/sql/`、`docs/migrations.md` | ✅ | `applied:3` |
| T4 | R4 | 示例物模型：`module-device` 重写 + `module-output` + `model-screen` | main | 主线 AI | `thingmodel` 测试 + 服务启动 | `backend/internal/thingmodel/specs/` | ✅ | `PRODUCT_COUNT` 1..4 默认 1 |
| T5 | R5 | 四包测试补齐：坏定义拒绝/合法变体、多实例上报历史、参数校验、迁移列断言 | main | 主线 AI | `go test` + 真实 PG | `backend/internal/thingmodel/thingmodel_test.go`、`backend/internal/iot/*_test.go`、`backend/internal/httpapi/handlers_test.go`、`backend/internal/migrate/integration_test.go` | ✅ | 约 70 个拒绝用例 |
| T6 | R6 | 前端：产品参数、多实例展开与标签/筛选、物模型页参数/动作卡片/实例规则 | main | 主线 AI | lint + build + 浏览器 | `frontend/src/` | ✅ | Playwright 实测三页 |
| T7 | R7 | 文档/ADR/术语/INDEX/README/AGENTS 同步；`smoke.sh` 15 步；自检与迁移 check | main | 主线 AI | 自检脚本 + 冒烟 | `ai/knowledge/`、`ai/glossary.md`、`README.md`、`frontend/AGENTS.md`、`docs/adr/`、`scripts/smoke.sh` | ✅ | 自检全过 |
| T8 | R7 | 端到端自测（V1–V5） | main | 主线 AI | 见 REPORT | `-` | ✅ | 真机 PG + 服务 + 浏览器 |
| T9 | — | 收尾闸门（任务记录、报告、工作日志、分提交） | main | 主线 AI | 自检 + 报告 + 日志 | `docs/tasks/thing-model-contract/` | ✅ | 用户未指定独立评审方 |

## 中断记录

## 变更记录

| 日期 | 变更 | 原因 |
|---|---|---|
| 2026-12-22 | 建立台账 | 用户指示纠正简化实现、补齐完整物模型契约 |
| 2026-12-22 | T1–T9 全部完成 | 端到端验证与自检通过 |
