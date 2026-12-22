# AI 协作约定

> 仓库级工作规范入口，适用于所有协作者及其 AI 工具。工程取舍读 [SOUL.md](SOUL.md)，AI 资料索引读 [ai/README.md](ai/README.md)，项目说明读 [README.md](README.md)。
> 个人本机配置写根目录 `AGENTS.local.md`（不入库，模板 [AGENTS.local.example.md](AGENTS.local.example.md)）；本机配置不放宽本文件的红线。

## 定位

**AI 原生工程基线**：AI 协作规范（本文件、`SOUL.md`、`ai/`）+ 骨架示例（`backend/`、`frontend/`，小型 IoT，只作示例）+ 工程配套（迁移取号登记、容器部署、CI、`docs/adr/`）。

## 仓库速览

- `backend/`：Go 1.23+，标准库 `net/http` + `pgx/v5`，分层 `cmd/{server,migrate}` → `internal/{config,db,migrate,thingmodel,iot,httpapi}`。两库：业务库 PostgreSQL + 时序库 TimescaleDB。改后端先读 [backend/AGENTS.md](backend/AGENTS.md)。
- `frontend/`：Vue 3 + vue-router + Vite + TypeScript（strict）+ ESLint，接口封装在 `src/api/`。改前端先读 [frontend/AGENTS.md](frontend/AGENTS.md)。
- 数据库：PostgreSQL 业务库 + TimescaleDB 时序库；迁移脚本 `backend/internal/migrate/sql/V*.sql` 与 `backend/internal/migrate/timeseries/V*.sql` 内嵌，**由独立的 `cmd/migrate` 依次执行，server 启动只校验**。
- 物模型定义：`backend/internal/thingmodel/specs/*.json`，内嵌并在启动时校验。
- 架构取舍记录在 [docs/adr/README.md](docs/adr/README.md)。
- 大改 / 多步骤 / 需交接的任务文档在 `docs/tasks/<任务名>/`（方案、任务书、任务台账、交付报告、交接），模板在 `ai/templates/`，约定见 [docs/tasks/README.md](docs/tasks/README.md)。

## 常用命令

| 目的 | 命令 |
|---|---|
| 后端构建 | `cd backend && go build ./...` |
| 格式检查 | `cd backend && gofmt -l .`（有输出即需 `gofmt -w .`） |
| 静态检查 | `cd backend && go vet ./...` |
| 后端测试 | `cd backend && go test ./...`（并发改动加 `-race`；真实 PG / TimescaleDB 集成测试见 `ai/knowledge/build-and-run.md`） |
| 执行迁移 | `cd backend && go run ./cmd/migrate`（需 `APP_DATABASE_URL` 与 `APP_TIMESERIES_URL`） |
| 迁移取号/检查 | `python scripts/migration_number.py next --task <任务>`；合入前 `... check V20261221_01` |
| 启动后端 | `cd backend && go run ./cmd/server` |
| 前端开发 | `cd frontend && npm run dev` |
| 前端检查/构建 | `cd frontend && npm run lint && npm run build`；操作列规则 `python scripts/check-frontend-rules.py` |
| 仓库自检 | `python scripts/check-ai-assets.py`；技能指针 `python scripts/sync_skill_pointers.py`；前端规则 `python scripts/check-frontend-rules.py` |
| 全栈容器 | `./deploy/install.sh up`（db → migrate → server → web） |
| 冒烟 | `BASE_URL=http://localhost:8080 bash scripts/smoke.sh` |

## 开工顺序

1. 先读 `AGENTS.md`、`SOUL.md`、`ai/README.md` 的现行版本；进了子目录再读子目录的 `AGENTS.md`。
2. 按任务关键词检索 `ai/knowledge/INDEX.md`，命中再读对应知识卡。
3. 需要时按 `ai/skills/` 各技能 `description` 选取技能。
4. **渐进式披露**：不要全文读 INDEX、整个 `knowledge/` 或全部技能，先 grep 再读命中项。
5. 上下文被压缩或会话续接后，先重读入口文件再动手。

## 基本规则

