#!/usr/bin/env bash
# Start the app locally: checks the settings and the port, then builds and
# runs the server. The server makes the SQLite database on first start.
# Usage: scripts/start.sh   (or: make start)
set -euo pipefail

cd "$(dirname "$0")/.."

say()  { printf '%s\n' "$*"; }
fail() { printf 'error: %s\n' "$*" >&2; exit 1; }

# 1. Settings.
[ -f .env ] || fail ".env is missing. Copy .env.example to .env and fill it in."
set -a
# shellcheck disable=SC1091
. ./.env
set +a
PORT="${SERVER_PORT:-8080}"
DB="${DATABASE_PATH:-./data/drift.db}"
mkdir -p "$(dirname "$DB")"

# 2. Optional extras.
if [ -n "${GEOIP_DB_PATH:-}" ] && [ ! -f "$GEOIP_DB_PATH" ]; then
  say "note: $GEOIP_DB_PATH not found, so country flags are off. Run: make geoip"
fi

# 3. The port is free.
if lsof -nP -iTCP:"$PORT" -sTCP:LISTEN >/dev/null 2>&1; then
  fail "port $PORT is already in use (the app may already be running). Stop it, or open http://localhost:$PORT"
fi

# 4. Build and run.
say "Building..."
go build -o bin/server ./cmd/server
say "Running on http://localhost:$PORT  (faces: http://localhost:$PORT/faces). Press Ctrl+C to stop."
exec ./bin/server
