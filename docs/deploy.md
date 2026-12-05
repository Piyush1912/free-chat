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

The database is backed up while Drift runs. Add this as `/etc/cron.d/drift-backup`:

```
15 4 * * * root /opt/drift-src/deploy/backup.sh
```

It keeps 7 days of copies in `/var/backups/drift`. **Keep backups no longer than
the data retention** (7 days by default): the privacy page promises that
messages, letters and images are deleted after it. For a copy away from the
server, use an encrypted tool such as restic, with
`restic forget --keep-within 7d`, for both the backups and
`/var/lib/drift/uploads*` (the photos and voice notes).

**Try a restore once**, so you know it works:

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

- An uptime monitor (any service) on `https://your.domain/healthz`. It answers
  503 if the database stops answering.
- Logs: `journalctl -u drift -f`. Capacity warnings say `capacity critical`.
- Disk: `df -h /var/lib/drift`.
- Numbers for a dashboard: set `METRICS_ADDR=localhost:9100` (only the server
  itself can reach it).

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
