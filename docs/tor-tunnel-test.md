# Tor through a Cloudflare tunnel: blocked

Tested 5 December 2026, on the dev build with the Tonight screens.

## Set-up

- A second Drift server on port 53041 with `BEHIND_PROXY=true`, so it
  reads the client's address from `X-Forwarded-For`.
- `cloudflared tunnel --url http://127.0.0.1:53041`: a quick tunnel
  (`https://<random>.trycloudflare.com`). cloudflared runs on this machine,
  so the server trusts its `X-Forwarded-For` (loopback is a trusted proxy,
  `internal/httpx/clientip.go`).
- A separate Tor (SOCKS on 127.0.0.1:9070). Each probe used its own SOCKS
  username, so each got its own circuit and exit.
- The probe script signs up once without Tor, then for each Tor circuit:
  loads the page, calls `GET /me` with that token, and tries a new guest
  sign-up.

## Result

| Route | Exit | Page `/` | `GET /me` (signed in) | Guest sign-up |
| --- | --- | --- | --- | --- |
| Direct (no Tor) | - | 200 | 200 | 201 |
| Tor 1 | 192.42.116.56 | 200 | 403 | 403 |
| Tor 2 | 192.42.116.59 | 200 | 403 | 403 |
| Tor 3 | 204.8.96.115 | 200 | 403 | 403 |
| Tor 4 | 185.235.146.29 | 200 | 403 | 403 |
| Tor 5 | 171.25.193.46 | 200 | 403 | 403 |
| Tor 6 | 109.228.160.190 | 200 | 403 | 403 |

Every 403 said: "Drift does not allow VPNs, proxies or Tor. Turn it off
and try again".

- 6 of 6 Tor exits were refused, for signing up and for a signed-in
  request. The public pages still load (by design: only sign-in, sign-up
  and signed-in requests are checked).
- A token made without Tor stops working the moment it is used from Tor.

## speed_relay (torrelay)

`torrelay bench <tunnel>/me -n 5 --direct` raced 5 fresh circuits; all 5
reached the server through Cloudflare (latency 680 to 1,017 ms, against
194 ms direct). It marked every route, the direct one too, "BLOCKED" with
HTTP 401: torrelay sends no login, so `/me` answers 401 to everyone.
torrelay cannot tell Drift's Tor refusal (403) apart from "not signed in"
(401), so the probe script above is the real test. Possible torrelay
addition: a `--header` option, to send `Authorization`.

## The setting that matters

Behind cloudflared (or any proxy), `BEHIND_PROXY=true` must be set.
Without it the server sees every visitor as 127.0.0.1 (cloudflared's own
address), which is never checked, so Tor and VPNs would get in, and every
visitor would share one address for bans and sign-up limits.

Tested too: a second quick tunnel to the normal dev server
(`BEHIND_PROXY` off). Through Tor (exits 109.70.100.15 and
192.42.116.59), `GET /me` answered 200 and a guest sign-up 201. So the
block works only with `BEHIND_PROXY=true`. The deploy kit's HAProxy set-up
already sets it (docs/deploy.md); a cloudflared set-up must too.
