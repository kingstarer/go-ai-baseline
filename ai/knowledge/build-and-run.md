# 构建、测试与本地运行

[README 的空库启动步骤](../../README.md#从空库运行-iot-示例)适用于本地开发。容器入口和配置见[部署](deploy.md)。

## 后端与初始化

在 `backend/` 中用 Go 1.23+ 执行。`gofmt -l .` 应无输出。服务启动前需要两套迁移都成功，退出时排空异步历史队列。

```bash
gofmt -l .
go vet ./...
go build ./...
go test -count=1 ./...
go run ./cmd/migrate
go run ./cmd/server
```

| 变量 | 缺省值与用途 |
|---|---|
| `APP_HTTP_ADDR` | `:8080` |
| `APP_DATABASE_URL` | `postgres://postgres@localhost:5432/app?sslmode=disable` |
| `APP_TIMESERIES_URL` | `postgres://postgres@localhost:5432/app_timeseries?sslmode=disable`，需 TimescaleDB |
| `PGPASSWORD` | pgx 连接数据库使用的本机环境变量，连接串可省略口令 |
| `APP_LOG_LEVEL`、`APP_CORS_ORIGINS` | `info`、`http://localhost:5173`，多个来源用逗号分隔 |
| `APP_ADMIN_USERNAME`、`APP_ADMIN_PASSWORD` | 同时提供时在租户 1 首次创建管理员，用户名最多 64 个字符 |
| `APP_DEMO_PASSWORD` | 迁移命令读取。非空时在两个租户各建三种角色账号、五个产品和五台设备。演示账号名为 `admin`、`operator`、`viewer`。初始化口令最多 72 字节 |

空库先执行业务、时序迁移，再初始化身份和样例。重跑输出 `businessApplied=0`、`timeseriesApplied=0`，保留已有用户口令、停用状态和分配关系。引导管理员与演示账号同名冲突时账号初始化事务回滚。若只跑结构迁移，首次登录前补设初始化变量再运行迁移命令。

## 测试范围

- `go test ./...` 覆盖模型加载、协议模拟、业务与 HTTP 替身、迁移计划。真实集成测试依赖两个环境变量，缺少时对应测试跳过。检查 `-v` 输出里的实际执行情况。
- **专库**。集成测试清空两个库的 `public`。先创建两个隔离库，指定 `TEST_DATABASE_URL` 和 `TEST_TIMESERIES_URL`，例如分别指向同实例的 `app_test`、`app_timeseries_test`。执行 `go test -race -p 1 -count=1 -v ./...`。并发检查需要可用的 CGO 工具链，`-p 1` 使共用专库的测试包顺序运行。覆盖隔离、重复请求、回执晚到、事件回滚、时序聚合与双库恢复。
- **冒烟**。服务运行后，在仓库根的终端提供首次演示初始化时的 `APP_DEMO_PASSWORD`，执行 `BASE_URL=http://localhost:8080 bash scripts/smoke.sh`。需要 Python 3，亦可从根执行 `python scripts/smoke_iot.py`。脚本等待异步历史可见，检查 raw 与 5m 聚合，清理本次产品、设备并退出会话。历史、调用和事件遵循服务保留策略。
- **前端**。在 `frontend/` 用 Node.js 22 执行 `npm ci`、`npm run lint`、`node --test tests/http.test.mjs`、`npm run build`。开发用 `npm run dev`。
- **缺陷工具**。单独在 `tools/bugctl/` 用 Go 1.24+ 构建和跑[黑盒测试](../../tools/bugctl/README.md#开发验证)。

## 仓库自检

```bash
python scripts/check-ai-assets.py
python scripts/sync_skill_pointers.py
python scripts/check-frontend-rules.py
```

第一条检查敏感内容、知识卡、技能与指针、链接、迁移登记及决策索引。Git 工作树覆盖当前文件和未跟踪且未忽略的源码。扫描命中只报告位置与类型。本机可用 `AI_ASSET_FORBIDDEN_WORDS` 追加逗号分隔的私有词。历史提交、图片、二进制和忽略文件需要单独核对。指针有差异时按根约定使用 `--fix`。
