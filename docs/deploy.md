# Deploying Drift

How to put Drift on the internet: one Linux server, HTTPS with
post-quantum encryption, automatic certificates, backups and updates. The
files it uses are in [deploy/](../deploy). Every step below was tested on
Ubuntu 26.04 in a virtual machine (see "How this was tested").

## How it fits together

```
visitor ──HTTPS :443──▶ HAProxy ──HTTP 127.0.0.1:8080──▶ Drift ──▶ SQLite file, photos
            :80 ──▶ HAProxy: sends to HTTPS (or to certbot, for certificates)
```

- **HAProxy** handles HTTPS. It sends plain HTTP on to HTTPS, sends
  `www.` to the bare domain, and passes the visitor's address to Drift.
- **certbot** gets the certificate from Let's Encrypt and renews it by itself.
- **Drift** listens only on the server itself (`127.0.0.1:8080`), so nobody can
  reach it except through HAProxy.

## What you need

- A server with **Ubuntu 26.04 LTS**, 2 CPU cores and 4 GB of memory to start.
  Pick a region close to most of your users: chat feels slow past about 150 ms.
- A **domain name** (still to be chosen; see docs/go-to-market.md).
- About an hour.

## 1. Point the domain at the server

At your domain registrar, add these DNS records (use your server's addresses):

| Name | Type | Value |
| --- | --- | --- |
| `@` | A | the server's IPv4 address |
| `@` | AAAA | the server's IPv6 address, if it has one |
| `www` | CNAME | your domain |
| `@` | CAA | `0 issue "letsencrypt.org"` (only Let's Encrypt may issue certificates for it) |

## 2. Set up the server

Run as root:

```sh
apt update && apt upgrade -y
apt install -y build-essential git sqlite3 ffmpeg rsync curl ufw

# HAProxy 3.4, the newest long-term version, from the HAProxy team's own
# packages (Ubuntu's own is the older 3.2).
add-apt-repository -y ppa:vbernat/haproxy-3.4
apt install -y 'haproxy=3.4.*'

# certbot, from its official snap (the newest).
snap install --classic certbot && ln -s /snap/bin/certbot /usr/bin/certbot

# Go 1.27.4, to build Drift. On an ARM server use linux-arm64.
curl -fsSL https://go.dev/dl/go1.27.4.linux-amd64.tar.gz | tar -C /usr/local -xz
echo 'export PATH=$PATH:/usr/local/go/bin' > /etc/profile.d/go.sh && . /etc/profile.d/go.sh

# Firewall: SSH, HTTP and HTTPS only. Drift's own port stays closed.
ufw allow OpenSSH && ufw allow 80/tcp && ufw allow 443/tcp && ufw --force enable

# A user for Drift, with no login.
useradd --system --home /var/lib/drift --shell /usr/sbin/nologin drift
```

## 3. Install Drift

```sh
git clone <the Drift repository> /opt/drift-src && cd /opt/drift-src

# Kernel limits for many open sockets.
cp deploy/sysctl.conf /etc/sysctl.d/90-drift.conf && sysctl --system

# The face detector for photo blur, the country database for flags, and
# the city database for city rooms.
make mediapipe geoip geoip-city

# Settings. Readable by root only: systemd reads them before starting Drift.
install -d -m 755 /etc/drift
install -m 600 .env.example /etc/drift/drift.env
```

Edit `/etc/drift/drift.env`, and set at least these:

```sh
SERVER_HOST=127.0.0.1
SERVER_PORT=8080
BEHIND_PROXY=true
PUBLIC_URL=https://your.domain
JWT_SECRET=...                 # make one: openssl rand -base64 48
DATABASE_PATH=/var/lib/drift/drift.db
MEDIA_STORAGE_PATH=/var/lib/drift/uploads
ANONYMIZER_DIR=/var/lib/drift/anonymizer
MEDIAPIPE_DIR=/opt/drift/data/mediapipe
GEOIP_DB_PATH=/opt/drift/data/dbip-country-lite.mmdb
GEOIP_CITY_PATH=/opt/drift/data/dbip-city-lite.mmdb
ADMIN_EMAIL=...                # the first admin account
ADMIN_PASSWORD=...
SITE_OPERATOR=...              # shown on the terms and privacy pages
SITE_CONTACT=...
SITE_JURISDICTION=...
```

Then install the service and start Drift:

```sh
cp deploy/drift.service /etc/systemd/system/
systemctl daemon-reload && systemctl enable drift
deploy/update.sh               # builds, installs, starts, and checks it answers
```

## 4. Turn on HTTPS

```sh
# A stand-in certificate, so HAProxy can start before the real one exists.
install -d -m 700 /etc/haproxy/certs
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 7 \
  -subj /CN=placeholder -keyout /tmp/p.key -out /tmp/p.crt
cat /tmp/p.crt /tmp/p.key > /etc/haproxy/certs/placeholder.pem && rm /tmp/p.key /tmp/p.crt

# HAProxy's settings, with your domain in place of drift.example.
sed 's/drift\.example/your.domain/g' deploy/haproxy.cfg > /etc/haproxy/haproxy.cfg
haproxy -c -f /etc/haproxy/haproxy.cfg && systemctl restart haproxy

# The hook that hands each new certificate to HAProxy, then the certificate.
install -D -m 755 deploy/certbot-haproxy.sh /etc/letsencrypt/renewal-hooks/deploy/haproxy.sh
certbot certonly --standalone --http-01-port 8888 \
  -d your.domain -d www.your.domain --agree-tos -m you@your.domain
```

certbot answers Let's Encrypt's check on port 8888, and HAProxy passes that
check on from port 80. The hook puts the certificate in place and reloads
HAProxy. certbot renews it twice a day if needed, by itself, and a reload
keeps live chats open.

## 5. Check it works

```sh
curl -s https://your.domain/healthz                      # ok
curl -sI http://your.domain/ | head -1                   # 301, to https
curl -sI https://www.your.domain/ | grep -i location     # https://your.domain/
curl -sI https://your.domain/ | grep -i strict-transport # max-age=31536000
openssl s_client -connect your.domain:443 -servername your.domain </dev/null 2>/dev/null \
  | grep 'Negotiated TLS1.3 group'                       # X25519MLKEM768
```

The last line needs OpenSSL 3.5 or newer on the computer you check from.
Also open the site on a phone, enter the room and send a line, and run the
domain through the SSL Labs test (ssllabs.com/ssltest).

## 6. Backups

There are two layers. Use both.

### 6a. Every second: Litestream

Litestream copies the database to object storage (S3, Backblaze B2,
Cloudflare R2, Hetzner) about once a second. A dead disk then loses about
a second of accounts, blocks and bans, not a day. Litestream is free; the
storage costs cents a month at this size.

1. Make a bucket and a key that can only use that bucket.
2. Install Litestream (newest release from
   github.com/benbjohnson/litestream/releases, the `.deb` for your server).
3. Copy the config and the service, and fill in the bucket:

```sh
cp /opt/drift-src/deploy/litestream.yml /etc/litestream.yml
cp /opt/drift-src/deploy/litestream.service /etc/systemd/system/
nano /etc/litestream.yml          # bucket, endpoint, region
install -m 600 /dev/null /etc/drift/litestream.env
nano /etc/drift/litestream.env    # LITESTREAM_ACCESS_KEY_ID=... and LITESTREAM_SECRET_ACCESS_KEY=...
```

4. Add `LITESTREAM=true` to `/etc/drift/drift.env`. Drift then stops
   running its own log checkpoints and Litestream runs them. Litestream's
   docs warn that another program checkpointing between its reads makes it
   miss part of the log and copy the whole database again.
5. Start it before Drift:

```sh
systemctl daemon-reload && systemctl enable --now litestream && systemctl restart drift
```

6. **Prove a restore works, once a month.** `deploy/restore-test.sh`
   restores the newest copy to a temporary file, checks it, and compares
   the number of accounts with the live database. Add as
   `/etc/cron.d/drift-restore-test`:

```
0 5 1 * * root /opt/drift-src/deploy/restore-test.sh 2>&1 | logger -t drift-restore-test
```

Copies are kept 7 days (`retention: 168h`), the same as the privacy page
promises for messages.

To restore after a disaster, on a new server:

```sh
systemctl stop drift
litestream restore -config /etc/litestream.yml /var/lib/drift/drift.db
chown drift:drift /var/lib/drift/drift.db
systemctl start drift
```

Litestream only copies the database. Photos and voice notes are in
`/var/lib/drift/uploads*`. Copy them with restic (below).

Status: written from Litestream's docs (v0.5.19, December 2026) and not
yet run against a real bucket. Run step 6 once by hand after setting it up.

### 6b. Daily: a file copy

The database is also copied once a day while Drift runs. Add this as
`/etc/cron.d/drift-backup`:

```
15 4 * * * root /opt/drift-src/deploy/backup.sh
```

It keeps 7 days of copies in `/var/backups/drift`. **Keep backups no longer than
the data retention** (7 days by default): the privacy page promises that
messages, letters and images are deleted after it. For a copy away from the
server, use an encrypted tool such as restic, with
`restic forget --keep-within 7d`, for both the backups and
`/var/lib/drift/uploads*` (the photos and voice notes).

To restore from a daily copy:

```sh
systemctl stop drift
gunzip -c /var/backups/drift/drift-<time>.db.gz > /var/lib/drift/drift.db
chown drift:drift /var/lib/drift/drift.db && rm -f /var/lib/drift/drift.db-wal /var/lib/drift/drift.db-shm
systemctl start drift
```

## 7. Updating Drift

```sh
cd /opt/drift-src && git pull && deploy/update.sh
```

`update.sh` builds the new version while the old one runs, then swaps them
and checks the new one answers. **A restart ends every live chat**, because
chats live in memory only. So update at a quiet hour; people reconnect by
themselves within a few seconds. To go back:
`cp -p /opt/drift/server.old /opt/drift/server && systemctl restart drift`.

Run `make geoip` once a month, before an update, to refresh the country database.

## 8. Watching it

### Alerts

`deploy/watch.sh` checks Drift once a minute and tells you when something
breaks, and again when it is fixed. It checks:
- the health check (`/healthz`: the server answers and the database works)
- capacity (warning near the tested limit or above 0.5% failures,
  critical at the limit or above 1%)
- the disk (alert at 85% full)
- backups (Litestream running, or a daily copy in the last 26 hours)
- a sign-up surge (the proof of work got harder), 20 or more open reports,
  and memory over 1,200 MB (limits: `REPORTS_LIMIT`, `WATCH_MEMORY_MB`)

It sends one alert per change, not one a minute. Alerts go to `ALERT_URL`
as plain text. The simplest choice is an ntfy.sh topic with the ntfy app on
your phone: pick a long random topic name, since anyone who knows it can
read it.

```sh
install -m 600 /dev/null /etc/drift/watch.env
echo 'ALERT_URL=https://ntfy.sh/drift-<long-random-name>' >> /etc/drift/watch.env
echo 'SERVER_PORT=8080' >> /etc/drift/watch.env
echo 'METRICS_ADDR=localhost:9100' >> /etc/drift/watch.env
```

Set `METRICS_ADDR=localhost:9100` in `/etc/drift/drift.env` too. Then add
`/etc/cron.d/drift-watch`:

```
* * * * * root set -a; . /etc/drift/watch.env; set +a; /opt/drift-src/deploy/watch.sh
```

Tested on 2026-12-06 against a local server: it alerted once for a
problem, stayed quiet on the next run, alerted when the server was
unreachable and again when it came back.

Also:
- An uptime monitor outside the server (any service) on
  `https://your.domain/healthz`. `watch.sh` cannot tell you the whole
  box is down.
- Logs: `journalctl -u drift -f`. Capacity warnings say `capacity critical`.

### Staging

Try every update on a copy before the real site. Use a second, smallest
server and a subdomain such as `staging.your.domain`. Follow this guide
from step 1, with three changes in its `/etc/drift/drift.env`:
- `STAGING=true`: every page sends `X-Robots-Tag: noindex, nofollow`, so
  search engines never list the copy.
- Its own `JWT_SECRET` and admin, never the real ones.
- No copy of the real database: real people's messages and emails must
  not leave the real server.

Then for each update: `deploy/update.sh` on staging, run the e2e suite
against it or click through, and only then update the real server.

## Why HAProxy, and not Caddy or nginx

Each person online keeps a WebSocket open through the HTTPS proxy, so the
proxy's memory per connection decides how many people a server holds. We
measured it with 2,000 live sockets through each, on Ubuntu 26.04:

| In front of Drift | Memory per person online |
| --- | --- |
| Caddy 2.11.9 | 137 KB |
| Caddy, with 4 KB stream buffers | 110 KB |
| nginx 1.28.3 | 68 KB |
| **HAProxy 3.4.9** | **36 KB** |
| (Drift itself, for comparison) | 27 KB |

Caddy is written in Go and keeps four goroutines and two copy buffers for
every WebSocket, for as long as it is open (we read its source to check).
HAProxy is written in C and runs one event loop. Its manual gives the same
number, "about 33 kB of RAM per established connection". At 30,000 people
that is about 1 GB with HAProxy and about 4 GB with Caddy.

All three negotiated **X25519MLKEM768**, the hybrid post-quantum key exchange
that current Chrome, Firefox and Safari use. It protects today's chats from
anyone who records them now to decrypt later with a quantum computer.
HAProxy 3.4 with Ubuntu 26.04's OpenSSL 3.5 does it with one line
(`ssl-default-bind-curves`).

HAProxy's own certificate client (ACME) is still "experimental" in 3.4 and
3.5, and does not save certificates to disk, so certbot does that job.

**The CPU cost of HTTPS, measured:** with 20,000 people, HAProxy used a whole
core and turned people away while Drift used under half of one
(docs/perf/design-ktls.md, "Measured"). Give HAProxy its own core or more,
and plan on about 15,000 people per HAProxy core.

**A later step:** HTTPS inside Drift itself, with the kernel encrypting each
socket (kTLS). There would be no proxy at all: one socket per person instead of
two, no copying between them, and the epoll and io_uring paths would carry the
encrypted traffic directly. Go's TLS already does the post-quantum handshake.
It is a bigger piece of work, so it waits until the numbers ask for it.

## How this was tested

In an Ubuntu 26.04 virtual machine (systemd 259, OpenSSL 3.5.5):

- `drift.service` ran as a real systemd service with all its protections, both
  with plain writes and with io_uring (`SEND_MODE=ring`).
- With a local test certificate, these were checked through HAProxy 3.4.9, the
  same `haproxy.cfg` on other ports:
  - HTTP to HTTPS, `www` to the bare domain, and the certbot route;
  - HSTS, HTTP/2, and the post-quantum key exchange;
  - that a forged `X-Forwarded-For` never reaches Drift.
- Drift's port refused connections from outside the machine.
- The certbot hook built the combined certificate file and removed the stand-in.
- The scripts pass shellcheck.

Not tested: a real Let's Encrypt certificate (it needs a real domain) and the
certbot snap (the test machine had no snap).
