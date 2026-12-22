# 交付报告：物模型完整契约补齐（不裁剪原设计）

> 方案 / 任务书：`docs/tasks/thing-model-contract/plan.md`、`task-brief.md` ｜ 日期：2026-12-22 ｜ 分支：`main`（按主题分提交）

## 结论（一句话）

已按完整物模型契约恢复 Go 实现并补齐配套：模块/模型文件结构校验、四类功能字段隔离与三语、`fields` / `enums` 跨文件规则、`SINGLE` / `PRODUCT_COUNT` 实例规则、`productParams` 与 `iot_product.params`、`actionCard`、`functionRefs`、快照导出回读与运行期产品参数校验/多实例寻址；设备多类功能与父子设备树设计保持不变。四包单测/真实 PG 集成测试/15 步冒烟/浏览器三页实测/仓库自检全部通过。

## V# 验收结果

| V# | 结果 | 证据 |
|---|---|---|
| V1 | 通过 | `gofmt -l .` 无输出、`go vet ./...` 通过、`go test ./...` 四包 ok（`httpapi`、`iot`、`migrate`、`thingmodel`） |
| V2 | 通过 | `TEST_DATABASE_URL='postgres://postgres@127.0.0.1:55432/app_test?sslmode=disable' go test -p 1 -count=1 ./...` 四包 ok（含新迁移列、多实例上报/历史、产品参数校验） |
| V3 | 通过 | 重建 `app` → `go run ./cmd/migrate` 输出 `migrations finished applied:3` → 启动 `server` → `BASE_URL=http://localhost:8080 bash scripts/smoke.sh` 15 步通过：`smoke OK: full CRUD + thing model contract + multi-instance addressing + telemetry history passed` |
| V4 | 通过 | Playwright 打开 `/products`（模板下拉含 `环境传感器（env_sensor）`/`显示屏（screen）`、列表有“产品参数”列展示 `{"mediaFormats":["image","video"],"outputCount":2}`）、`/thing-models?product=3`（`productParams` 表、`actionCard` 表、`output` 模块 `PRODUCT_COUNT · min 1 · max 4 · 计数参数 outputCount`、`展开实例：output:1、output:2`）、`/devices/3`（`output:1`/`output:2` 两套模拟上报项；实际上报 `output:2` 的 `screen_state=1`/`brightness=66` 返回“已写入 3 项遥测”；最新/历史标签显示 `亮度（output:2.brightness）`；历史筛选 `亮度（output:2）` 后仅剩 1 条）；快照 `.playwright-mcp/smoke-products-snapshot.yml`、`smoke-thing-models-snapshot.yml`、`smoke-device-detail-after.yml`、`smoke-device-detail-filtered.yml`（工作区） |
| V5 | 通过 | `npm run lint` 0 错误、`npm run build` 成功（`built in 702ms`）；`check-ai-assets.py` 全过（知识卡 7 张、ADR 6 篇、迁移 3 个）；`sync_skill_pointers.py` 一致；`check-frontend-rules.py` 通过；`migration_number.py check V20261222_02` 通过 |

## 改动清单

