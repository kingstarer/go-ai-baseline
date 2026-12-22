#!/usr/bin/env bash
# 部署入口：用 docker compose 管理全栈（db / migrate / server / web）。
#
# 用法（在任意目录执行）：
#   ./deploy/install.sh up        构建镜像并启动全栈（首次会自动生成 deploy/.env）
#   ./deploy/install.sh down      停止并移除容器（保留数据卷 pgdata）
#   ./deploy/install.sh ps        查看服务状态
#   ./deploy/install.sh logs [服务]  跟踪日志
#   ./deploy/install.sh migrate   单独重跑迁移（幂等，已是最新则 applied=0）
#   ./deploy/install.sh restart   重启服务
#
# 前提：已安装 Docker 与 Docker Compose v2（`docker compose version` 可用）。
set -euo pipefail

cd "$(dirname "$0")"

if ! docker compose version >/dev/null 2>&1; then
  echo "需要 Docker Compose v2（docker compose version 失败），请先安装 Docker" >&2
  exit 1
fi

if [ ! -f .env ]; then
  cp .env.example .env
  echo "已从 .env.example 生成 deploy/.env"
fi
set -a
# shellcheck disable=SC1091
. ./.env
set +a

cmd="${1:-up}"
shift || true

case "$cmd" in
  up)
    docker compose up -d --build
    echo "启动完成："
    echo "  前端  http://localhost:${WEB_PORT:-8088}"
    echo "  后端  http://localhost:8080/healthz"
    ;;
  down)    docker compose down ;;
  ps)      docker compose ps ;;
  logs)    docker compose logs -f "$@" ;;
  migrate) docker compose run --rm migrate ;;
  restart) docker compose restart ;;
  *)
    echo "用法: $0 {up|down|ps|logs|migrate|restart}" >&2
    exit 2
    ;;
esac
