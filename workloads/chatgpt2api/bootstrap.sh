#!/bin/sh
set -eu

ROOT="${MOYU_WORKLOAD_ROOT:?MOYU_WORKLOAD_ROOT is required}"
: "${CHATGPT2API_AUTH_KEY:?CHATGPT2API_AUTH_KEY is required}"

umask 077

# This Artifact only supports an existing v2 installation. Never let upstream
# silently create a new configuration or an empty SQLite database.
if [ ! -f "${ROOT}/config.yaml" ] || [ ! -s "${ROOT}/config.yaml" ]; then
    echo "Existing chatgpt2api config.yaml is missing or empty" >&2
    exit 1
fi
if [ ! -f "${ROOT}/data/chatgpt2api.db" ] || [ ! -s "${ROOT}/data/chatgpt2api.db" ]; then
    echo "Existing chatgpt2api SQLite database is missing or empty" >&2
    exit 1
fi
case "${DATABASE_URL:-}" in
    ""|"sqlite:///data/chatgpt2api.db") ;;
    *) echo "DATABASE_URL must use the existing workload SQLite database" >&2; exit 1 ;;
esac

# Upstream resolves these paths relative to /app. The manager supplies stable
# mounts independent of the Artifact release, so settings and accounts survive
# container recreation and Artifact upgrades.
rm -f /app/config.yaml
ln -s "${ROOT}/config.yaml" /app/config.yaml
if [ -d /app/data ] && [ ! -L /app/data ]; then
    rmdir /app/data
fi
rm -f /app/data
ln -s "${ROOT}/data" /app/data

cd /app
exec /app/chatgpt2api
