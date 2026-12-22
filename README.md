# AI 原生工程基线（go-ai-baseline）

一套可直接复制、用来起新项目的 AI 原生工程基线，由三部分组成：

- **AI 协作规范**：`AGENTS.md` + `SOUL.md` + `ai/`（流程、评审、术语、规范、知识卡、技能与指针、自检脚本），让 AI 协作者按同一套规则工作。
- **骨架示例**：一个符合规范、能跑通的小型 IoT 系统（Go 后端 + Vue 前端 + PostgreSQL + TimescaleDB）——**只作示例与结构参照**，不是产品。
- **工程配套**：迁移器与版本号取号登记、容器部署（compose + `install.sh`）、CI、架构决策记录（`docs/adr/`）。

新项目直接在这个基线上继续开发，不用从零搭结构、定规范。

## 包含什么

| 路径 | 作用 |
|---|---|
| `AGENTS.md` | 仓库级入口：开工顺序、命令、红线、按需索引（主流 AI 工具自动识别） |
| `SOUL.md` | 工程原则：遇到取舍时的判断依据 |
| `CLAUDE.md` | Claude Code 的导入指针，指向 `AGENTS.md` + `SOUL.md`（+ 本机配置） |
| `AGENTS.local.example.md` | 本机配置模板（复制为不入库的 `AGENTS.local.md`） |
| `ai/` | AI 开发资料唯一位置：流程 / 评审 / 术语（`glossary.md`） / 派活约束（`delegation.md`） / 文档模板（`templates/`） / Go 与前端规范 / 知识卡 / 技能 |
| `backend/` | Go 服务端：`cmd/{server,migrate}` + 物模型校验、产品/设备/遥测 HTTP API、业务库与时序库存储、内嵌双目录迁移 |
| `frontend/` | Vue 3 + Vite + TypeScript + ESLint：产品、设备、设备详情（编辑、模拟上报、最新与按时间范围/粒度查询历史遥测）、物模型查看与编辑（标准/自定义颜色区分、改名、新增、恢复模板） |
| `deploy/` | 全栈容器：Dockerfile、compose（TimescaleDB 实例含业务库与时序库 → migrate → server → web）、`install.sh` |
| `docs/adr/` | 架构决策记录（标准库 HTTP、物模型内嵌、遥测存储、迁移策略、产品物模型 1:1、产品参数与多实例寻址、双库遥测与异步历史写入、产品物模型编辑与标准自定义标识） |
| `docs/tasks/` | 大改/多步骤任务目录：方案、任务书、任务台账、交付报告、交接（模板 `ai/templates/`） |
| `scripts/` | 自检、技能指针同步、迁移取号（`migration_number.py`）、前端规则扫描（`check-frontend-rules.py`）、端到端冒烟脚本 |
| `.claude/` `.agents/` `.codebuddy/` `.qoder/` `.workbuddy/` | 各 AI 工具的技能目录，只放指向 `ai/skills/` 的指针（由脚本生成） |
| `.github/workflows/ci.yml` | CI：AI 资产自检、后端（含真实 PG / TimescaleDB 集成测试与冒烟）、前端 lint + build |

`temp/` 不入库：AI 每完成一项可交付工作，按登记制在 `temp/logs/<YYYY-MM-DD>/<AI工具名>.md` 追加一行（类别 + 结论 + 证据），供事后回查；格式见 `ai/workflow.md`。

## 骨架系统：小型 IoT

- **物模型**（`backend/internal/thingmodel/specs/*.json`）：模块定义（`moduleId`）与模型定义（`modelId` + `moduleRefs` / `functionRefs`）两层；功能分 properties / telemetry / services / events，四类字段严格隔离，`fields` / `enums` 描述参数与枚举，名称必填 `zh-CN` / `en` / `th` 三语；模块声明实例规则 `SINGLE` / `PRODUCT_COUNT`，模型可声明 `productParams` 与 `actionCard`。定义随二进制内嵌，启动即全量校验，不合法阻止启动；内置模型（`env_sensor`、`screen`）只是创建产品用的**模板**。
- **产品与物模型一对一**：创建产品时按模板复制一份产品自有物模型快照（`iot_thing_model.definition`，`modelId = 产品编码`），此后产品与模板互不影响。产品参数按模型 `productParams` 校验后存 `iot_product.params`（JSONB），`PRODUCT_COUNT` 模块按产品参数展开实例（如 `outputCount=2` → `output:1`、`output:2`），上报与历史查询按实例规则寻址。产品物模型可在页面上改名显示名称、新增自定义模块与四类功能或恢复标准模板；`moduleId`/`identifier` 不可改，节点按 `origin: standard | custom` 用蓝/橙徽标区分。
- **数据**：业务库 `APP_DATABASE_URL` 存 `iot_product`（含 `params`）、`iot_thing_model`、`iot_device`（单父树 `parent_did`，`root_did` 为通讯根）、`iot_telemetry_latest`；时序库 `APP_TIMESERIES_URL`（TimescaleDB）存 `iot_telemetry_history` 超表（按天分块、7 天压缩、180 天保留）。历史在业务事务提交后异步写入（失败只记日志，不阻断上报）；值按类型分列（`enum/date → long_val`、`struct/array → json_val`、`text → str_val VARCHAR(1024)`）并按物模型 `specs` 校验。两库迁移脚本 `V*.sql` 各自内嵌在 `internal/migrate/sql/` 与 `internal/migrate/timeseries/`，由独立 `cmd/migrate` 依次执行，server 启动只校验版本；并行开发用 `scripts/migration_number.py` 取号登记（`docs/migrations.md`），两库共用全局唯一版本号。
- **接口**：`/healthz`、`/api/v1/thing-model-templates`、`/api/v1/products`（GET / POST / PATCH / DELETE、`{id}/thing-model`）、`/api/v1/devices`（GET / POST / PATCH / DELETE、`{id}/telemetry`、`{id}/telemetry/history`）。历史查询必填 `moduleInstance`、`identifier`、`from`、`to`（RFC3339，跨度 ≤31 天），可选 `interval` 为 `raw/5m/1h/1d`（不传按点数 ≤1000 自动选最细粒度，非数值类型只允许 `raw`），返回 `interval` 与 `points`（raw 带 `value`，降采样带 `avg/min/max`）。产品/设备 CRUD 完整，产品 `params` 支持创建与整体替换，删除被引用返回 409 `conflict`；错误统一 `{"error":{"code","message"}}`。
- **前端**：`/products`（模板下拉创建含产品参数、编辑含 `params`、删除）、`/devices`（登记 + 删除）、`/devices/:id`（改名称与启停、删除、按 `expandedInstances` 生成多实例遥测模拟上报表单、最新遥测、按时间范围与粒度查询历史遥测）、`/thing-models`（按产品查看物模型快照、产品参数、动作卡片、实例规则与四类功能）。

