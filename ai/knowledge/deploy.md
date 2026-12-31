# 容器化与部署

## 组成

| 文件 | 作用 |
|---|---|
| `backend/Dockerfile` | 多阶段：`golang:1.23-alpine` 编译静态二进制 `/app/server`、`/app/migrate` → `alpine:3.20` 运行（非 root 用户 app） |
| `frontend/Dockerfile` + `frontend/nginx.conf` | `node:22-alpine` 构建 → `nginx:1.27-alpine`；`/api/` 与 `/healthz` 反代到 `server:8080`，其他路径回退 `/index.html`（SPA） |
| `deploy/docker-compose.yml` | 服务：`db`（`timescale/timescaledb:2.32.3-pg18`，含业务库 `app` 与时序库 `app_timeseries`，healthcheck）→ `migrate`（一次性，完成后退出）→ `server`（等 migrate 成功）→ `web` |
| `deploy/db-init/01-create-timeseries-db.sql` | 容器首次初始化时在 `POSTGRES_DB=app` 之外建 `app_timeseries`（挂载到 `/docker-entrypoint-initdb.d`） |
| `deploy/.env.example` | `POSTGRES_PASSWORD`、`APP_DEMO_PASSWORD`、`WEB_PORT`(默认 8088)、`APP_LOG_LEVEL`、`APP_CORS_ORIGINS`；复制为 `deploy/.env`（不入库） |
| `deploy/install.sh` | 入口脚本：`up / down / ps / logs [服务] / migrate / restart` |

首次 `bash deploy/install.sh up` 需要 OpenSSL。脚本通过本机随机源生成 `deploy/.env`（已有文件沿用），由 Compose 加载。数据库使用 `POSTGRES_PASSWORD`，两个 Go 入口用 `PGPASSWORD` 连接。演示或管理员口令只交给迁移服务。外部同名环境变量优先于文件。直接运行 Compose 前先准备 `deploy/.env`，至少配置数据库口令。映射端口默认只绑定本机回环地址。

## 常用命令

```bash
bash deploy/install.sh up        # 构建并启动全栈；前端 http://localhost:8088，后端 :8080
bash deploy/install.sh migrate   # 单独重跑迁移（幂等）
bash deploy/install.sh logs server
bash deploy/install.sh down      # 停止并移除容器，保留数据卷 pgdata

docker compose -f deploy/docker-compose.yml up -d db   # 只起数据库给本机 go run / npm run dev 用
```

## 约定

- 迁移 SQL 与物模型 JSON 通过 `go:embed` 编进二进制，镜像不挂源码、不带 `.env`。
- compose 中两库连接串固定为同一个 TimescaleDB 容器的 `app`（业务库）与 `app_timeseries`（时序库）：`postgres://postgres@db:5432/app?sslmode=disable`、`postgres://postgres@db:5432/app_timeseries?sslmode=disable`（仅本地/演示）。独立运行 Go 时用 `APP_DATABASE_URL` 与 `APP_TIMESERIES_URL` 覆盖。
- 浏览器经 web 的 nginx 同源访问 `/api`，不需要 CORS；`APP_CORS_ORIGINS` 只影响直连 8080 的请求。
- 首装核对 `docker compose -f deploy/docker-compose.yml ps -a` 中迁移任务退出码、健康端点与登录。启用演示时再按[本地冒烟](build-and-run.md)验证真实回读。
