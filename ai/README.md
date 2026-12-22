# AI 协作资料

本目录存放 AI 原生工程基线的协作资料：流程、规范、评审、术语、知识与技能，是本仓库唯一维护 AI 资料的位置。任何工具都从根 `AGENTS.md` 进来。

## 目录

| 路径 | 内容 | 何时读 |
|---|---|---|
| `workflow.md` | 任务流程：分级、开工、方案、实现、验证、评审、交付 | 开工前 |
| `conventions.md` | Go / 前端工程约束（按项目调整） | 写代码 / 评审前 |
| `review.md` | 代码评审：依据、必查项、严重程度与处置 | 交付 / 评审前 |
| `glossary.md` | 内部名词：协作与工程术语、示例领域名词 | 遇到口径不一致时 |
| `delegation.md` | 派给执行 AI 的通用约束：开工、边界、提交、验证、交付、多执行方并行 | 派活 / 接活前 |
| `templates/` | 方案、任务书、任务台账、交付报告、交接模板 | 大改 / 多步骤 / 交接时 |
| `knowledge/` | 项目知识卡与 `INDEX.md` | 按关键词检索 |
| `skills/` | 可复用技能唯一正文（`<name>/SKILL.md`） | 按 `description` 选 |

## 读法：渐进式披露

1. 全任务必读：根 `AGENTS.md`、`SOUL.md`、本文件。
2. 用任务里的关键词（模块、命令、报错、协议）检索 `knowledge/INDEX.md`，命中再读。
3. 选技能只看 `skills/<name>/SKILL.md` 的 `description`，命中再读正文。
4. **上下文被压缩或会话续接后，先重读 `AGENTS.md`、`SOUL.md` 和本文件，再继续改**；摘要不能替代入口文件。

**不要**开工全文读取 `INDEX.md`、整个 `knowledge/` 或全部技能。

## 写回规则（AI 记忆自治）

- AI 可在完成验证后自主沉淀记忆，不需要逐条请示；完成后一句话告知即可。
- 跨场景的底线写 `AGENTS.md`；有细节的流程写 `workflow.md` / `conventions.md`。
- **工作日志（登记制）**：每完成一项相对完整的可交付工作，在 `temp/logs/<YYYY-MM-DD>/<AI工具名>.md` 追加一行（格式与类别见 `workflow.md`）；内部规则/记忆维护、零碎步骤不登记；日志只供回查，可复用的结论仍要进 `knowledge/`。
- 已核实的项目事实写 `knowledge/`，并在 `INDEX.md` 登记关键词与一句话结论；未验证的、只在本次任务有效的写任务记录/临时文件，不进知识卡。
- 可复用流程写 `skills/<name>/SKILL.md`，开头用 YAML frontmatter 给 `name` 和 `description`（写清触发场景与不适用）。
- **规则与知识分开**：规则是跨场景的行为边界，知识是有触发词的事实与排查结论；同一结论只保留一处权威，其它地方只留短结论和链接。
- **只增不减要写清归属**：新增规则/知识卡前先判断它与现有条目的关系——替代某条（同一提交删除或改写它）、合并进某条（写明合并到哪条）、或确实互不重叠（写明为什么现有条目覆盖不了）。说不清归属的，写进任务文档而不是常驻规则。
- 改了技能的 `description` 或增删技能后，运行 `python scripts/sync_skill_pointers.py --fix` 刷新各工具目录指针；提交前跑 `python scripts/check-ai-assets.py` 自检。

## 工具适配

- 根 `AGENTS.md` 是跨工具约定，主流 AI 编码工具都能读。
- 各种工具只从固定目录加载技能（Claude Code 读 `.claude/skills/`，Codex 读 `.agents/skills/`，CodeBuddy 读 `.codebuddy/skills/` 等）。本仓库唯一技能正文在 `ai/skills/`，各工具目录下只放**指针**（`SKILL.md` 里复制 frontmatter 并指向 `ai/skills/<name>/SKILL.md`），由 `scripts/sync_skill_pointers.py` 生成和校验；不要在别处维护第二份正文。
- 本机特有的人/机器配置写根目录 `AGENTS.local.md`（不入库，模板 `AGENTS.local.example.md`），不要混进共享文档。
