---
name: verification-before-completion
description: 宣布"改好了/完成了/已修复/可以了"之前强制自证，缺一条不许说完成。触发：准备汇报任务完成、准备 git commit/push、准备交接之前。三道闸门：①真的构建过（go build ./... 与 go vet ./...）②每条验收实际跑过并贴输出（go test、实际运行）③文档与代码一致、无遗留。禁止用"应该没问题/理论上/已验证"代替证据，禁止拿"读代码认为对"冒充"跑过"。
---

# 指针：本技能主体在 `ai/skills/verification-before-completion/`

本仓库所有 AI 工具共用的技能唯一来源是 `ai/skills/`，本目录不维护内容副本（多副本必然漂移）。

使用本技能前，先完整读取 `ai/skills/verification-before-completion/SKILL.md` 及其配套文件（scripts/、references/、assets/），一切以 `ai/skills/` 下的内容为准。
