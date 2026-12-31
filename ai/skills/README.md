# 技能

每个技能一个目录，正文是该目录下的 `SKILL.md`：

- 开头 YAML frontmatter：`name`、`description`（写清触发场景和适用/不适用）。
- 正文写做法和边界；配套脚本、参考放同目录或 `assets/`。
- 选取技能只看 `description`，不要通读所有技能。

## 流程类

| 技能 | 用途 |
|---|---|
| [ai-entry-exam](ai-entry-exam/SKILL.md) | AI 入门考试与新模型准入，含 12 道基础题、Go 实作、离线判分及分工建议 |
| [bugctl](bugctl/SKILL.md) | 本地缺陷查重、登记、修复、复验、交接与统计。配套 [Go 源码](../../tools/bugctl/README.md) 和隔离测试 |
| `brainstorming` | 开工前把需求问清楚，集中一轮问完再动手 |
| `grill-me-pro` | 动手前拷问计划/方案（决策树、分轮追问、每问带推荐答案） |
| `verification-before-completion` | 宣布完成前强制自证：构建过、逐条验证过、无遗留 |
| `ponytail` | 最小完整改动（lite/full/ultra 三档）：能不加就不加、不加没人要的抽象与选项、非显然逻辑留测试、`shortcut:` 标注已知上限 |

## 语言与框架

| 技能 | 用途 |
|---|---|
| `typescript` | TypeScript 类型收窄、泛型、工具类型、声明文件与严格模式 |
| `vue` | Vue 3 Composition API、响应式、组件设计、组合式函数与性能 |

## 通用小工具

| 技能 | 用途 |
|---|---|
| `github` | 用 `gh` CLI 查 PR 的 CI 状态、失败日志、workflow run 与 API 结构化字段（`--json` / `--jq`） |
| `zip-pack` | 中文文件名安全的 zip 打包（Python zipfile，UTF-8 文件名） |
| `token-stat` | 统计 AI 会话 token 消耗（从会话 JSONL 的 usage 字段汇总，不读正文） |
| `playwright-shot` | 用 Playwright 登录网页并批量截图，含常见坑清单 |
| `pptx-report` | 生成可编辑 16:9 `.pptx` 汇报（雅版商务 canvas 绘图层 / 深色金句演讲风） |

## 写技能与引入第三方技能

- `description` 写清「做什么 + 什么时候用 + 什么时候不用」，它是被选中的唯一依据；`name` 与目录名一致。
- 正文只写做法与边界；模板、长参考放 `references/`，可执行脚本放 `scripts/`，产出素材放 `assets/`，正文用链接引用，控制在 500 行内。
- 脚本可独立运行，开头说明用法与依赖；不让读者必须先通读源码才能调用。
- 引入社区/第三方技能前：记录来源与许可（写进根 `README.md` 的「来源与许可」）；通读全部文件，拒绝无故访问凭据/浏览器会话/系统目录、向未知地址外发数据、混淆代码、未列明依赖的包；许可不明的不收，可改写为自有版本。
- 新增/删除技能或改 `description` 后跑 `python scripts/sync_skill_pointers.py --fix`，提交前 `python scripts/check-ai-assets.py`。

## 工具目录适配（指针）

有些工具只从固定路径加载技能（如 Claude Code 读 `.claude/skills/`、Codex 读 `.agents/skills/`、CodeBuddy 读 `.codebuddy/skills/`、Qoder 读 `.qoder/skills/`、WorkBuddy 读 `.workbuddy/skills/`）。本仓库在这些目录下各放一套**指针**：`SKILL.md` 的 frontmatter 复制 `name` / `description`，正文只有一句"主体在 `ai/skills/<name>/`"。

- 唯一正文永远是 `ai/skills/`，不要修改或复制指针里的正文。
- 新增 / 删除技能或修改 `description` 后运行 `python scripts/sync_skill_pointers.py --fix` 刷新指针；`--fix` 之外只检查不改。
- 提交前 `python scripts/check-ai-assets.py` 会同时校验指针一致性。
