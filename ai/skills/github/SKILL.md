---
name: github
description: 用 `gh` CLI 操作 GitHub：看 PR 的 CI 检查与失败日志、列/看 workflow run、查 issue/PR 字段与 API 高级查询。适用于仓库在 GitHub 上、需要查 CI 状态或提 PR 的场景；纯本地 git 操作不需要。
---

# GitHub（`gh` CLI）

先确认登录状态：`gh auth status`。不在 git 仓库目录时显式带 `--repo owner/repo`，或直接传 URL。

## PR 与 CI

```bash
gh pr checks 55 --repo owner/repo          # 当前 PR 各检查状态
gh pr view 55 --json title,state,files     # 取结构化字段
gh run list --repo owner/repo --limit 10   # 最近 workflow 运行
gh run view <run-id>                       # 哪一步失败
gh run view <run-id> --log-failed          # 只看失败步骤日志
```

## 结构化输出

多数命令支持 `--json`，用 `--jq` 过滤，避免抓文本：

```bash
gh issue list --repo owner/repo --json number,title --jq '.[] | "\(.number): \(.title)"'
gh api repos/owner/repo/pulls/55 --jq '.title, .state, .user.login'
```

## 边界

- 只读查询直接用；发评论、改标签、关 issue、合并等对外动作先确认。
- 日志里可能出现令牌或内网地址，转述时脱敏，不整段贴出。
- 提交与 PR 文案遵守仓库 `AGENTS.md` 的提交规则；不合入未验证的改动。
