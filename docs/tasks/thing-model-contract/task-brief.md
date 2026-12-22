# 任务书：物模型完整契约补齐（不裁剪原设计）

> 派活方：用户 ｜ 执行方：主线 AI（本会话） ｜ 分支与工作区：`main` / `D:/code/go-ai-baseline` ｜ 日期：2026-12-22
> 当前状态：2026-12-22 已完成并验证

## 1. 开工必读

- 根 `AGENTS.md`、`SOUL.md`、`ai/README.md`；按关键词检索 `ai/knowledge/INDEX.md`；改子目录前读 `backend/AGENTS.md`、`frontend/AGENTS.md`。
- 本任务专属资料：`docs/tasks/thing-model-contract/plan.md`、`docs/adr/0002-*.md`、`0005-*.md`、`0006-*.md`、`ai/knowledge/{thing-model,iot-data-model,http-api,frontend}.md`。
- 参考实现临时副本在 `temp/ref/`（不入库），用于逐项核对校验点。

## 2. 背景与已定决策

- 起点（`fc0f19f`）：Go `thingmodel` 为简化实现（仅 `SINGLE`、`PRODUCT_COUNT` 只声明不寻址、无 `productParams` / `actionCard` / `functionRefs`、字段隔离规则不全），与既有完整物模型契约不一致；旧知识卡与 ADR-0002 写成"`PRODUCT_COUNT` 只做了声明校验"。
- 已定决策（照做，不重议）：**完整保留并实现既有物模型设计，不裁剪**；设备多功能（四类功能）与父子设备树（`parent_did` / `root_did`）保持既有设计；产品与物模型 1:1（ADR-0005）；产品参数落 `iot_product.params` 并用于 `PRODUCT_COUNT` 寻址（ADR-0006）。

## 3. 要做的事（R#）

| R# | 做什么 | 为什么 |
|---|---|---|
| R1 | `thingmodel` 重写为完整契约：`types.go` / `instances.go` / `loader.go` / `catalog.go` / `productparams.go` / `thingmodel.go` | 加载校验、实例展开、产品参数、动作卡片、快照导出回读 |
| R2 | `iot` 层产品参数读写与实例寻址：`Product.Params`、`CreateProductInput.Params`、`UpdateProductInput.Params`、`Store.UpdateProduct` 签名、`LookupTelemetry` 调用 | 让 `PRODUCT_COUNT` 实际生效 |
| R3 | 迁移 `V20261222_02__product_params.sql` 与 `docs/migrations.md` 登记 | `iot_product.params` 持久化 |
| R4 | 示例物模型：重写 `module-device.json`，新增 `module-output.json`、`model-screen.json` | 演示多功能模块、`PRODUCT_COUNT`、`productParams`、`actionCard` |
| R5 | 测试：`thingmodel_test.go` 全量重写（坏定义拒绝用例 + 合法变体）；`iot` / `httpapi` / PG 集成测试补产品参数与多实例寻址；迁移数断言 | 防回归、证明规则生效 |
| R6 | 前端：`api/iot.ts`、`ProductsView`、`DeviceDetailView`、`ThingModelsView` 支持 `params` 与多实例展开/标签/筛选 | 页面可用且多实例可区分 |
| R7 | 文档与验证：重写 `thing-model.md`，同步知识卡/术语/INDEX/README/AGENTS，更新 ADR-0002/0005、新增 ADR-0006，重写 `scripts/smoke.sh` 15 步，起服务与浏览器实测，任务记录与工作日志 | 单一权威同步与交付证据 |

## 4. 影响面清单

| 受影响资源 / 调用方 | 谁在用 | 已有测试保护 | 需补保护性测试？ |
|---|---|---|---|
| `thingmodel.Registry` / `Definition` / `Function` 类型 | `iot.Service`、前端类型、`thingmodel_test.go` | `thingmodel_test.go`（重写后覆盖更全） | 是 |
| `iot.Store.UpdateProduct`、`Product` | `store_pg.go`、`service_test.go:fakeStore`、`handlers_test.go:memStore` | 三处编译期约束 + 单测/集成测试 | 是（同步签名并补用例） |
| `device-detail` 页面遥测标签 | 设备详情页最新/历史表 | 浏览器实测 | 是（多实例标签带前缀） |
| `scripts/smoke.sh` | CI 冒烟 | 本地 15 步运行 | 重写 |
| 迁移登记表、ADR 索引、知识卡索引 | `check-ai-assets.py` | 自检脚本 | 更新后跑自检 |

## 5. 边界与授权

- 可改范围：`backend/internal/{thingmodel,iot,httpapi,migrate}`、`frontend/src`、`scripts/smoke.sh`、`ai/knowledge/`、`ai/glossary.md`、`frontend/AGENTS.md`、`README.md`、`docs/adr/`、`docs/migrations.md`、`docs/tasks/thing-model-contract/`、`docs/tasks/minimal-iot/`（如需引用）。
- 不可改：`V1__init.sql`、`V20261222_01__product_thing_model.sql`（已发布）、`deploy/`、技能正文与指针、无关文件。
- 需先确认的操作：无（仅本地临时 PG 与本地服务）。
- 分支 / 提交权限：在 `main` 上按文件精确提交。
- 迁移版本号：`V20261222_02`（已通过 `migration_number.py` 取号并 check 通过）。

## 6. 验收（V#，真实动作）

| V# | 命令 / 操作 | 期望结果 |
|---|---|---|
| V1 | `cd backend && gofmt -l . && go vet ./... && go test ./...` | 全绿 |
| V2 | `TEST_DATABASE_URL=... go test -p 1 -count=1 ./...` | 四包 ok |
| V3 | 重建 `app` → `go run ./cmd/migrate`（applied 3）→ 启动 `server` → `BASE_URL=http://localhost:8080 bash scripts/smoke.sh` | 15 步通过并输出 `smoke OK` |
| V4 | 浏览器打开 `/products`、`/thing-models?product=<id>`、`/devices/<id>`，模拟上报 `output:2` 并筛选历史 | 页面渲染完整、多实例表单与标签正确 |
| V5 | `cd frontend && npm run lint && npm run build`；`python scripts/check-ai-assets.py`；`python scripts/sync_skill_pointers.py`；`python scripts/check-frontend-rules.py`；`python scripts/migration_number.py check V20261222_02` | 均通过 |

## 7. 交付物

- 代码、迁移与上述文档改动；`docs/tasks/thing-model-contract/task-ledger.md`（原地更新状态）、`REPORT.md`；工作日志 `temp/logs/2026-12-22/WorkBuddy.md` 追加。

## 8. 变更记录

| 日期 | 变更 | 原因 |
|---|---|---|
| 2026-12-22 | 初始版本 | 用户指示纠正简化实现、按完整物模型设计补齐 |
