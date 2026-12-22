# 方案：物模型完整契约补齐（不裁剪原设计）

> 状态：已完成并验证 ｜ 日期：2026-12-22 ｜ 关联 ADR：`docs/adr/0002`、`0005`、`0006`

## 0. 一句话结论

按既有完整物模型契约恢复 Go 实现，不再简化：模块/模型两层加文件结构校验、四类功能字段隔离与三语、`fields` / `enums` 跨文件规则、模块实例规则 `SINGLE` / `PRODUCT_COUNT`、模型 `productParams` 与 `actionCard`、`functionRefs`、快照导出回读；新增 `iot_product.params` 承载产品参数并让 `PRODUCT_COUNT` 实例实际参与上报/历史寻址，同时保留设备多类功能与父子设备树既有设计。

## 1. 目标与范围

- 目标：`thingmodel` 加载校验与查询能力对齐完整契约（参考实现已存在），避免后续开发者发现"物模型缺这缺那"；文档、测试、示例模板同步。
- 做：
  - `thingmodel` 拆分 `types / instances / loader / catalog / productparams / thingmodel` 六个文件；完整校验链（文件结构 → 字典 → 产品参数定义 → 模块四类功能 → 模型引用与动作卡片）。
  - 实例规则：`Expand`、`Contains`、`ModuleOf`、`InstanceCount`；`SINGLE` / `PRODUCT_COUNT` 校验与规范十进制实例后缀。
  - `productParams` 定义校验 + 运行期 `ValidateProductParams`（未知键、必填缺省取 `default`、类型/范围/枚举/文本长度/数组）。
  - `actionCard` 校验（`key` 唯一、`priority` 正整数唯一并按升序输出、`service` 须为模型内服务、`waitForSuccess` 必填、`editor` 仅 `programPicker`、`preset` 键属于服务 `input`）。
  - 迁移 `V20261222_02__product_params.sql` 新增 `iot_product.params JSONB NOT NULL DEFAULT '{}'`；产品创建/更新校验参数，列表/详情返回 `params`。
  - 上报与历史过滤按 `LookupTelemetry(modelID, moduleInstance, identifier, params)` 做实例寻址；`ModelDetail` 输出 `functionRefs`、`productParams`、`actionCard` 与各模块 `expandedInstances`。
  - 示例物模型：重写 `module-device.json`（属性/遥测/服务/事件/字段/枚举齐全），新增 `module-output.json` 与 `model-screen.json`（`PRODUCT_COUNT` + `productParams` + `actionCard`）。
  - 前端：产品表单与列表支持 `params`；设备详情按 `expandedInstances` 渲染多实例上报与历史筛选，多实例遥测标签带实例前缀；物模型页展示 `productParams`、`actionCard`、实例规则与展开实例、取值来源列。
  - 测试：四包单测/集成测试补齐（约 70 个坏定义拒绝用例 + 1 个合法变体用例 + 多实例与产品参数端到端用例）；`scripts/smoke.sh` 扩为 15 步。
  - 文档：重写 `ai/knowledge/thing-model.md`（完整契约），同步 `iot-data-model.md`、`http-api.md`、`frontend.md`、`glossary.md`、`INDEX.md`、`README.md`、`frontend/AGENTS.md`，更新 ADR-0002/0005 并新增 ADR-0006。
- 本轮不做：properties/services/events 的独立读写、调用、订阅接口；在线编辑物模型快照；`sourceMode` 的运行期推导；`structRef` 的结构体校验；历史数据曲线图。

## 2. 现状与影响面

- 起点（`fc0f19f`）：Go `thingmodel` 只保留简化实现（仅 `SINGLE` 展开、`PRODUCT_COUNT` 仅声明校验、无 `productParams`/`actionCard`/`functionRefs`、字段隔离与三语规则不完整），与既有完整契约不一致；旧文档写成"`PRODUCT_COUNT` 只做了声明校验"。
- 共享资源与调用方：
  - `thingmodel.Registry` 方法与 `Function`/`Definition` 类型：`iot.Service`、`thingmodel_test.go`、`frontend/src/api/iot.ts`、`DeviceDetailView.vue`、`ThingModelsView.vue`。
  - `iot.Store` 接口 `UpdateProduct` 签名（增加 `params`）：`store_pg.go`、`service_test.go:fakeStore`、`handlers_test.go:memStore`。
  - `Product` 结构（增加 `Params`）：`store_pg.go`、`httpapi` 响应、前端 `Product` 类型与产品页。
  - 迁移脚本目录与 `docs/migrations.md` 登记表；`scripts/smoke.sh` 被 CI 调用。
- 已有测试保护：`thingmodel_test.go`、`iot/service_test.go`、`httpapi/handlers_test.go`、PG 集成测试在改造前通过；新增行为均补用例，关键逻辑做变异验证（临时改错断言后恢复）。

## 3. 方案

### 3.1 数据与存储

