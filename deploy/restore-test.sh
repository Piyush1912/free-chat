#!/usr/bin/env bash
#
# Proves the Litestream copy can be restored: restores the newest copy to a
# temporary file, checks it, and compares its row counts with the live
# database. A backup that was never restored is only a hope. Run monthly
# from cron (docs/deploy.md, section 6); it prints one line and exits 1
# on any problem.
#
# Usage: restore-test.sh [live database]

set -euo pipefail

readonly DB="${1:-/var/lib/drift/drift.db}"
readonly CONFIG="${LITESTREAM_CONFIG:-/etc/litestream.yml}"

err() {
  echo "restore-test: $*" >&2
}

count() {
  sqlite3 "$1" 'SELECT count(*) FROM users;'
}

main() {
  local dir out
  dir="$(mktemp -d)"
  trap 'rm -rf "${dir}"' EXIT
  out="${dir}/restored.db"
  if ! litestream restore -config "${CONFIG}" -o "${out}" "${DB}"; then
    err "litestream could not restore ${DB}"
    exit 1
  fi
  if [[ "$(sqlite3 "${out}" 'PRAGMA integrity_check;')" != "ok" ]]; then
    err "the restored copy failed its integrity check"
    exit 1
  fi
  local live restored
  live="$(count "${DB}")"
  restored="$(count "${out}")"
  # The copy may be a second behind, and guests come and go: a small gap
  # is fine, a big one means the copy stopped.
  if (( live - restored > 50 || restored - live > 50 )); then
    err "users: live ${live}, restored ${restored}; is litestream running?"
    exit 1
  fi
  echo "restore-test: ok (users: live ${live}, restored ${restored})"
}

main "$@"
