# 容器化与部署

## 组成

| 文件 | 作用 |
|---|---|
| `backend/Dockerfile` | 多阶段：`golang:1.23-alpine` 编译静态二进制 `/app/server`、`/app/migrate` → `alpine:3.20` 运行（非 root 用户 app） |
| `frontend/Dockerfile` + `frontend/nginx.conf` | `node:22-alpine` 构建 → `nginx:1.27-alpine`；`/api/` 与 `/healthz` 反代到 `server:8080`，其他路径回退 `/index.html`（SPA） |
| `deploy/docker-compose.yml` | 服务：`db`（`timescale/timescaledb:2.32.3-pg18`，含业务库 `app` 与时序库 `app_timeseries`，healthcheck）→ `migrate`（一次性，完成后退出）→ `server`（等 migrate 成功）→ `web` |
| `deploy/db-init/01-create-timeseries-db.sql` | 容器首次初始化时在 `POSTGRES_DB=app` 之外建 `app_timeseries`（挂载到 `/docker-entrypoint-initdb.d`） |
| `deploy/.env.example` | `WEB_PORT`(默认 8088)、`APP_LOG_LEVEL`、`APP_CORS_ORIGINS`；复制为 `deploy/.env`（不入库） |
| `deploy/install.sh` | 入口脚本：`up / down / ps / logs [服务] / migrate / restart` |

## 常用命令

```bash
./deploy/install.sh up        # 构建并启动全栈；前端 http://localhost:8088，后端 :8080
./deploy/install.sh migrate   # 单独重跑迁移（幂等）
./deploy/install.sh logs server
./deploy/install.sh down      # 停止并移除容器，保留数据卷 pgdata

docker compose -f deploy/docker-compose.yml up -d db   # 只起数据库给本机 go run / npm run dev 用
```

## 约定

- 迁移 SQL 与物模型 JSON 通过 `go:embed` 编进二进制，镜像不挂源码、不带 `.env`。
- compose 中两库连接串固定为同一个 TimescaleDB 容器的 `app`（业务库）与 `app_timeseries`（时序库）：`postgres://postgres:postgres@db:5432/app?sslmode=disable`、`postgres://postgres:postgres@db:5432/app_timeseries?sslmode=disable`（仅本地/演示）；正式环境用 `APP_DATABASE_URL` 与 `APP_TIMESERIES_URL` 覆盖。
- 浏览器经 web 的 nginx 同源访问 `/api`，不需要 CORS；`APP_CORS_ORIGINS` 只影响直连 8080 的请求。
- 本仓库没有 Docker 的开发机只验证到 Dockerfile / compose 文本与脚本语法（`bash -n`）；镜像构建与容器启动需在有 Docker 的机器或 CI 上确认。
