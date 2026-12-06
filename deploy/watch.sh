#!/usr/bin/env bash
#
# Checks Drift once and sends an alert when something goes wrong or comes
# right again. Run every minute from cron (docs/deploy.md, section 8). One
# box needs no Prometheus: this reads the same /healthz and /metrics.
#
# ALERT_URL is where alerts go, as a plain-text POST: an ntfy.sh topic
# (works with the ntfy phone app), or any webhook that takes a text body.
# Set it in /etc/drift/watch.env. Without it, alerts go to the journal only.
#
# Limits: DISK_LIMIT (percent, 85), REPORTS_LIMIT (open reports, 20) and
# WATCH_MEMORY_MB (1200, under the 1,400 MB a 2 GB box allows Drift).
#
# It only sends on a change, so a problem that lasts an hour is one alert
# and one "fixed", not sixty.

set -euo pipefail

readonly PORT="${SERVER_PORT:-8080}"
readonly METRICS="${METRICS_ADDR:-localhost:9100}"
readonly DATA="${DATA_DIR:-/var/lib/drift}"
readonly STATE="${WATCH_STATE:-/var/lib/drift-watch}"
readonly DISK_LIMIT="${DISK_LIMIT:-85}"
readonly REPORTS_LIMIT="${REPORTS_LIMIT:-20}"
readonly MEMORY_LIMIT_MB="${WATCH_MEMORY_MB:-1200}"

# send posts one line to ALERT_URL, and always to the journal.
send() {
  logger -t drift-watch "$1"
  if [[ -n "${ALERT_URL:-}" ]]; then
    curl -fsS --max-time 10 -d "$1" "${ALERT_URL}" >/dev/null || logger -t drift-watch "could not send the alert"
  fi
}

# report remembers each check's last answer and sends only when it
# changes. $1 is the check's name, $2 empty when fine or the problem.
report() {
  local file="${STATE}/$1" before=""
  [[ -f "${file}" ]] && before="$(cat "${file}")"
  [[ "$2" == "${before}" ]] && return
  printf '%s' "$2" > "${file}"
  if [[ -n "$2" ]]; then
    send "Drift problem: $2"
  else
    send "Drift fixed: ${1} is fine again"
  fi
}

metric() {
  curl -fsS --max-time 5 "http://${METRICS}/metrics" | awk -v name="$1" '$1 == name { print $2 }'
}

check_health() {
  if ! curl -fsS --max-time 5 -o /dev/null "http://localhost:${PORT}/healthz" 2>/dev/null; then
    echo "the health check fails (server down or the database stopped answering)"
  fi
}

check_capacity() {
  local level
  level="$(metric drift_capacity_level 2>/dev/null || true)"
  case "${level}" in
    1) echo "capacity warning: near the tested limit, or failures above 0.5%" ;;
    2) echo "capacity critical: at the tested limit, or failures above 1%" ;;
  esac
}

check_surge() {
  local bits
  bits="$(metric drift_signup_surge_bits 2>/dev/null || true)"
  if [[ -n "${bits}" ]] && (( bits > 0 )); then
    echo "sign-up surge: the proof of work is ${bits} bits harder; look at Switches if it is spam"
  fi
}

check_reports() {
  local open
  open="$(metric drift_open_reports 2>/dev/null || true)"
  if [[ -n "${open}" ]] && (( open >= REPORTS_LIMIT )); then
    echo "${open} reports are waiting for a moderator"
  fi
}

check_memory() {
  local bytes
  bytes="$(metric drift_memory_bytes 2>/dev/null || true)"
  if [[ -n "${bytes}" ]] && (( bytes / 1048576 >= MEMORY_LIMIT_MB )); then
    echo "the server holds $(( bytes / 1048576 )) MB of memory"
  fi
}

check_disk() {
  local used
  used="$(df -P "${DATA}" | awk 'NR == 2 { gsub("%", "", $5); print $5 }')"
  if (( used >= DISK_LIMIT )); then
    echo "the disk is ${used}% full"
  fi
}

check_backup() {
  if systemctl list-unit-files litestream.service >/dev/null 2>&1; then
    systemctl is-active --quiet litestream || echo "litestream is not running: the database is not being copied"
    return
  fi
  if [[ -z "$(find /var/backups/drift -name 'drift-*.db.gz' -mmin -1560 2>/dev/null | head -n 1)" ]]; then
    echo "no backup in the last 26 hours"
  fi
}

main() {
  install -d -m 700 "${STATE}"
  report health "$(check_health)"
  report capacity "$(check_capacity)"
  report surge "$(check_surge)"
  report reports "$(check_reports)"
  report memory "$(check_memory)"
  report disk "$(check_disk)"
  report backup "$(check_backup)"
}

main "$@"
