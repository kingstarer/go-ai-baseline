# 构建、测试与本地运行

## 后端（`backend/`，Go 1.23+）

```bash
cd backend
gofmt -l .        # 应无输出
go vet ./...
go build ./...    # 产出 cmd/server 与 cmd/migrate
go test ./...
```

迁移与启动（需要 PostgreSQL + TimescaleDB；需同时准备业务库 `app` 与时序库 `app_timeseries`；server 启动前必须先迁移）：

```bash
# 任选其一准备数据库：
docker compose -f ../deploy/docker-compose.yml up -d db
# 或用本机 PostgreSQL + TimescaleDB 建库 app 与 app_timeseries

export APP_DATABASE_URL='postgres://postgres:postgres@localhost:5432/app?sslmode=disable'
export APP_TIMESERIES_URL='postgres://postgres:postgres@localhost:5432/app_timeseries?sslmode=disable'
go run ./cmd/migrate   # 先业务库后时序库，各输出 businessApplied / timeseriesApplied
go run ./cmd/server
```

- 迁移独立执行，server 启动只做 `migrate.VerifyBusiness` / `VerifyTimeseries`（落后/被改动会启动失败并提示先跑迁移）；优雅退出会排空历史写入队列。
- 真实 PG / TimescaleDB 集成测试（会清空两个库的 `public` schema，只指向专用测试库）：
  `TEST_DATABASE_URL='postgres://postgres:postgres@localhost:5432/app_test?sslmode=disable' TEST_TIMESERIES_URL='postgres://postgres:postgres@localhost:5432/app_timeseries_test?sslmode=disable' go test -p 1 -count=1 ./...`
- 冒烟：服务起来后 `BASE_URL=http://localhost:8080 bash scripts/smoke.sh`（历史写入异步，脚本会轮询等待历史可见后断言 raw 与 5m 降采样）。

## 环境变量

| 变量 | 默认值 | 说明 |
|---|---|---|
| `APP_HTTP_ADDR` | `:8080` | 监听地址 |
| `APP_DATABASE_URL` | `postgres://postgres:postgres@localhost:5432/app?sslmode=disable` | 业务库连接串 |
| `APP_TIMESERIES_URL` | `postgres://postgres:postgres@localhost:5432/app_timeseries?sslmode=disable` | 时序库（TimescaleDB）连接串 |
| `APP_LOG_LEVEL` | `info` | `slog` 级别 |
| `APP_CORS_ORIGINS` | `http://localhost:5173` | 逗号分隔的跨域来源白名单 |

## 前端（`frontend/`，Vue 3 + Vite + TS）

```bash
cd frontend
npm install
npm run dev      # http://localhost:5173，/api 代理到 http://localhost:8080
npm run lint     # eslint .
npm run build    # vue-tsc --noEmit && vite build，产物 dist/
```

## 全栈容器

`./deploy/install.sh up` 一条命令起 `db → migrate → server → web`，详见 `ai/knowledge/deploy.md`。

## 仓库自检

```bash
python scripts/check-ai-assets.py      # 敏感词/技能/指针/知识卡/链接/迁移命名/ADR
python scripts/sync_skill_pointers.py  # 技能指针一致性（--fix 刷新）
python scripts/check-frontend-rules.py # 前端操作列 .row-actions 容器与样式规则
```

## 测试口径

- 单测不依赖真实数据库：`thingmodel` 测加载校验与值校验；`iot` 用 `fakeStore` + `fakeTimeseries`；`httpapi` 用 `memStore` + `memTimeseries` + `httptest`；`migrate` 单测覆盖版本排序与校验/乱序逻辑。
- 真实路径由 `TEST_DATABASE_URL` 与 `TEST_TIMESERIES_URL` 集成测试覆盖（`internal/migrate`、`internal/iot` 的 `integration_test.go`；后者用真实 TimescaleDB 验证超表、压缩/保留策略、异步历史写入、5m 聚合、raw 1000 点上限、删除设备后历史保留），CI 用 postgres + timescaledb 两个 service 执行；本地缺少对应环境变量时相关测试自动 skip。
