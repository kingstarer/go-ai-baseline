# 上游溯源与基线（Upstream Source & Baseline）

> 本文件记录官方上游源信息与月度进化检查的本地基线。
> 月度更新脚本会比对「上游最新哈希」与「本文件记录的基线哈希」，判断是否需要升级。

## 官方上游源（唯一权威）

| 项 | 值 |
|----|----|
| 仓库 | mattpocock/skills |
| URL | https://github.com/mattpocock/skills |
| License | MIT |
| grill-me 入口 | skills/productivity/grill-me/SKILL.md |
| 方法论核心 | skills/productivity/grilling/SKILL.md |
| 官方安装命令 | npx skills@latest add mattpocock/skills --skill grill-me |
| 官方定位 | 产品方案/业务构思/非编码计划；编码场景用同仓库 grill-with-docs |

## 检查文件（月度脚本监控目标）

月度更新脚本对以下上游文件的 raw 内容计算 SHA-256，与本地基线对比：

1. `skills/productivity/grill-me/SKILL.md`（grill-me 薄壳入口）
2. `skills/productivity/grilling/SKILL.md`（grilling 方法论核心）

Raw URL 模板：`https://raw.githubusercontent.com/mattpocock/skills/{branch}/{path}`（默认分支由仓库 API 返回）。

## 本地基线（由月度更新脚本维护）

| 字段 | 值 |
|------|----|
| baseline_grill_me_sha256 | `caaf8b8de1684f96e26b28f3c29189db5c89cce4b73e1c93d86164f66ef88637` |
| baseline_grilling_sha256 | `10ff989e7498b23b5acb49d5048f11dcd906757d2f79c5cdf8a00001381296f2` |
| baseline_commit | `unknown-api-rate-limited`（2026-09-05 首次建库时 API 限流未取到；网络可用时运行脚本 `--apply` 自动校准） |
| last_check_at | 2026-09-05T17:05:00+08:00 |

> 基线存储文件：`scripts/upstream_state.json`（v1.0.0 发布时已建立真实哈希基线，哈希取自 2026-09-05 官方 main 分支 raw 内容）。
> 状态含义：有基线且哈希一致 = 上游未变化；哈希不一致 = 上游已更新，需按 SKILL.md「月度自进化引擎」流程同步升级。

## 转换说明

本技能为 WorkBuddy 开放平台 P1 Skill 技能包，由 grill-me 官方方法论转化：
- 官方 grill-me 依赖 Claude Code 跨技能 Skill tool 调用；WorkBuddy 环境将其融合为自包含单 SKILL.md，方法论语义与官方一致
- 第三方同名「grill-me」复刻/衍生仓库与官方原版不同，本包不采信