| 文件 / 目录 | 改动摘要 |
|---|---|
| `backend/internal/thingmodel/` | 拆分为 `types.go`、`instances.go`、`loader.go`、`catalog.go`、`productparams.go`、`thingmodel.go`；完整加载校验链、实例展开/匹配、产品参数定义与运行期校验、动作卡片、`functionRefs`、`ModelDetail`/`ModelSummaries`/`LookupTelemetry`、`ExportModel`/`LoadSnapshot` |
| `backend/internal/thingmodel/specs/` | 重写 `module-device.json`（属性/遥测/服务/事件/字段/枚举）；新增 `module-output.json`（`PRODUCT_COUNT`）、`model-screen.json`（`productParams` + `actionCard`） |
| `backend/internal/iot/` | `Product.Params`、`CreateProductInput/UpdateProductInput.Params`、`Store.UpdateProduct` 增加 params、`ModelDetail`/`ReportTelemetry`/`HistoryTelemetry` 按产品参数调用 `LookupTelemetry` |
| `backend/internal/migrate/sql/V20261222_02__product_params.sql` | 新增 `iot_product.params JSONB NOT NULL DEFAULT '{}'::jsonb` |
| `backend/internal/{thingmodel,iot,httpapi,migrate}/**_test.go` | 坏定义拒绝用例（约 70 个）+ 合法变体、多实例上报/历史、产品参数校验、迁移列断言 |
| `frontend/src/api/iot.ts`、`ProductsView.vue`、`DeviceDetailView.vue`、`ThingModelsView.vue` | 类型与新字段；产品参数输入/列；多实例展开、标签前缀与历史筛选；物模型页产品参数/动作卡片/实例规则/来源列 |
| `scripts/smoke.sh` | 扩为 15 步：`screen` 模板 + 产品参数 + `output:2` 上报 + `output:3`/`output:01` 拒绝 + 历史过滤 + 参数收缩后拒绝 + 非法参数拒绝 + 删除约束 |
| `ai/knowledge/{thing-model,iot-data-model,http-api,frontend,INDEX}.md`、`ai/glossary.md` | 重写完整物模型契约、产品参数与多实例寻址、接口/页面/术语/索引同步 |
| `docs/adr/0002`、`0005`、新增 `0006-产品参数列与多实例寻址.md`、`docs/adr/README.md` | 移除"`PRODUCT_COUNT` 只做声明校验"过时边界；记录产品参数列与多实例寻址决策 |
| `README.md`、`frontend/AGENTS.md` | 示例能力、页面与模拟上报约定同步 |
| `docs/migrations.md` | 登记 `V20261222_02` 并流转为「已合入」 |
| `docs/tasks/thing-model-contract/` | 方案、任务书、台账、本报告 |

## 测试执行记录

- `cd backend && gofmt -l . && go vet ./... && go test ./...`：通过。
- `TEST_DATABASE_URL='postgres://postgres@127.0.0.1:55432/app_test?sslmode=disable' go test -p 1 -count=1 ./...`：四包 ok。
- 重建 `app`/`app_test` → `APP_DATABASE_URL='postgres://postgres@127.0.0.1:55432/app?sslmode=disable' go run ./cmd/migrate`：`applied:3`。
- `BASE_URL=http://localhost:8080 bash scripts/smoke.sh`：15 步全部通过（退出码 0）。
- `cd frontend && npm run lint`、`npm run build`：通过。
- 自检：`check-ai-assets.py` 全部通过；`sync_skill_pointers.py` 一致；`check-frontend-rules.py` 通过；`migration_number.py check V20261222_02` 通过。

## 未验项与边界

- **设计边界（非未验证）**：`sourceMode`、`mandatory` 与 `specs` 的 `step` / `structRef` 等只做声明校验并透传——属性读写、服务调用、事件订阅在基线中本就没有接口（本轮范围外）；声明合法性已有测试覆盖（`TestLoadRejectsBadDefinitions` 覆盖缺失/非法 `sourceMode`、服务带 `mandatory`、非法 `specs.ref`；`TestLoadAcceptsValidVariants` 覆盖合法声明）。
- **已补测**：收缩 `outputCount` 2 → 1 后，旧实例 `output:2` 上报 400 `unknown_telemetry`；不带过滤查历史仍可见已写入的 `output:2` 记录，带 `output:2` 过滤查历史返回 400 `unknown_telemetry`（已写入 ADR-0006 与 `iot-data-model.md`）。
- **Docker 全栈容器**：本机未安装 `docker`（`docker: command not found`），无法执行 `./deploy/install.sh up`；本轮未改 `deploy/`，CI/本地已执行同名迁移、后端、前端与冒烟步骤。
- **GitHub 远端 CI**：仓库未配置 git remote（`git remote -v` 为空），工作流不会触发；`.github/workflows/ci.yml` 中的命令已在本地逐项执行通过。
- **并发首次写入同一遥测键可能多写历史**：来自 `SaveSamples` 先 `SELECT ... FOR UPDATE`（首次无行可锁）再 upsert、insert 的事务结构，属理论边界；本轮 16 并发实测 `history rows: 1` 未复现，保留为已知边界。
