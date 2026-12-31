# AI 原生工程基线（go-ai-baseline）

一套可直接复制、用来起新项目的 AI 原生工程基线，由三部分组成：

- **AI 协作规范**：`AGENTS.md` + `SOUL.md` + `ai/`（流程、评审、术语、规范、知识卡、技能与指针、自检脚本），让 AI 协作者按同一套规则工作。
- **骨架示例**：用 Go、Vue、PostgreSQL 与 TimescaleDB 示范如何从物模型接入两种设备，验证权限、执行回执与实际回读。
- **工程配套**：本地缺陷跟踪工具、迁移器与版本号取号登记、容器部署（compose + `install.sh`）、CI、架构决策记录（`docs/adr/`）。

新项目直接在这个基线上继续开发，不用从零搭结构、定规范。

## 包含什么

| 路径 | 作用 |
|---|---|
| `AGENTS.md` | 仓库级入口：开工顺序、命令、红线、按需索引（主流 AI 工具自动识别） |
| `SOUL.md` | 工程原则：遇到取舍时的判断依据 |
| `CLAUDE.md` | Claude Code 的导入指针，指向 `AGENTS.md` + `SOUL.md`（+ 本机配置） |
| `AGENTS.local.example.md` | 本机配置模板（复制为不入库的 `AGENTS.local.md`） |
| `ai/` | AI 开发资料唯一位置：流程 / 评审 / 术语（`glossary.md`） / 派活约束（`delegation.md`） / 文档模板（`templates/`） / Go 与前端规范 / 知识卡 / 技能 |
| [tools/bugctl/](tools/bugctl/README.md) | 可选的 Go + SQLite 缺陷工具。含项目、缺陷、事件与关联实体、命令行、单测和黑盒测试。搭配 [bugctl 技能](ai/skills/bugctl/SKILL.md) 使用 |
| `backend/` | Go 服务端：`cmd/{server,migrate}` + 登录、租户权限、产品物模型、设备接入与控制 API、业务库与时序库存储、内嵌双目录迁移 |
| `frontend/` | Vue 3 + Vite + TypeScript + ESLint：登录、产品、设备树、详情与调用记录、物模型查看与编辑 |
| `deploy/` | 全栈容器：Dockerfile、compose（TimescaleDB 实例含业务库与时序库 → migrate → server → web）、`install.sh` |
| `docs/adr/` | 架构决策记录（标准库 HTTP、物模型内嵌、遥测存储、迁移策略、产品物模型 1:1、产品参数与多实例寻址、双库遥测与异步历史写入、产品物模型编辑与标准自定义标识、设备接入与租户边界） |
| `docs/tasks/` | 大改/多步骤任务目录：方案、任务书、任务台账、交付报告、交接（模板 `ai/templates/`） |
| `scripts/` | 自检、技能指针同步、迁移取号（`migration_number.py`）、前端规则扫描（`check-frontend-rules.py`）、端到端冒烟脚本 |
| `.claude/` `.agents/` `.codebuddy/` `.qoder/` `.workbuddy/` | 各 AI 工具的技能目录，只放指向 `ai/skills/` 的指针（由脚本生成） |
| `.github/workflows/ci.yml` | CI：AI 资产自检、后端（含真实 PG / TimescaleDB 集成测试与冒烟）、前端 lint + 会话测试 + build、bugctl 独立检查 |

`temp/` 不入库：AI 每完成一项可交付工作，按登记制在 `temp/logs/<YYYY-MM-DD>/<AI工具名>.md` 追加一行（类别 + 结论 + 证据），供事后回查；格式见 `ai/workflow.md`。

## 从空库运行 IoT 示例

需要 PostgreSQL 业务库和已安装 TimescaleDB 扩展的时序库。演示使用进程内模拟设备。首次运行从两个空库开始，迁移器依次应用 4 份和 2 份脚本。服务启动时校验版本。本机可直接运行 Go 服务和 Vue 前端，Docker Compose 是可选部署方式。

### 本机开发

准备 Go 1.23+、Node.js 22、Python 3 和两个空库 `app`、`app_timeseries`。以下 Bash 命令从仓库根运行。先输入本机数据库口令，再为这次初始化设置非空的演示登录口令（bcrypt 上限为 72 字节）。连接自定义地址时先设置 `APP_DATABASE_URL`、`APP_TIMESERIES_URL`。[环境变量与测试库](ai/knowledge/build-and-run.md)

```bash
read -rsp '数据库口令 ' PGPASSWORD
export PGPASSWORD
read -rsp '演示登录口令 ' APP_DEMO_PASSWORD
export APP_DEMO_PASSWORD
go -C backend run ./cmd/migrate
unset APP_DEMO_PASSWORD
go -C backend run ./cmd/server
```

另开终端启动前端，访问 http://localhost:5173 。Vite 将 API 请求代理到后端的 8080 端口。

```bash
npm --prefix frontend ci
npm --prefix frontend run dev
```

### 可选的容器部署（Docker Compose）

装有 Docker Compose v2、Bash 和 OpenSSL 时，执行 `bash deploy/install.sh up`。首次运行会在 `deploy/.env` 生成随机数据库口令与演示口令。打开 http://localhost:8088 ，用本机文件中的 `APP_DEMO_PASSWORD` 登录。停止用 `bash deploy/install.sh down`，数据卷保留。[配置与容器说明](ai/knowledge/deploy.md)

### 登录后试什么

在租户 `1` 或 `2` 下输入用户名和首次初始化的演示口令。每个租户有 5 个同名设备，包含两台双路发送卡、各自的一个子探头和一台手工采集卡。两个租户的业务数据独立。