## 快速开始

### 一条命令起全栈（Docker）

```bash
./deploy/install.sh up     # db → migrate → server → web
# 前端 http://localhost:8088 ，后端 http://localhost:8080/healthz
./deploy/install.sh down   # 停止（保留数据卷）
```

### 本机开发

```bash
# 1. 准备 TimescaleDB（docker 或本机 PG + TimescaleDB，建业务库 app 与时序库 app_timeseries）
docker compose -f deploy/docker-compose.yml up -d db

# 2. 迁移 + 启动后端（:8080，启动前会校验两库迁移是否最新）
cd backend
export APP_DATABASE_URL='postgres://postgres:postgres@localhost:5432/app?sslmode=disable'
export APP_TIMESERIES_URL='postgres://postgres:postgres@localhost:5432/app_timeseries?sslmode=disable'
go run ./cmd/migrate
go run ./cmd/server

# 3. 前端（:5173，/api 代理到 :8080）
cd frontend
npm install
npm run dev
```

### 自检与验证

```bash
cd backend && gofmt -l . && go vet ./... && go test ./...
cd frontend && npm run lint && npm run build
python scripts/check-ai-assets.py
python scripts/sync_skill_pointers.py
python scripts/check-frontend-rules.py
BASE_URL=http://localhost:8080 bash scripts/smoke.sh   # 服务运行时
```

有真实测试库时可跑集成测试（会清空两个库的 public schema）：同时设 `TEST_DATABASE_URL`（业务库）与 `TEST_TIMESERIES_URL`（TimescaleDB 时序库）再 `go test -p 1 ./...`。
完整命令、环境变量与测试口径见 `ai/knowledge/build-and-run.md` 与 `ai/knowledge/deploy.md`。

## 用它开新项目

1. 复制 `AGENTS.md`、`SOUL.md`、`CLAUDE.md`、`AGENTS.local.example.md`、`ai/`、`scripts/`、`docs/adr/`、`docs/tasks/` 到新仓库根目录（可选保留 `backend/`、`frontend/`、`deploy/` 骨架与 `.claude/.agents/...` 指针目录）。
2. 改 `AGENTS.md` 的命令与 `ai/conventions.md` 的项目约束，重写 `ai/knowledge/`：删掉不属于新项目的卡片，在 `INDEX.md` 重新登记，ADR 按新项目的实际取舍重写。
3. 增删技能只改 `ai/skills/`，然后跑 `python scripts/sync_skill_pointers.py --fix` 刷新各工具目录指针。
4. 本机配置复制 `AGENTS.local.example.md` → `AGENTS.local.md`（不入库）；跑 `python scripts/check-ai-assets.py` 确认无内部词残留。

## 设计原则

- **小入口 + 渐进式披露**：开工只读 `AGENTS.md`、`SOUL.md`、`ai/README.md`，其余按关键词检索命中后再读。
- **原则与流程分离**：`SOUL.md` 管取舍，`AGENTS.md` 管入口与红线。
- **规则与知识分开**：知识卡一主题一文件，索引可 grep；只写已验证的事实；新增规则要写清替代或合并对象。
- **单一权威**：技能正文只在 `ai/skills/`，其它工具目录只放指针；同一规则只维护一处。

## 来源与许可

本仓库许可见 [LICENSE](LICENSE)（MIT）。第三方技能保留各自许可：`ai/skills/grill-me-pro` 来自 Matt Pocock `mattpocock/skills`（MIT），`ai/skills/typescript`、`vue` 来自公开技能包，`ai/skills/ponytail` 原文件标注 MIT；`ai/skills/github` 为本仓库自写。
