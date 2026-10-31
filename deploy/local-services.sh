#!/usr/bin/env bash
set -euo pipefail

PG_PORT="${LOCAL_POSTGRES_PORT:-5432}"
REDIS_PORT="${LOCAL_REDIS_PORT:-6379}"

require() {
  command -v "$1" >/dev/null 2>&1 || { echo "Missing $1. Install PostgreSQL and Redis locally first." >&2; exit 1; }
}

check_services() {
  require pg_isready
  require redis-cli
  if ! pg_isready -h 127.0.0.1 -p "$PG_PORT"; then
    echo "Start your existing PostgreSQL instance first (Homebrew: brew services start postgresql@17)." >&2
    exit 1
  fi
  local reply
  reply="$(redis-cli -h 127.0.0.1 -p "$REDIS_PORT" PING 2>/dev/null)" || reply=""
  if [ "$reply" != "PONG" ]; then
    echo "Start your existing Redis instance and check authentication (Homebrew: brew services start redis)." >&2
    exit 1
  fi
  echo "Shared PostgreSQL: 127.0.0.1:$PG_PORT; Redis: 127.0.0.1:$REDIS_PORT (PONG)"
}

case "${1:-status}" in
  up|status) check_services ;;
  down) echo "Shared instances remain running. Manage them outside this project to avoid affecting other applications." ;;
  *) echo "Usage: $0 up|down|status" >&2; exit 1 ;;
esac
