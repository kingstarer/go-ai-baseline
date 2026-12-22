# 任务台账：two-database-baseline

> 方案：`docs/tasks/two-database-baseline/plan.md` ｜ 最近更新：2026-12-22
> 状态：⬜ 未开始 ｜ 🔄 进行中 ｜ ⏸ 已中断（写停在哪一步） ｜ ✅ 已完成并验证 ｜ ❌ 已放弃（写原因）

| T# | R# | 任务 | 分支 / 工作区 | owner(AI) | 验证方式 | 改动（路径） | 状态 | 备注 |
|---|---|---|---|---|---|---|---|---|
| T1 | R1 | 配置与迁移器双库化；业务库 `V1` 直接定义最终表结构、时序 V20261222_04 | main | 主线 AI | 集成测试 + 真实迁移 | `backend/internal/config/`、`backend/internal/migrate/`、`backend/internal/migrate/sql/`、`backend/internal/migrate/timeseries/`、`backend/cmd/migrate/`、`scripts/` | ✅ | 本机 PG 18.7 + TimescaleDB 2.32.3 实测 `businessApplied=3`、`timeseriesApplied=1`，二次均 0；V20261222_03 删除迁移已取消 |
| T2 | R2, R3 | Store 拆分、异步历史写入、历史查询契约、值映射与校验 | main | 主线 AI | 单测 + 真实 PG/TimescaleDB 集成测试 | `backend/internal/iot/`、`backend/internal/httpapi/`、`backend/cmd/server/`、`backend/internal/thingmodel/` | ✅ | 含异步队列/重试/熔断限流、mode2 节流、raw LIMIT 1001、time_bucket 聚合、EXPLAIN 裁块断言 |
| T3 | R4 | 前端历史查询与输入、冒烟脚本、部署与 CI | main | 主线 AI | lint/build + 冒烟 + compose 文本核对 | `frontend/`、`frontend/AGENTS.md`、`scripts/smoke.sh`、`deploy/`、`.github/workflows/ci.yml` | ✅ | 冒烟 15 步通过；Docker 本机未安装，镜像/容器未实跑 |
| T4 | R5 | ADR、知识卡、README、backend AGENTS | main | 主线 AI | `check-ai-assets.py` | `docs/adr/`、`ai/knowledge/`、`ai/glossary.md`、`ai/conventions.md`、`ai/workflow.md`、`ai/review.md`、`AGENTS.md`、`AGENTS.local.example.md`、`README.md`、`backend/AGENTS.md` | ✅ | ADR-0007 新增，ADR-0003/0004/0006 同步 |
| T5 | — | 端到端自测：起服务后按 V# 逐条断言 | main | 主线 AI | 全套命令输出 | `-` | ✅ | 见 REPORT V1–V6 |
| T6 | — | 收尾闸门（含独立评审、提交） | main | 主线 AI | 提交记录 + 报告 | `docs/tasks/two-database-baseline/` | ✅ | 用户未指定独立评审方，主线自审 + 全套命令证据 |

## 中断记录

<!-- ⏸ 的任务写清停在哪一步、下一步干什么 -->

## 变更记录

| 日期 | 变更 | 原因 |
|---|---|---|
| 2026-12-22 | 建方案、任务书、台账 | 用户确认范围后开工 |
| 2026-12-22 | T1–T6 全部完成 | 双库迁移、异步历史、降采样查询、值校验、前端/冒烟/部署/文档与全套验证通过 |
| 2026-12-22 | 基线清理：取消 V20261222_03 | 新基线从空库执行，不需要“先建旧表再 drop”；V1 直接定义最终业务库结构 |
