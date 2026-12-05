#!/usr/bin/env bash
#
# Updates Drift on this server from the source in the current folder: builds
# the new server while the old one runs, then stops it, puts the new server
# and web files in place, starts it and checks that it answers. The old
# server stays as server.old; going back is:
#   cp -p /opt/drift/server.old /opt/drift/server && systemctl restart drift
#
# A restart ends every live chat (chats live in memory only), so run it at a
# quiet hour. People reconnect by themselves within a few seconds.
#
# Usage, from the source folder, as root: deploy/update.sh

set -euo pipefail

readonly APP=/opt/drift
readonly PORT="${PORT:-8080}"

err() {
  echo "update: $*" >&2
}

# wait_healthy waits up to 30 seconds for the server to answer /healthz.
wait_healthy() {
  for _ in $(seq 1 30); do
    if curl -fsS "http://127.0.0.1:${PORT}/healthz" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  return 1
}

# install_data copies what make mediapipe and make geoip downloaded: the
# face detector for photo blur and the country database for flags.
install_data() {
  install -d "${APP}/data"
  if [[ -d data/mediapipe ]]; then
    rsync -a --delete data/mediapipe/ "${APP}/data/mediapipe/"
  fi
  local db
  for db in data/dbip-country-lite.mmdb data/dbip-city-lite.mmdb; do
    if [[ -f "${db}" ]]; then
      install -m 644 "${db}" "${APP}/data/"
    fi
  done
}

main() {
  go build -trimpath -o "${APP}/server.new" ./cmd/server
  systemctl stop drift
  if [[ -f "${APP}/server" ]]; then
    cp -p "${APP}/server" "${APP}/server.old"
  fi
  mv "${APP}/server.new" "${APP}/server"
  rsync -a --delete web/ "${APP}/web/"
  install_data
  systemctl start drift
  if ! wait_healthy; then
    err "Drift did not answer within 30 seconds. See: journalctl -u drift -n 50"
    exit 1
  fi
  echo "Drift is up."
}

main "$@"
