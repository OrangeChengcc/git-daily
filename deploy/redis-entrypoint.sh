#!/bin/sh
set -eu
: "${REDIS_PASSWORD:?}"
# Config file avoids exposing the password in redis-server process arguments.
# Hex-only secrets also prevent config/ACL injection.
case "$REDIS_PASSWORD" in *[!0-9a-fA-F]*|'') echo 'REDIS_PASSWORD must be hex' >&2; exit 1;; esac
[ ${#REDIS_PASSWORD} -ge 64 ] || { echo 'REDIS_PASSWORD must contain at least 64 hex characters' >&2; exit 1; }
umask 077
cat > /data/runtime.conf <<CONFIG
appendonly yes
appendfsync everysec
maxmemory 192mb
maxmemory-policy noeviction
protected-mode yes
user default on >$REDIS_PASSWORD ~gitdaily:* +@all -@admin -@dangerous +ping +info
CONFIG
exec /usr/local/bin/docker-entrypoint.sh redis-server /data/runtime.conf
