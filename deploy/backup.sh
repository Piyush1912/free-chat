#!/usr/bin/env bash
#
# Backs up Drift's database while it runs and deletes copies older than
# KEEP_DAYS. Messages, letters and images are deleted after DATA_RETENTION
# (7 days by default), and the privacy page promises it, so a backup must
# not keep them longer: keep KEEP_DAYS at or below the retention.
#
# Usage: backup.sh [database] [backup folder]
# Runs daily from cron (docs/deploy.md).

set -euo pipefail

readonly DB="${1:-/var/lib/drift/drift.db}"
readonly DIR="${2:-/var/backups/drift}"
readonly KEEP_DAYS="${KEEP_DAYS:-7}"

err() {
  echo "backup: $*" >&2
}

main() {
  install -d -m 700 "${DIR}"
  local out
  out="${DIR}/drift-$(date -u +%Y%m%dT%H%M%SZ).db"
  # .backup copies a consistent snapshot while the server keeps writing.
  if ! sqlite3 "${DB}" ".backup '${out}'"; then
    err "could not copy ${DB}"
    exit 1
  fi
  if [[ "$(sqlite3 "${out}" 'PRAGMA integrity_check;')" != "ok" ]]; then
    err "${out} failed its integrity check"
    rm -f "${out}"
    exit 1
  fi
  gzip "${out}"
  find "${DIR}" -name 'drift-*.db.gz' -mtime "+$((KEEP_DAYS - 1))" -delete
  echo "backed up to ${out}.gz"
}

main "$@"
