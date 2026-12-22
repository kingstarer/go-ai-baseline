# 方案：最小可用 IoT 系统（完整 CRUD + 产品物模型 1:1）

> 状态：已完成并验证 ｜ 日期：2026-12-22 ｜ 关联 ADR：`docs/adr/0002`、`0003`、`0005`

## 0. 一句话结论

把骨架示例补成**最小可用、可作基线示范的 IoT 系统**：产品/设备管理页面增删改查完整，产品与物模型一对一（创建时从模板复制自有物模型快照），设备支持编辑、删除、模拟上报、最新与历史遥测查询，`history.mode` 0/1/2 落到写入层；代码规范、前后端与真实 PG 全链路自测通过。

## 1. 目标与范围

- 目标：产品 → 设备 → 物模型查看 → 上报遥测 → 最新/历史 → 编辑/删除，全流程在页面与接口上可完成；页面操作规则（CRUD 完整、操作列间距统一）写成规范与扫描脚本，后续开发不再复发。
- 做：
  - 数据表：新增 `iot_thing_model`（`product_id` 主键兼外键 `ON DELETE CASCADE`、`model_id` 唯一、`definition` JSONB），迁移 `V20261222_01__product_thing_model.sql`。
  - 物模型：内置 JSON 转为**模板**；`ExportModel(templateID, modelID)` 复制模型与引用模块，`LoadSnapshot(data)` 校验回读；`ModelDetail` 展开模块四类功能。
  - 产品：列表、创建（`templateId`）、编辑（名称/描述）、删除（有设备返回 409 `conflict`）、物模型详情接口。
  - 设备：列表、登记、详情、编辑（名称/生命周期状态）、删除（有子设备 409，遥测级联）、遥测上报、历史查询（过滤 + 上限 + 倒序）；历史写入按 `history.mode` 0/1/2 生效。
  - 前端：产品页创建/编辑/删除与物模型链接；设备页产品下拉 `名称（编码）`、物模型链接、删除；设备详情页编辑/删除/模拟上报/历史遥测（按遥测项过滤）；新增物模型页按产品查看快照。
  - 规范：`ai/conventions.md` 增加「数据管理页面（增删改查完整）」与 `.row-actions` 操作列容器；`ai/review.md` 加必查项；`scripts/check-frontend-rules.py` 扫描表格操作列与 `.row-actions` 样式，并接入 CI 与自检。
  - 同步知识卡、术语表、ADR（新增 0005，更新 0002）、README、任务记录、`scripts/smoke.sh`。
- 本轮不做：分页游标、鉴权、properties/services/events 的读写接口、历史曲线图、在线编辑产品物模型、`PRODUCT_COUNT` 多实例寻址。

## 2. 现状与影响面

- 起点（`ac7b450`）：物模型内嵌且按 `modelId` 共享、产品只读、设备不能编辑/删除、`history.mode` 未区分 1/2、无历史查询、前端只有列表与详情只读。
- 共享资源与调用方：
  - `iot.Store` 接口与实现：`store_pg.go`、`service_test.go:fakeStore`、`handlers_test.go:memStore`。
  - `iot.TelemetrySample` 增加 `History`；`CreateProduct`/`UpdateProduct`/`DeleteProduct`/`UpdateDevice`/`DeleteDevice` 签名扩展，三处测试 Store 同步。
  - `thingmodel.Registry` 新增快照导出/加载与详情展开，调用方 `iot.Service` 与 `thingmodel` 测试。
  - 路由表、前端路由与导航、`scripts/smoke.sh`、知识卡/术语/ADR/README。
- 保护性测试：既有 `thingmodel`、`iot`、`httpapi` 单测与 PG 集成测试在改动前通过；新增能力均补用例。

## 3. 方案

### 3.1 数据与存储