| 用户名 | 可做的事 | 验证方法 |
|---|---|---|
| `viewer` | 查看设备树、物模型、最新值、历史、事件和调用 | 在另一个租户访问刚才的设备详情地址，会得到 404 |
| `operator` | 另可控制、取回回执、采集和同步配置 | 依次做下面的亮度和采样周期实验 |
| `admin` | 另可维护产品、模型和设备，手工录入或触发模拟场景 | 选择异常单位或设备拒绝，检查设备详情的诊断和调用记录 |

1. 打开发送卡 A 的第二路，设亮度 80%。查看原始端口 2、原始亮度 80 和独立推送的实际值。
2. 对 B 做同样操作。受理时仍为 40%，原始通道为 1，原始亮度为 204。取回回执再主动采集，第二路显示 80%。再设为 50%，按同样步骤读回 50.2%（128 ÷ 255），第一路仍为 40%。
3. 把探头采样周期从 60 秒改为 30 秒。保存后核对实际值和期望值，触发同步，重复同步时执行次数仍为 1。
4. 在产品页用 `sending_card` 与 `{"outputCount":2}` 创建产品。在物模型页改显示名、增加自定义功能、恢复标准模板。新增服务的运行能力来自接入实现。

演示数据由迁移命令在设置 `APP_DEMO_PASSWORD` 时初始化。再次执行保留已有账号的口令、状态和授权。只需要一个租户管理员时，清空演示变量并同时提供 `APP_ADMIN_USERNAME`、`APP_ADMIN_PASSWORD`，在租户 1 引导账号。只执行结构迁移时可留空全部账号变量。

## 沿代码读示例

| 目标 | 入口 |
|---|---|
| 定义模型 | [6 个模板与 8 个模块](backend/internal/thingmodel/specs/)按产品复制快照。区分属性、遥测、服务、事件，独立声明定义来源、取值来源、读写能力与同步方式。[模型约束](ai/knowledge/thing-model.md) |
| 新增厂家 | [接入层](backend/internal/access/)处理单位、编号、报文完整性和回执。[公共服务](backend/internal/iot/)核对身份、归属和模型，保存状态与历史。[第三家接入练习](ai/knowledge/device-access.md) |
| 排查数据 | [接口与权限](ai/knowledge/http-api.md) · [业务库与时序库](ai/knowledge/iot-data-model.md) · [界面与会话](ai/knowledge/frontend.md) |
| 查设计与验证依据 | [总体方案](docs/tasks/iot-model-baseline/plan.md) · [架构决策](docs/adr/0009-设备接入与租户边界.md) · [验收报告](docs/tasks/iot-model-baseline/REPORT.md) |

## 自检与验证

从仓库根运行。最后两行用于已经启动的本地演示服务，在新终端输入相同的演示登录口令。脚本用独立编号创建并清理本轮样例，覆盖授权、隔离、模型、历史、双厂家和配置同步。

```bash
go -C backend vet ./...
go -C backend test ./...
go -C backend build ./...
npm --prefix frontend run lint
node --test frontend/tests/http.test.mjs
npm --prefix frontend run build
python scripts/check-ai-assets.py
python scripts/sync_skill_pointers.py
python scripts/check-frontend-rules.py
read -rsp '演示登录口令 ' APP_DEMO_PASSWORD
APP_DEMO_PASSWORD="$APP_DEMO_PASSWORD" BASE_URL=http://localhost:8080 bash scripts/smoke.sh
```

真实双库回归清空两个专用测试库的 `public`，配置见[构建与测试](ai/knowledge/build-and-run.md)。可选的 [bugctl](tools/bugctl/README.md) 是独立 Go 1.24+ 模块，有单独的构建和测试命令。

## 用它开新项目

1. 复制 `AGENTS.md`、`SOUL.md`、`CLAUDE.md`、`AGENTS.local.example.md`、`ai/`、`tools/bugctl/`、`scripts/`、`docs/adr/`、`docs/tasks/` 和 `.gitignore` 到新仓库根目录（可选保留 `backend/`、`frontend/`、`deploy/` 骨架与工具指针）。只复制源码，个人缺陷数据和构建产物留在本地。
2. 改 `AGENTS.md` 的命令与 `ai/conventions.md` 的项目约束，重写 `ai/knowledge/`：删掉不属于新项目的卡片，在 `INDEX.md` 重新登记，ADR 按新项目的实际取舍重写。
3. 增删技能只改 `ai/skills/`，然后跑 `python scripts/sync_skill_pointers.py --fix` 刷新各工具目录指针。
4. 本机配置复制 `AGENTS.local.example.md` → `AGENTS.local.md`（不入库）；跑 `python scripts/check-ai-assets.py` 确认无内部词残留。

## 设计原则

- **协作方式由项目选择**。单个助手可完成小改。重要设计由主线主笔、独立评审、主线核实定稿。使用现有 IDE、独立会话或人工评审，已有缺陷跟踪系统可直接沿用。参见[工作流程](ai/workflow.md)。

- **小入口 + 渐进式披露**：开工只读 `AGENTS.md`、`SOUL.md`、`ai/README.md`，其余按关键词检索命中后再读。
- **原则与流程分离**：`SOUL.md` 管取舍，`AGENTS.md` 管入口与红线。
- **规则与知识分开**：知识卡一主题一文件，索引可 grep；只写已验证的事实；新增规则要写清替代或合并对象。
- **单一权威**：技能正文只在 `ai/skills/`，其它工具目录只放指针；同一规则只维护一处。

## 来源与许可

本仓库许可见 [LICENSE](LICENSE)（MIT）。第三方技能保留各自许可：`ai/skills/grill-me-pro` 来自 Matt Pocock `mattpocock/skills`（MIT），`ai/skills/typescript`、`vue` 来自公开技能包，`ai/skills/ponytail` 原文件标注 MIT；`ai/skills/github` 为本仓库自写。
