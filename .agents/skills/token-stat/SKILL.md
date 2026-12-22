---
name: token-stat
description: 统计当前（或指定）Claude Code 会话累计 token，分四类（非缓存输入/缓存读/缓存写/输出）——从会话 JSONL 的 usage 字段汇总，只回一行数字，不把会话正文读进上下文。触发：写周报/复盘要附"这段花了多少 token"、或排查哪类上下文在烧 token。
---

# 指针：本技能主体在 `ai/skills/token-stat/`

本仓库所有 AI 工具共用的技能唯一来源是 `ai/skills/`，本目录不维护内容副本（多副本必然漂移）。

使用本技能前，先完整读取 `ai/skills/token-stat/SKILL.md` 及其配套文件（scripts/、references/、assets/），一切以 `ai/skills/` 下的内容为准。
