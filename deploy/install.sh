#!/usr/bin/env bash
# 部署入口：用 docker compose 管理全栈（db / migrate / server / web）。
#
# 用法（在任意目录执行）：
#   bash deploy/install.sh up        构建镜像并启动全栈（首次会自动生成 deploy/.env）
#   bash deploy/install.sh down      停止并移除容器（保留数据卷 pgdata）
#   bash deploy/install.sh ps        查看服务状态
#   bash deploy/install.sh logs [服务]  跟踪日志
#   bash deploy/install.sh migrate   单独重跑迁移（幂等，已是最新则 applied=0）
#   bash deploy/install.sh restart   重启服务
#
# 前提：已安装 Docker 与 Docker Compose v2，首次生成本机配置使用 OpenSSL。
set -euo pipefail

cd "$(dirname "$0")"

if ! docker compose version >/dev/null 2>&1; then
  echo "需要 Docker Compose v2（docker compose version 失败），请先安装 Docker" >&2
  exit 1
fi

if [ ! -f .env ]; then
  umask 077
  db_password=$(openssl rand -hex 24)
  demo_password=$(openssl rand -hex 16)
  # 生成本地随机值，外部提供的变量按 Compose 优先级覆盖。配置不作为 shell 脚本执行。
  temp_env=$(mktemp .env.XXXXXX)
  trap 'rm -f "$temp_env"' EXIT
  while IFS= read -r line; do
    case "$line" in
      POSTGRES_PASSWORD=*) line="POSTGRES_PASSWORD=$db_password" ;;
      APP_DEMO_PASSWORD=*) line="APP_DEMO_PASSWORD=$demo_password" ;;
    esac
    printf '%s\n' "$line"
  done < .env.example > "$temp_env"
  mv "$temp_env" .env
  echo "已生成 deploy/.env，请在本机查看演示登录配置"
fi

cmd="${1:-up}"
shift || true

case "$cmd" in
  up)
    docker compose up -d --build
    echo "启动完成："
    docker compose port web 80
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
