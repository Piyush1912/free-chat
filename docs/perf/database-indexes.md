# Database indexes: the foreign key scans (2026-12-06)

## What was wrong

Many tables point at a user or a photo, for example "who handled this
report" or "the profile photo". When a row is deleted, SQLite must find
every row that points at it, to set those columns to NULL. If the
pointing column has no index, that is a full table scan, once for each
deleted row.

The janitor deletes guests and old photos in batches of thousands, and
holds the database write lock while it does. Every message and sign-up
waits behind that lock.

Nine pointing columns had no index:
- `users.photo_media_id` (points at media)
- `reports.target_user_id` and `reports.handled_by`
- `mod_actions.actor_id`
- `rooms.created_by`
- `banned_media_hashes.created_by`
- `banned_words.created_by`
- `ip_bans.created_by`
- `switches.changed_by`

## Measured

A test database with 200,000 accounts, 50,000 photos (20,000 used as
profile photos), 50,000 audit rows and 20,000 reports. Same laptop (M1),
SQLite with foreign keys on, each delete rolled back afterwards. Script and
index list: `data/db-indexes-2026-12-06/`.

| Delete | Before | After |
|---|---|---|
| 2,000 guests | 12,020 ms | 47 ms (256x faster) |
| 2,000 photos | 45,816 ms | 8 ms (5,700x faster) |

At the old speed, one janitor round on a busy day could hold the write
lock for most of a minute.

## The fix

One index per pointing column (migration 11 in
`internal/database/sqlite.go`). They are partial (`WHERE col IS NOT NULL`):
they hold only rows that point somewhere, so most inserts do not touch
them. SQLite uses a partial index for the `col = ?` lookup a delete makes.

Two more partial indexes, on `users.muted_until` and `users.banned_until`,
serve the desk's mute list and ban count without reading every account.

`TestEveryForeignKeyIsIndexed` fails if a new pointing column has no
index, so this cannot come back unnoticed.

## Looked at and left alone

`EXPLAIN QUERY PLAN` on every SQL statement in the Go code found 22 more
scans. None is worth an index:
- Tables that stay tiny: `switches`, `rooms`, `place_hours`,
  `banned_words`, `banned_devices`.
- The control panel's overview counts. They read every account once per
  page load by staff; about 20 ms at 200,000 accounts. An index on
  `created_at` would cost every sign-up a write to save staff 20 ms.
- Queries the scanner saw only as the first half (the code adds the
  WHERE clause later).

To run both again: `data/db-indexes-2026-12-06/fkbench.py` (the delete
benchmark) and `plan-scan.py` (the query plan scan; usage at its top).