- 仅新增迁移 `V20261222_02__product_params.sql`（`ALTER TABLE iot_product ADD COLUMN params JSONB NOT NULL DEFAULT '{}'::jsonb`）；不改已发布脚本。取号登记到 `docs/migrations.md`。
- `iot_product.params` 存校验后的产品参数对象（不设专用列、不绑定具体机型字段）；`store_pg` 读写时 nil 归一为 `{}`。
- 迁移数由 2 变 3，集成测试与迁移断言同步（`iot_product.params` 为 JSONB 列）。

### 3.2 接口与行为

- `POST /api/v1/products` 增加可选 `params`，`PATCH /api/v1/products/{id}` 增加 `params`（整体替换并重新校验）；校验失败 400 `invalid_request`。
- 遥测上报与历史查询：`moduleInstance` 必须满足实例规则（`PRODUCT_COUNT` 规范十进制 `1..N`），否则 400 `unknown_telemetry`；类型仍为 `invalid_value`。
- `GET /api/v1/products/{id}/thing-model` 响应增加 `functionRefs`、`productParams`、`actionCard`，模块增加 `instances` 与 `expandedInstances`。
- `GET /api/v1/thing-model-templates` 摘要增加 `productParams`，遥测按默认参数展开 `moduleInstance`。

### 3.3 前端与交互

- 产品页：模板下拉提示 `productParams`，新增/编辑 `params` JSON 输入（只校验 JSON 对象语法），列表新增"产品参数"列。
- 设备详情：`expandedInstances` 驱动模拟上报表单与历史筛选（多实例标注 `名称（output:1）` 并以完整实例名请求）；最新/历史列表的遥测标签对多实例显示 `名称（output:2.brightness）`。
- 物模型页：展示产品参数表、动作卡片表、模块实例规则与展开实例；遥测表加"来源"列，属性表加"取值来源"列（含 `paramKey`）。

### 3.4 校验与异常

- 物模型校验全部集中在 `thingmodel/loader.go` 与 `productparams.go`，加载失败直接阻止服务启动（内置模板）；产品快照回读复用同一 `build`（`modelId` 命名正则例外）。
- 产品参数校验在 `iot.Service`（创建与更新），错误码 `invalid_request`；实例不匹配 `unknown_telemetry`。

## 4. 取舍、风险与兼容

- 以参考契约与 `temp/ref/*.java` 逐项核对校验点，不自行增删规则；`text` 长度按 Unicode 字符数（Go rune）而非 UTF-16 单元，属等价更严格口径。
- 产品参数存 JSONB 而非建列：实例数等参数因模型而异，避免 per-model 迁移；代价是无法在 SQL 层直接按参数筛选，实例寻址在应用层完成。
- 产品参数收缩（如 `outputCount` 2 → 1）后旧实例地址立即被拒绝，已有历史保留（ADR-0006 已记录）。
- 兼容：`schemaVersion` 接受 `1` 与 `"1"`；旧产品快照（`env_sensor` 产品）在新代码下仍可加载：内置 `module-device` 已补齐属性/服务/事件/字段/枚举，旧快照若引用旧版模块则按其自身 `definition` 校验（旧定义只含当时功能，仍合法）。

## 5. 验证与验收（真实动作）

| V# | 动作 | 期望结果 | 证据 |
|---|---|---|---|
| V1 | `cd backend && gofmt -l . && go vet ./... && go test ./...` | 全绿 | 命令输出 |
| V2 | `TEST_DATABASE_URL='postgres://postgres@127.0.0.1:55432/app_test?sslmode=disable' go test -p 1 -count=1 ./...` | 四包 ok（含新迁移列、多实例上报/历史、产品参数校验） | 命令输出 |
| V3 | 重建 `app` → `APP_DATABASE_URL=... go run ./cmd/migrate`（applied 3）→ 启动 `server` → `BASE_URL=http://localhost:8080 bash scripts/smoke.sh` | 15 步通过，输出 `smoke OK: full CRUD + thing model contract + multi-instance addressing + telemetry history passed` | 命令输出 |
| V4 | 浏览器打开 `/products`、`/thing-models?product=<screen产品id>`、`/devices/<screen设备id>`；表单上报 `output:2` 并筛选历史 | 产品参数列与模板下拉含 `screen`；物模型页展示 `productParams`/`actionCard`/`PRODUCT_COUNT` 展开 `output:1、output:2`；设备页展示 `output:1`/`output:2` 两套表单并成功上报，标签与历史筛选带实例前缀 | Playwright 快照 `smoke-products-snapshot.yml`、`smoke-thing-models-snapshot.yml`、`smoke-device-detail-after.yml`、`smoke-device-detail-filtered.yml` |
| V5 | `cd frontend && npm run lint && npm run build`；`python scripts/check-ai-assets.py`；`python scripts/sync_skill_pointers.py`；`python scripts/check-frontend-rules.py`；`python scripts/migration_number.py check V20261222_02` | 均通过 | 命令输出 |

## 6. 待确认事项

- 无。用户明确要求不得裁剪原物模型设计（含设备多功能与父子设备树）。

## 7. 评审记录

- 2026-12-22：用户直接指示"纠正错误、不要随便裁剪"，未指定独立评审方；交付前按 `ai/review.md` 自查并留存验证证据。