- 用户只是提问时，只调查并回答；明确要求修改、实现、提交、部署时才动手。
- 不猜代码、表结构、配置和运行状态；不确定先查代码/文档，仍不清楚再问。
- 小改动直接做；跨模块、公共接口、物模型/表结构、数据迁移、兼容性变化等大改先写方案（`docs/tasks/<任务>/plan.md`），按需经独立评审、用户确认后再建任务书与任务台账实施。
- 先给结论，再给证据；改完必须实际构建、测试并贴输出，未验证项如实列出。
- **决策核对**：产出或改动设计、接口、表结构、迁移前先看 `docs/adr/README.md` 的已接受 ADR；与 ADR 冲突先写新 ADR 取代再改，不在实现里绕开；示例/草案与 ADR 冲突时改示例并注明依据。
- **结论复核**：会让用户照做的结论或命令，写前按当前代码/实际命令复核，写明核实方式；无法当场复核的标【未核】与依据，不引用过期印象。
- 沟通简洁、直接、基于事实。
- 长任务在中途关键阶段简要说明进展与下一步，不长时间静默。
- 用户中途插话默认是追加要求：能并入就并入；只有明确说"停止 / 取消 / 替换"才放弃原任务。
- **工作日志（登记制）**：每完成一项相对完整的可交付工作，在 `temp/logs/<YYYY-MM-DD>/<AI工具名>.md` 追加一条（目录或文件不存在先创建，`temp/` 不入库），格式 `- [类别][AI工具名] 一句话说明完成了什么；证据：<文件/提交/验证结果>`，类别用 开发、修复、重构、排查、设计、文档、对接、复盘、运维。不按对话轮次或零碎步骤记；AI 记忆整理、规则维护、上下文续接等内部事务不记；只追加不改旧行，写后确认编码无乱码。详见 [ai/workflow.md](ai/workflow.md#5-工作日志)。

## 红线

- **不静默吞 error**：要么返回，要么记录；必须忽略时写注释说明原因。
- 改完必须过 `gofmt`、`go vet ./...`、`go test ./...`；改前端必须过 `npm run lint` 和 `npm run build`（见 [ai/conventions.md](ai/conventions.md)）；改前端页面或样式后 `python scripts/check-frontend-rules.py` 必须通过。
- 迁移脚本只能新增（`V{yyyyMMdd}_{nn}__描述.sql`），不改已发布脚本、不改名、不自动 baseline；种子只做幂等 INSERT。
- 改了物模型 JSON 必须过 `go test ./internal/thingmodel/`；类型/单位/引用不合法会阻止服务启动。
- 技能正文只在 `ai/skills/`；改了技能 description 或增删技能后跑 `python scripts/sync_skill_pointers.py --fix`，不手改各工具目录指针。
- **git**：编辑前看 `git status` 与当前分支；按文件精确 `git add <file>`，不 `git add .` / `-A`；共用工作区不切分支、不动别人暂存或未提交改动（不 `stash` / `reset --hard` / `restore` / `clean`）；不 force push、不改写已推送历史；不碰别人工作区的改动。
- **外部写入**：向真实设备/第三方系统发写指令前先确认并核验实时状态，不把文档或记忆里的「离线 / 测试」当免检理由；测试后主动恢复状态并回核，不留「要不要恢复」问用户。经实际通道确认是模拟设备/测试对象时不套此红线。
- **删除**：先列清单再删；只删本任务自建文件；不批量递归删未确认的目录。
- **安全**：凭据、令牌、私钥、内网地址、个人账号不入库、不进日志、不进回复。
- **范围**：只改任务相关文件，不顺手重构或格式化无关代码。

## 按需索引

- 工作流程：[ai/workflow.md](ai/workflow.md)
- 任务文档与模板：[docs/tasks/README.md](docs/tasks/README.md)、[ai/templates/plan.md](ai/templates/plan.md)
- 派活通用约束：[ai/delegation.md](ai/delegation.md)
- 代码评审：[ai/review.md](ai/review.md)
- 内部名词：[ai/glossary.md](ai/glossary.md)
- Go / 前端开发约束：[ai/conventions.md](ai/conventions.md)
- 知识卡：[ai/knowledge/INDEX.md](ai/knowledge/INDEX.md)
- 技能：[ai/skills/README.md](ai/skills/README.md)
- 决策记录：[docs/adr/README.md](docs/adr/README.md)

## 提交

- 提交信息一句话说清"做了什么、为什么"；一个提交只做一件事；沿用仓库既有提交语言风格。
