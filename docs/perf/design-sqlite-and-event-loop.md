# Design: SQLite, then an io_uring send path

Status (2026-12-02, branch `perf-event-loop`): step 1 (SQLite) is done.
Step 2 is done, with a change of plan: the measurements showed the gain
comes from one shared sender, not from io_uring. So plain writes are the
default (`SEND_MODE=writes`), and io_uring is an option
(`SEND_MODE=ring`, published as github.com/v3danth/gouring). The results
are in `README.md` in this folder.

Trials ran in an OrbStack Ubuntu VM (`orbctl create ubuntu drift`), with
the server pinned to core 0 (`taskset -c 0`, `GOMAXPROCS=1`) and the load
generator on the rest. CPU came from `/proc/<pid>/stat` every 5 seconds;
`ps %cpu` is an average over the whole life of the process, so it is not
used. Keep the Mac idle during a trial: the VM shares its cores.

## Problem

One core holds 8,900 people today (`README.md` in this folder). The CPU
profile at that load shows where the time goes:

- 75%: `write` system calls, one per socket for every batch of frames;
- 11%: `kevent`, Go's network poller on macOS;
- about 5%: switching between goroutines;
- under 10%: everything else (JSON, compression, the hub).

At the limit, new people time out while joining. Nobody who is already
connected is dropped.

We also run a separate MySQL server. On one box that is a second program to
set up, back up and keep healthy, and every query crosses a socket.

## Constraints

- One box, as cheap as possible. Growth comes from more people per core.
- Every feature and every test keeps working. The end-to-end suite
  (`tools/e2e`) must pass after each step.
- The app is developed on macOS, but production runs on Linux. io_uring
  exists only on Linux.
- No speed change goes in without before and after numbers from the same
  machine.
- Code that is hard to maintain needs a guard: a fallback, a test, or a
  switch to turn it off.

## What the fastest servers do (and what applies here)

The top entries in arjaythedev's server challenges are both Rust:
rust-iouring-kensac (310,000 users on 1 vCPU with SQLite) and
rust-epoll-theCatWisel (230,000 on 8 cores with Postgres). Their gains come
from the design, not the language: a Go entry with the same design held
280,000.

Their design, and whether it fits Drift:

| Idea | Fits Drift? |
|---|---|
| SQLite on the box: WAL, one transaction per batch, checkpoints on a separate low-priority thread | Yes. Our message writer already batches. Step 1 |
| io_uring: thousands of socket writes sent with one system call | Yes, and it is the only idea that attacks the 75%. Step 2 |
| Tiny records per connection, no buffer while idle | Yes, comes with step 2 |
| Several `SO_REUSEPORT` listeners for join bursts | Yes, small. Step 3 |
| HMAC work done once at startup for token checks | Yes, small. Step 3 |
| SQLite B-tree reads that skip SQL | No. Our reads are rare (the hub keeps rooms in memory) |
| Rewrite in Rust | No. The language is worth about 1.4 times; the design is worth 4 to 40 |

## Step 1: move from MySQL to SQLite

- Driver: `github.com/mattn/go-sqlite3` (C SQLite through cgo, the fastest
  for Go). One writer connection and a pool of reader connections.
- Settings: WAL, `synchronous=NORMAL`, `busy_timeout`, a 64 MB page cache,
  `temp_store=MEMORY`, `foreign_keys=ON`, `mmap_size=0`.
- The message writer's batch becomes one transaction, so one commit covers
  the whole batch.
- Automatic checkpoints are off; a goroutine runs a PASSIVE checkpoint when
  the WAL grows past a limit, so writes never wait on it.
- SQL changes: `ENUM` becomes `TEXT` with `CHECK`; `ON DUPLICATE KEY` becomes
  `ON CONFLICT`; `INSERT IGNORE` becomes `INSERT OR IGNORE`;
  `NOW() - INTERVAL n DAY` becomes `datetime('now', '-n days')`;
  `FOR UPDATE` becomes a `BEGIN IMMEDIATE` transaction; duplicate-key
  checks read SQLite's unique-constraint error.
- Backups: the `.backup` command or `VACUUM INTO`, which run while the app
  is serving.
- Trade-off: SQLite has one writer at a time. Our writes are already batched
  and small, so one writer is enough for one box. Two servers can no longer
  share one database; that was never the plan.

## Step 2: an io_uring send path (Linux), with today's code as the fallback

- Measure first, on Linux (OrbStack VM on the Mac, then the real server).
- Sends go into an io_uring submission queue; one `io_uring_enter` per
  pass submits all of them. Reading may stay on Go's poller at first,
  because reads are a small share of the time.
- A switch (`SEND_MODE=goroutines`) and macOS always use today's write loop, so
  tests run on both paths.
- Success means a higher number on the same soak test (50 joins a second,
  100 talkers, every line to everyone), on the same Linux box.

## Step 3: small wins

`SO_REUSEPORT` listeners, HMAC work done once at startup, a smaller read
buffer per connection, and a cheaper hello for big rooms (the list of
everyone online is about 2 MB at 8,900 people).

## How we will know

Each step records before and after numbers in `README.md` in this folder,
with the raw files in `data/`.
