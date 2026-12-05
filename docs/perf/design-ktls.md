# Design: HTTPS inside Drift, with the kernel encrypting (kTLS)

Status: proposed, 2026-12-05. Not built. Measured reason: see "Measured".

## The problem

Drift is built to hold many people on one core: one event loop reads every
socket (epoll), and one sender writes them all (plain writes or io_uring).
HTTPS today comes from HAProxy in front (docs/deploy.md). That means every
person has two sockets on the server (visitor to HAProxy, HAProxy to Drift),
every byte is copied through a second process, and HAProxy holds about 36 KB
per person (measured; Caddy held 137 KB).

The CPU cost is in "Measured" below.

## The idea

Linux can encrypt and decrypt TLS records itself once a connection's keys
are handed to it (kTLS, in the kernel since 4.13 for sending and 4.17 for
receiving; TLS 1.3 since 5.1). After that the socket behaves like a plain
one: the program writes plain bytes and the kernel sends TLS records; it
reads plain bytes from TLS records the kernel decrypted.

So Drift would:

1. accept the TCP connection itself, on port 443;
2. do the TLS handshake with Go's crypto/tls, which already negotiates the
   post-quantum X25519MLKEM768 key exchange;
3. hand the session keys to the kernel (`setsockopt` `TCP_ULP` "tls", then
   `TLS_TX` and `TLS_RX`);
4. from then on treat the socket as a plain one: net/http reads the request,
   gorilla upgrades it, and the epoll reader and the shared sender use its
   file descriptor exactly as they do today.

One socket per person, no second process, no copying between processes, no
proxy memory, and the epoll and io_uring paths carry the encrypted traffic.
The encryption itself costs the same anywhere (AES-GCM, done by the CPU's
AES instructions); what goes away is the proxy around it.

## The hard parts, and the answer to each

| Part | Answer |
| --- | --- |
| Getting the keys out of crypto/tls | `Config.KeyLogWriter` reports each connection's TLS 1.3 traffic secrets (`CLIENT_TRAFFIC_SECRET_0`, `SERVER_TRAFFIC_SECRET_0`), keyed by the client random. The kernel's key and IV come from them by HKDF-Expand-Label, as TLS 1.3 defines. (Go's QUIC API also hands out secrets, but would mean writing the record layer.) |
| crypto/tls reading past the handshake | It reads from the socket in chunks and could swallow the first encrypted request record, which the kernel then never sees. The handshake runs on a wrapper that returns at most one TLS record per read (5-byte header, then exactly its length), so the socket is left at the first application record. |
| Record sequence numbers | After a TLS 1.3 handshake both directions start at 0, provided nothing else was sent. Session tickets would be sent after the handshake, so they are turned off (`SessionTicketsDisabled`). Reconnects then do a full handshake: measure its cost. |
| Messages that are not data (alerts, a KeyUpdate) | A plain `read` returns an error for them; Drift treats it as the end of the connection, and the client reconnects. Browsers almost never send KeyUpdate. |
| HTTP/2 | net/http does HTTP/2 only on its own TLS connections, so kTLS connections offer only HTTP/1.1 in ALPN. The WebSocket needs HTTP/1.1 anyway; page files load over keep-alive. |
| Certificates | `golang.org/x/crypto/acme/autocert` (x/crypto is already a dependency): Let's Encrypt with the TLS-ALPN-01 check on port 443, and a small port-80 server that answers HTTP-01 and redirects everything else. Certificates are cached in /var/lib/drift. |
| Ports 80 and 443 | `AmbientCapabilities=CAP_NET_BIND_SERVICE` in drift.service, and nothing else. |
| A kernel without kTLS, or a cipher it lacks | Keep crypto/tls's own connection for that socket and serve it on the per-socket writer path, which already exists for sockets the shared sender cannot take. Count how many, and log it. |

## Rollout

- A setting, `TLS_MODE=proxy|direct`: proxy is today's HAProxy setup, direct is
  this. Both stay supported until direct has run for a while.
- Tests: the handshake wrapper (fuzzed, never reads past one record), key
  derivation against RFC 8448's example values, a round trip through a real
  kTLS socket in the Linux test VM, the browser suite over HTTPS, and
  Chrome, Firefox, Safari, curl and `openssl s_client` by hand.
- The capacity trial again (docs/perf), against the HAProxy numbers below.

## Measured

Soak trials in the Linux VM (2026-12-05): Drift on one core, HAProxy 3.4
with HTTPS (post-quantum key exchange) on another, the bots on the rest.
Figures are during the hold, with everyone in the room.

| People | Setup | Result | Drift CPU | HAProxy CPU | HAProxy memory | Median line |
| --- | --- | --- | --- | --- | --- | --- |
| 10,000 | straight to Drift | pass | 27% | none | none | 93 ms |
| 10,000 | through HAProxy | pass | 19% | 60% | 397 MB | 122 ms |
| 20,000 | straight to Drift | pass | 45% | none | none | 132 ms |
| 20,000 | through HAProxy | **fail** (1,231 could not connect) | 45% | **100%** | 690 MB | 491 ms |

With HTTPS in front, HAProxy uses about three times Drift's CPU and runs out
of its core at about 20,000 people, while Drift is under half of one. The
proxy, not Drift, is the limit. Taking it away is what this design does.

## Cost

About two to three days, most of it in testing. The pieces are small; the
care is in the handshake wrapper and the key handover, where a mistake
means a connection that does not work, not one that is insecure: the
kernel checks every record's tag.
