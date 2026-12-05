# Drift

Drift is a web chat for talking to strangers. You make a card and walk into
the room. To start a private chat with someone, you knock on them. Guests do
not need to sign up. A guest's data is gone when they leave. Every name gets
its own pixel-art animal face.

It uses Go, SQLite and WebSockets. The frontend is plain HTML and JavaScript.
It has no build step. You edit a file in `web/` and reload the page.

On a live site, the server joins `web/app.js` and all the files it imports
into one small file when it starts. This makes the first visit faster. The
file's name changes when its contents change, so browsers keep it and do
not download it again on the next visit. It
is on when `PUBLIC_URL` is set, and you can turn it on or off with
`BUNDLE_WEB=true` or `false`. If you change a file, the server builds it
again within a second. If the code has an error, the server will not start.

## Run it locally

You need Go 1.26+ with a C compiler (SQLite is built in through cgo; on a
Mac, the Xcode command line tools) and curl. There is no database server:
the app keeps everything in one SQLite file, `data/drift.db`, and makes it
on first start.

```sh
cp .env.example .env      # then fill in JWT_SECRET
make geoip                # optional: country flags
make mediapipe            # optional: photo blur in the browser (about 19 MB)
make start                # http://localhost:8080
```

`make start` first checks the settings and the port. Then it builds and
runs the server. `make db-reset` deletes the database file, and `make
db-shell` opens it in the sqlite3 shell. `make help` lists every command.

To create the admin account at startup, set `ADMIN_EMAIL` and
`ADMIN_PASSWORD` in `.env`. Sign in with them on the "Sign in" tab, then
open the control panel. Members create their own accounts. Only the admin
can add moderators, in the control panel.

## Pages

| Path | What it is |
|---|---|
| `/` | Guest card, member sign-up and sign-in, the room, Here now, private chats, control panel |
| `/faces` | Type a name, pick a gender, and see the face you get |

## Docs

- [SPEC.md](SPEC.md): the HTTP and WebSocket API.
- [docs/deploy.md](docs/deploy.md): putting Drift on a server, with HTTPS,
  backups and updates.
- [docs/marketing/](docs/marketing/README.md): the marketing plan, women
  first: Instagram, Snapchat, games, influencers, adult networks, search.
- [docs/naming.md](docs/naming.md): the brand name, domains and the search
  data we used to choose them.
- [internal/database/schema.sql](internal/database/schema.sql): the whole
  database (every table) in one file.

## Code layout

`cmd/server` starts the server and connects all the parts. The parts live
under `internal/`:

| Package | Job |
|---|---|
| `auth` | Guest sign-up, member login, JWT sessions, role checks |
| `user` | Profiles, cards and checking their fields |
| `websocket` | The live hub: rooms, who is online, private chats (knock and door) |
| `message` | Message model, storage, and the writer that saves messages in groups |
| `media` | Image uploads: re-encode them and remove hidden data (metadata) |
| `moderation` | Reports, bans, mutes, banned words, audit log |
| `admin` | Control panel numbers and staff accounts |
| `avatar` | Pixel faces made from a name, and their endpoints |
| `filter`, `text` | The live banned-word filter |
| `block`, `ratelimit`, `geo`, `janitor` | Blocks, rate limits, country lookup, deleting old data |
| `static` | Serves the files in `web/`, joined into one file on a live site |
| `apperr`, `httpx`, `config`, `database`, `id`, `mediapath` | Shared code used by the other packages |

The code checks every input at the point where it comes in. The `Parse...`
functions turn raw input into values that are known to be valid. The code
inside works only with those values. Views decide what data goes out.

## Tests

```sh
make test
```

`internal/avatar/testdata/golden.json` stores every face. If a change would
draw an existing face differently, the test fails.
