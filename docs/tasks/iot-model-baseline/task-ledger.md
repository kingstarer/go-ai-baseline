# 任务台账 · IoT 物模型与设备接入示范

> `feat/iot-model-baseline` 工作树 · [方案](plan.md) · [任务书](task-brief.md) · [交付报告](REPORT.md) · 2026-12-31

| T# | R# | 任务 | 工作树后缀 | 负责方 | 验证 | 改动 | 状态 | 备注 |
|---|---|---|---|---|---|---|---|---|
| T1 | R1 | 身份与入口 | iot | 主线 | V1–V3 | `backend/cmd/`、`backend/internal/httpapi/`、`backend/internal/iot/auth*.go` | ✅ | |
| T2 | R2 | 物模型与接入 | access | 接入开发 | V4–V9 | `backend/internal/thingmodel/`、`backend/internal/access/`、`scripts/smoke*` | ✅ | |
| T3 | R3 | 公共层与存储 | core | 核心开发 | V1–V8 | `backend/internal/iot/`、`backend/internal/migrate/` | ✅ | |
| T4 | R4 | 登录与设备演示页面 | web | 前端开发 | V2–V8、V10 | `frontend/` | ✅ | |
| T7 | R6 | 协作规范、缺陷管理和开源检查 | iot | 主线 | Go 单测与黑盒、资产检查 | `tools/bugctl/`、`ai/`、`scripts/check-ai-assets.py` | ✅ | 缺陷 5 项均复验关闭 |
| T5 | R5 | 端到端自测 | iot | 主线 | V1–V10 | `scripts/smoke.sh`、`deploy/`、`.github/` | ✅ | 干净副本首装、6 阶段冒烟和浏览器验证通过 |
| T6 | R5 | 收尾闸门及独立评审意见核对 | iot | 主线 | 证据与未验项 | `ai/`、`docs/`、`README.md` | ✅ | 交付评审两项已修复并回归 |

## 变更记录

| 日期 | 变更 | 依据 |
|---|---|---|
| 2026-12-31 | 主线定稿后进入开发 | 用户明确委派实施，按全新项目首装 |
| 2026-12-31 | V10 采用本机运行流程，容器是可选部署方式 | 按用户要求明确本机验收范围 |
| 2026-12-31 | 增补 R6 和 T7。交付评审修订已写回方案、决策与知识卡 | 用户要求可复用的 AI 协作资料和本地缺陷管理，见[验收记录](REPORT.md) |