- 迁移只新增 `V20261222_01__product_thing_model.sql`；`V1__init.sql` 不改。`docs/migrations.md` 已登记。
- `CreateProduct` 事务内插入 `iot_product`（`model_id = code`）与 `iot_thing_model`（快照 JSON），唯一冲突翻译 `conflict`。
- `DeleteProduct` 依赖设备外键 `23503` 返回 `conflict`，成功删产品时快照级联删除；`DeleteDevice` 依赖子设备外键返回 `conflict`，成功时遥测级联删除；0 行返回 `*_not_found`。
- `SaveSamples` 事务内锁最新值行后按 `history.mode`：0 不写、1 值变化才写、2 距上条历史达 `intervalSeconds` 才写；最新值始终 upsert。
- `ListHistoryTelemetry` 动态条件 + 参数占位，`ORDER BY observed_at DESC, id DESC LIMIT`，解码与最新值共用。

### 3.2 接口与行为

- 路由：`GET /healthz`、`GET /api/v1/thing-model-templates`、`GET/POST/PATCH/DELETE /api/v1/products...`、`GET /api/v1/products/{id}/thing-model`、`GET/POST/PATCH/DELETE /api/v1/devices...`、`POST /api/v1/devices/{id}/telemetry`、`GET /api/v1/devices/{id}/telemetry/history`。
- 错误码：新增 `model_not_found`（404）；被引用 `conflict`（409）；目标不存在 `*_not_found`（404）；删除成功 204；错误体统一 `{"error":{"code","message"}}`。
- 校验在 `iot.Service`，HTTP 层只解析参数与映射状态码。

### 3.3 前端与交互

- `src/api/iot.ts` 封装全部新接口与类型；页面只通过 `iotApi` 调用。
- 表格操作列统一 `.row-actions`（`display:flex; align-items:center; gap:8px; white-space:nowrap`），删除均二次确认并展示后端错误信息。
- 物模型页按产品下拉选择（`?product=<id>`），展示来源模板、模块与遥测/属性/服务/事件及历史策略。

### 3.4 规范与扫描

- `ai/conventions.md` 新增 CRUD 完整与操作列容器两条；`ai/review.md` 列为 Vue 必查项。
- `scripts/check-frontend-rules.py`：扫描 `.vue` 中 `td` 内两个及以上可点击元素是否包在 `.row-actions`，并校验 `style.css` 定义 `.row-actions` 间距；接入 CI `assets` 与 README/AGENTS 自检清单。

## 4. 取舍、风险与兼容

- 产品与物模型改为一对一：多对一在示例中无明确场景且页面表达困难；代价是模板更新不影响已建产品，需要时新建产品（ADR-0005）。
- 删除采用数据库外键约束兜底 + 领域错误翻译，不在应用层重复先查后删。
- 并发首次写入同一遥测键的历史可能多一条，属已知边界；历史写入用行锁串行化同一键。
- 回退：代码与文档可按提交整体回退；数据库回退靠备份（迁移不提供 down）。

## 5. 验证与验收（真实动作）

| V# | 动作 | 期望结果 | 证据 |
|---|---|---|---|
| V1 | `cd backend && gofmt -l . && go vet ./... && go test ./...` | 全绿 | 命令输出 |
| V2 | `TEST_DATABASE_URL=... go test -p 1 -count=1 ./...` | 真实 PG 集成测试通过（含新表、级联删除、历史策略） | 命令输出 |
| V3 | 重建 `app` 库 → `go run ./cmd/migrate`（applied 2）→ 启动 `server` → `BASE_URL=http://localhost:8080 bash scripts/smoke.sh` | 12 步全过并输出 `smoke OK: full CRUD + thing model + telemetry history passed` | 命令输出 |
| V4 | 浏览器打开 `/products`、`/thing-models?product=<id>`、`/devices`、`/devices/<id>` | 页面渲染、下拉无重复项、操作列有间距、编辑/删除/历史/模拟上报可用 | Playwright 快照与截图 |
| V5 | `cd frontend && npm run lint && npm run build`；`python scripts/check-ai-assets.py`；`python scripts/sync_skill_pointers.py`；`python scripts/check-frontend-rules.py` | 均通过 | 命令输出 |

## 6. 待确认事项

- 无。

## 7. 评审记录

- 2026-12-22：用户直接指示实施并自测，未指定独立评审方；交付前按 `ai/review.md` 自查并在 `REPORT.md` 留验证证据。
