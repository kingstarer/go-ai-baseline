# 任务台账：最小可用 IoT 系统（完整 CRUD + 产品物模型 1:1）

> 方案：`docs/tasks/minimal-iot/plan.md` ｜ 最近更新：2026-12-22
> 状态：⬜ 未开始 ｜ 🔄 进行中 ｜ ⏸ 已中断（写停在哪一步） ｜ ✅ 已完成并验证 ｜ ❌ 已放弃（写原因）

| T# | R# | 任务 | 分支 / 工作区 | owner(AI) | 验证方式 | 改动（路径） | 状态 | 备注 |
|---|---|---|---|---|---|---|---|---|
| T1 | R1 | `thingmodel` 模板/快照导出回读/详情展开/历史模式常量 | main | 主线 AI | 单测 | `backend/internal/thingmodel/` | ✅ | 含变异验证 |
| T2 | R2 | 迁移 `V20261222_01` 与 `PostgresStore` CRUD、历史策略、历史查询 | main | 主线 AI | PG 集成 | `backend/internal/migrate/sql/`、`backend/internal/iot/` | ✅ | 已登记 `docs/migrations.md` |
| T3 | R2 | PG 集成测试（新表、级联删除、历史策略与查询） | main | 主线 AI | `TEST_DATABASE_URL` | `backend/internal/iot/store_pg_integration_test.go`、`internal/migrate/integration_test.go` | ✅ | 含变异验证 |
| T4 | R3 | `iot.Service` 产品/设备 CRUD、历史策略、`model_not_found` | main | 主线 AI | 单测 | `backend/internal/iot/{service,store,types,errors}.go` | ✅ | |
| T5 | R4 | HTTP 路由与处理器（模板、产品物模型、产品/设备 PATCH/DELETE、历史） | main | 主线 AI | httptest | `backend/internal/httpapi/` | ✅ | |
| T6 | R5 | 前端 api、产品页、设备页、设备详情、物模型页、`.row-actions` 样式 | main | 主线 AI | lint + build + 页面 | `frontend/src/` | ✅ | Playwright 实测四页 |
| T7 | R6 | CRUD 与操作列规范、评审项、术语、`check-frontend-rules.py`、CI 接入 | main | 主线 AI | 扫描脚本 | `ai/{conventions,review,glossary}.md`、`scripts/check-frontend-rules.py`、`.github/workflows/ci.yml` | ✅ | 先红后绿 |
| T8 | R7 | 重写 `scripts/smoke.sh` 为 12 步全链路 | main | 主线 AI | 运行脚本 | `scripts/smoke.sh` | ✅ | 输出 `smoke OK` |
| T9 | R8 | 知识卡、INDEX、术语、ADR 0002/0005、README、AGENTS 同步 | main | 主线 AI | `check-ai-assets.py` | `ai/knowledge/`、`ai/glossary.md`、`docs/adr/`、`README.md`、`AGENTS.md`、`frontend/AGENTS.md` | ✅ | 链接与索引全过 |
| T10 | R9 | 端到端自测（V1–V5） | main | 主线 AI | 见 REPORT | `-` | ✅ | 真实 PG + 服务 + 浏览器 |
| T11 | — | 收尾闸门（自检、任务记录、报告、工作日志、分提交） | main | 主线 AI | 自检 + 报告 + 日志 | `docs/tasks/minimal-iot/` | ✅ | 用户未指定独立评审方 |

## 中断记录

## 变更记录

| 日期 | 变更 | 原因 |
|---|---|---|
| 2026-12-22 | 建立台账 | 开工 |
| 2026-12-22 | T1–T11 全部完成 | 端到端验证通过 |
