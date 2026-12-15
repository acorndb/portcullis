#!/usr/bin/env bash
#
# 本地一键启动 Portcullis 开发环境（macOS）
#
# 前置：
#   - Docker 已运行
#   - conf/dev/{serve.yaml,keyring.json,admin-password} 存在（随仓库提交）
#
# 做的事：
#   1. 确保 MySQL 元数据库容器 portcullis-mysql 在跑（首次启动自动应用 db/mysql/schema.sql）
#   2. 确保 Redis 容器 portcullis-redis 在跑（任务队列，:63790）
#   3. 按需编译后端（--build 或 bin 不存在时）
#   4. 后台启动 serve 并等待就绪
#   5. 前台启动 Vite（Ctrl-C 同时收掉 serve）
#
# 用法：
#   bash scripts/dev_up.sh              # 直接启动
#   bash scripts/dev_up.sh --build      # 先重新编译后端
#   PORTCULLIS_CONF_DIR=/path bash scripts/dev_up.sh
#
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

CONF_DIR="${PORTCULLIS_CONF_DIR:-$ROOT/conf/dev}"
# Logs only; configuration lives in conf/.
DEV_DIR="${PORTCULLIS_DEV_DIR:-$HOME/.portcullis-dev}"
BACKEND_ADDR="${PORTCULLIS_BACKEND_ADDR:-http://127.0.0.1:8080}"
REDIS_PORT="${PORTCULLIS_DEV_REDIS_PORT:-63790}"
DO_BUILD=0

for arg in "$@"; do
  case "$arg" in
    --build) DO_BUILD=1 ;;
    -h|--help) sed -n '2,22p' "$0"; exit 0 ;;
    *) echo "未知参数: $arg" >&2; exit 1 ;;
  esac
done

log()  { printf '\033[32m[portcullis]\033[0m %s\n' "$*"; }
fail() { printf '\033[31m[portcullis]\033[0m %s\n' "$*" >&2; exit 1; }

# Node 24 是 keg-only，必须显式加入 PATH；前端 engines 要求 >=24 <25
export PATH="/opt/homebrew/bin:/opt/homebrew/opt/node@24/bin:$PATH"

[[ -f "$CONF_DIR/serve.yaml" ]] || fail "缺少 $CONF_DIR/serve.yaml"
[[ -f "$CONF_DIR/keyring.json" ]] || fail "缺少 $CONF_DIR/keyring.json"
[[ -f "$CONF_DIR/admin-password" ]] || fail "缺少 $CONF_DIR/admin-password"
mkdir -p "$DEV_DIR"
command -v pnpm >/dev/null 2>&1 || fail "未找到 pnpm（执行: corepack enable && corepack prepare pnpm@10.20.0 --activate）"

# The keyring loader enforces 0400/0440 while git checks files out 0644, so copy the
# committed dev keyring into the runtime directory with private permissions.
KEYRING="$DEV_DIR/keyring.json"
if [[ ! -f "$KEYRING" || "$CONF_DIR/keyring.json" -nt "$KEYRING" ]]; then
  cp "$CONF_DIR/keyring.json" "$KEYRING"
  chmod 400 "$KEYRING"
fi

# ---------------------------------------------------------------- MySQL 元数据库
# 唯一元数据库：身份、数据库目录、工单等全部域都读这里。
MYSQL_DSN="${PORTCULLIS_META_MYSQL_DSN:-portcullis:PortcullisDev2026!@tcp(127.0.0.1:33069)/portcullis?parseTime=true&charset=utf8mb4}"
if [[ "$(docker inspect -f '{{.State.Running}}' portcullis-mysql 2>/dev/null)" != "true" ]]; then
  log "启动 MySQL 元数据库容器 portcullis-mysql (:33069)"
  docker rm -f portcullis-mysql >/dev/null 2>&1 || true
  docker run -d --name portcullis-mysql -p 33069:3306 \
    -e MYSQL_DATABASE=portcullis -e MYSQL_USER=portcullis -e MYSQL_PASSWORD='PortcullisDev2026!' \
    -e MYSQL_ROOT_PASSWORD='PortcullisMySQLRootDev2026!' \
    -v portcullis-mysqldata:/var/lib/mysql \
    -v "$ROOT/db/mysql/schema.sql:/docker-entrypoint-initdb.d/001_schema.sql:ro" \
    mysql:8.4 --character-set-server=utf8mb4 --collation-server=utf8mb4_0900_ai_ci >/dev/null
  for _ in $(seq 1 60); do
    docker exec portcullis-mysql mysqladmin ping -h 127.0.0.1 -uportcullis -p'PortcullisDev2026!' --silent >/dev/null 2>&1 && break
    sleep 1
  done
fi
log "MySQL 元数据库就绪 (:33069)"

# ---------------------------------------------------------------- Redis
if [[ "$(docker inspect -f '{{.State.Running}}' portcullis-redis 2>/dev/null)" != "true" ]]; then
  log "启动 Redis 容器 portcullis-redis (:$REDIS_PORT)"
  docker rm -f portcullis-redis >/dev/null 2>&1 || true
  docker run -d --name portcullis-redis -p "${REDIS_PORT}:6379" \
    -v portcullis-redisdata:/data \
    redis:7.4-alpine redis-server --appendonly yes --maxmemory-policy noeviction >/dev/null
  for _ in $(seq 1 30); do
    docker exec portcullis-redis redis-cli ping >/dev/null 2>&1 && break
    sleep 1
  done
fi
log "Redis 就绪 (:$REDIS_PORT)"

# ---------------------------------------------------------------- 后端
if [[ "$DO_BUILD" == "1" || ! -x bin/portcullis ]]; then
  log "编译后端（make backend-build）"
  make backend-build
fi

BPID=""
cleanup() {
  [[ -n "$BPID" ]] && kill "$BPID" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

log "启动 serve ($BACKEND_ADDR)"
PORTCULLIS_KEY_PROVIDER_PATH="$KEYRING" \
PORTCULLIS_META_MYSQL_DSN="$MYSQL_DSN" \
  ./bin/portcullis serve \
  --config "$CONF_DIR/serve.yaml" \
  --bootstrap-admin-password-file "$CONF_DIR/admin-password" > "$DEV_DIR/backend.log" 2>&1 &
BPID=$!

for _ in $(seq 1 40); do
  if curl -sf "$BACKEND_ADDR/api/v4/health/ready" >/dev/null 2>&1; then break; fi
  kill -0 "$BPID" 2>/dev/null || fail "后端启动失败，见 $DEV_DIR/backend.log"
  sleep 1
done
curl -sf "$BACKEND_ADDR/api/v4/health/ready" >/dev/null || fail "后端未就绪，见 $DEV_DIR/backend.log"
log "后端就绪，日志: $DEV_DIR/backend.log"

# ---------------------------------------------------------------- 前端
log "启动前端 Vite: http://localhost:5173 （Ctrl-C 退出）"
cd frontend
VITE_E2E_API_PROXY="$BACKEND_ADDR" pnpm dev
