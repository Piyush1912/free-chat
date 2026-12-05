#!/usr/bin/env bash
#
# Certbot runs this after it gets or renews a certificate (docs/deploy.md).
# HAProxy wants the certificate chain and its key in one file, and a reload
# to pick it up. A reload keeps live chats: the old process serves its
# sockets until they close.
#
# Install as /etc/letsencrypt/renewal-hooks/deploy/haproxy.sh (executable).

set -euo pipefail

readonly CERTS=/etc/haproxy/certs

main() {
  local domain
  domain="$(basename "${RENEWED_LINEAGE:?certbot sets RENEWED_LINEAGE}")"
  install -d -m 700 "${CERTS}"
  umask 077
  cat "${RENEWED_LINEAGE}/fullchain.pem" "${RENEWED_LINEAGE}/privkey.pem" > "${CERTS}/${domain}.pem.new"
  mv "${CERTS}/${domain}.pem.new" "${CERTS}/${domain}.pem"
  rm -f "${CERTS}/placeholder.pem" # the stand-in from before the first certificate
  systemctl reload haproxy
}

main "$@"
