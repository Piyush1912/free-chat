# Performance measurements

We measured everything on 2026-11-19, on one MacBook (Apple silicon,
macOS). MySQL and the load generator ran on the same machine. The raw output
is in `data/`. The CPU and heap profiles are in `profiles/`.

Measure again on the production machine before you trust any exact number.
System calls cost more on macOS than on Linux, so production should do
better.

To open a profile as a flame graph (a picture of where CPU time goes):

```sh
go tool pprof -http=localhost:0 docs/perf/profiles/flame-room-final.pb.gz
```

## Epoll reads: tried, kept off (2026-12-03, Linux)

`EPOLL_READS=true` reads every socket from one epoll loop instead of a
goroutine each (`design-epoll-reads.md`). With the 1,400 MB cap of a 2 GB
box, against a reader goroutine per connection:

| People | Reader per connection | Epoll reader |
|---|---|---|
| 28,000 | pass; CPU 89%, 1,440 MB, 0 dropped, p99 570 ms | pass; CPU 91%, 1,364 MB, 7 dropped, p99 688 ms |
| 32,000 | pass; CPU 99%, 1,452 MB, 125 dropped, p99 1.3 s | pass; CPU 99%, 1,400 MB, 173 dropped, 39 not connected, p99 3.5 s |

It did not help. Under a memory cap the heap grows to the cap whatever is
live, so the memory saved shows only as less collector work, and that did
not appear; each read also copies the message and starts a short-lived
goroutine, while Go's own poller still watches the socket. At ~30,000 people
the limit is the CPU, mostly `write` calls, not memory per connection. The
reader stays in the code, tested, and off.

## One log per room (2026-12-03, Linux)

Each room is now a topic on the shared sender (`internal/fanout/topic.go`,
design in `design-room-log.md`): a line is published once, and every
listener keeps a cursor into the room's log, as a market-data feed works.
A listener whose whole send is the room's new lines points its send at
the one shared frame, with no copy. Blocks are a skip list on each line,
built from the sender's own block set. Subscriptions are a small slice,
not a map: starting to range over a tiny map cost 100 ns, twice per
listener per pass.

`BenchmarkRoomFanout` (ten lines to 2,000 listeners, one pass): 350 ns
per listener before, 64 ns after, and 2,025 allocations to 2.

The 12,000-person trial, step by step (same load tester):

| Step | CPU time | Peak CPU | Peak memory |
|---|---|---|---|
| Before 2026-12-03 | 72.4 s | 94% | 702 MB |
| Compress each batch once | 51.6 s | 52% | 509 MB |
| One log per room | 47.4 s | 52% | 501 MB |
| Subscriptions as a slice | 45.9 s | 49% | 496 MB |

A correction: the memory first reported for these steps (131, 65, 64 MB,
and in two commit messages) was the memory at the moment of peak CPU,
early in the ramp, not the peak. The numbers above are the peaks. Take a
peak with `sort -n` on its own column.

Now 75% of the CPU is the `write` system calls and Drift's own code is
about 9%. Profile: `profiles/cpu-12000-room-log.pb.gz`.

## Compress each batch once per pass (2026-12-03, Linux)

A profile at 12,000 people showed 35% of the CPU compressing each
listener's batch, though most listeners in a pass get the same batch (the
same shared room lines and presence changes). Messages compress with no
carried-over context, so the same bytes give the same frame. The sender
now compresses a batch once per pass and copies the frame to everyone
else holding it (`internal/fanout/memo.go`). A hit is checked against the
full list of messages, never a hash alone.

`BenchmarkEncodeSharedBatch` (2,000 listeners, the same 3 KB): 8.3 µs to
0.2 µs per listener, and 7 MB to 7 KB allocated per pass.

The 12,000-person trial, before and after (same load tester):

| | Before | After |
|---|---|---|
| Result | fail (1.47% lost) | pass (0.49% lost) |
| CPU, average | 45% | 32% |
| CPU, peak | 94% | 52% |
| Memory, peak | 702 MB | 509 MB |
| Line trip p50 / p99 | 135 / 932 ms | 99 / 274 ms |

Now 60% of the CPU is the `write` system calls themselves (one per socket
per window) and 19% is queueing each room line onto every listener. The
profile is `profiles/cpu-12000-memo.pb.gz`.

The load tester's lines changed for this: they differed only in a number,
and "x12.de" read as a web address, so the spam rules (rightly) refused
them. Lines now differ in a word, after a space.

## One shared sender (2026-12-02, Linux)

These trials ran on Linux (an Ubuntu VM on the same laptop, kernel 7.2),
with SQLite, the server held to one core, and the load generator on the
other cores. It is the same soak test as below: people join at 100 a
second, then stay 90 seconds while 100 of them talk. Only the way sockets
are written changes (`SEND_MODE`):

- **goroutines**: a writer goroutine for each socket (the old way).
- **writes**: one shared goroutine writes every socket, with plain writes
  (`internal/fanout`). This is now the default.
- **ring**: the same shared sender, but each batch goes to the kernel in
  one io_uring call ([gouring](https://github.com/v3danth/gouring)).

| People | goroutines | writes | ring |
|---|---|---|---|
| 8,000 | fail, 6.7% | **pass**, 0% | **pass**, 0% |
| CPU while holding 8,000 | 70-80% | **35%** | 36% |
| Memory at 8,000 | 1.2 GB | **about 295 MB** | about 290 MB |
| 10,000 | fail, 3.6% | **pass**, 0.45% | fail, 47.6% |
| 12,000 | fail, 11% | fail, 60% | fail, 41% |

What we learned:

- **One shared sender is the big win.** It removes a goroutine, a channel
  and a timer for every socket. That halves the CPU and cuts memory to a
  quarter.
- **io_uring is not faster for this.** On Linux, a system call is cheap,
  and most of a send is the kernel's own TCP work. A benchmark of 1,000
  sockets measured the two within about 7%. Under overload, io_uring did
  worse, so it stays an experiment (`SEND_MODE=ring`).
- **The shared sender fails all at once.** When the one core is full (too
  many people joining), every socket falls behind together. Past its limit
  it drops most people at once, while the old way failed a few at a time.
  A deeper queue (2,048 messages for each socket) moved this limit from
  about 8,000 to past 10,000.
- **Joining is now the limit.** Every newcomer gets the list of everyone
  online (about 1.5 MB at 12,000 people). Making that list smaller, or
  sending it in parts, is the next thing to try.

Then three smaller changes (2026-12-03), the same test with plain writes:
the hello sends cards as short arrays (under half the bytes), the write
window grows to 200 ms (it stopped at 100 ms), and block checks skip their
map lookups when neither side blocks anyone.

| People | Before | After |
|---|---|---|
| 10,000 | pass, 0.45% failed, p99 5.1 s | **pass, 0% failed, p99 2.3 s** |
| 12,000 | fail, 60% | fail, 38% |
| 14,000 | not tried | fail, 37% |

At 12,000 the server still fails while people are joining: the core is
full and memory climbs past 2 GB. Joining is still the limit. Next to try:
refuse new joins while the sender is behind (instead of dropping people),
and build the hello once for everyone who joins in the same pass.

Then joining (2026-12-03). A profile taken while 12,000 people joined
showed **compression was 67% of the CPU**: every newcomer's list of everyone
online (about 0.5 MB) was compressed again for them, 100 times a second.
Two changes:

- The list is now its own message ("people"), built and compressed once
  per presence batch (once a second), and every newcomer gets the same
  bytes. It stays exact: anything that changes after it is built is in the
  next presence batch, which every newcomer gets.
- While the sender is a second or more behind, the server answers new
  connections with "busy, try again in 2-6 seconds" (503), instead of
  taking them in and dropping people who are already here. The app retries
  with some randomness.

| People | Before | After |
|---|---|---|
| 12,000 (two runs) | fail, 5% to 38% | **pass, 0% failed both times, p99 about 1 s** |
| 14,000 | fail, 37% | 1.5% failed: 346 newcomers told to wait; nobody in the room dropped, no line lost or late |
| Most memory at 12,000 | 2.2 GB | **about 570 MB** |

The load test does not retry a refused connection, so it counts each one
as a failure. The app does retry.

With the load test retrying a "busy" answer the way the app does (it waits
the server's Retry-After, with some randomness, up to 5 times):

| People | Result |
|---|---|
| 14,000 | **pass**, 0.01% failed; 1,179 waits, everyone got in but 2; p99 1.8 s; 837 MB |
| 16,000 | fail, 1.46%: 146 gave up after 5 tries, 233 lines late; nobody in the room dropped |

**Capacity on one core is now 14,000** (`CAPACITY_USERS` defaults to it). It
was 8,900 before this work.

Then Go's garbage collector. Collecting less often (`GC_PERCENT=200`, Go's
default is 100) with a cap on the heap (`MEMORY_LIMIT_MB=1400`, as on a
2 GB box):

| People | Default collector | GC_PERCENT 200, 1,400 MB limit |
|---|---|---|
| 14,000 | pass, 0.01% failed, 1,179 waits, p99 1.85 s | pass, 0.00%, 267 waits, p99 1.35 s |
| 16,000 | fail, 1.46%; memory up to 2.2 GB | **pass, 0.18% and 0.31% in two runs; memory held at 1.43 GB** |

Go reads its own settings before Drift loads `.env`, so the server applies
these itself at start. `MEMORY_LIMIT_MB=0` (the default) uses 70% of the
machine's memory. **Capacity on one core with a 2 GB box is now 16,000**
(`CAPACITY_USERS` defaults to it).

Kernel memory for the sockets themselves is small. During a 16,000-person
hold, all TCP sockets on the box (32,000: the server's and the load
tester's) used 966 pages, about 4 MB (`/proc/net/sockstat`). A socket's
buffer size (about 212 KB by default) is a ceiling, not memory taken up
front; the kernel allocates only while data waits. So shrinking the buffers
would save almost nothing here, and we did not.

How to run these trials: `docs/perf/design-sqlite-and-event-loop.md`.

## Capacity (one core): 8,900 after batching, 4,900 before

These results are after two changes: presence updates are sent in batches,
and the write window grows with the number of people
(`data/soak-batched.txt`, `data/server-usage-batched.txt`):

| People | Failed | Message p50 | Message p99 | Result |
|---|---|---|---|---|
| 5,000 | 0% | 47 ms | 131 ms | pass |
| 7,500 | 0% | 53 ms | 343 ms | pass |
| 8,700 | 0.22% | 67 ms | 914 ms | pass |
| 8,800 | 0% | 63 ms | 877 ms | pass |
| **8,900** | **0.15%** | **64 ms** | **839 ms** | **pass: capacity** |
| 9,000 | 2.03% | 70 ms | 3.9 s | fail (468 connects timed out, 103 slow) |
| 9,300 | 3.89% | 80 ms | 1.43 s | fail (1,115 connects timed out) |
| 10,000 | 3.19% | 83 ms | 1.26 s | fail (955 connects timed out) |

p50 and p99 mean that 50% and 99% of messages arrived within that time.

No listener (connected person) was dropped in any trial. The limit now is
new connections that time out while people are still joining. Each new
person costs a WebSocket handshake (without TLS) plus a hello, and the hello
lists everyone online.

Peak server CPU was 94%. Peak memory was about 990 MB (about 110 KB per
connection). At 5,000 people the median message now takes 47 ms. Before, it
took 485 ms at 4,900.

`CAPACITY_USERS` now defaults to 8,900 (warning at 7,120).

### Before batching

Soak test: `go run ./cmd/loadtest -soak`. People join at 50 a second. Then
they stay for 5 minutes while 100 of them talk. Each talker sends one line
every 2.5 s, and every line reaches everyone.

A trial fails when 1% or more of connects, connections or messages fail. A
message fails if it is lost or takes longer than 5 s. The server ran with
`GOMAXPROCS=1`. macOS cannot pin a process to one core; on Linux, use
`taskset -c 0`.

| People | Failed | Message p50 | Message p99 | Result |
|---|---|---|---|---|
| 1,000 | 0% | 22.0 ms | 49.7 ms | pass |
| 2,000 | 0% | 22.8 ms | 50.8 ms | pass |
| 4,000 | 0% | 23.1 ms | 79.0 ms | pass |
| 4,500 | 0% | 28.7 ms | 861 ms | pass |
| 4,700 | 0% | 753 ms | 915 ms | pass |
| 4,800 | 0% | 557 ms | 858 ms | pass |
| **4,900** | **0%** | **485 ms** | **1.29 s** | **pass: capacity** |
| 5,000 | 41.8% | 704 ms | 17.4 s | fail (4,782 dropped) |
| 6,000 | 3.69% | 777 ms | 992 ms | fail (840 connects timed out) |
| 8,000 | 10.63% | 796 ms | 932 ms | fail (2,801 connects timed out) |

Peak server CPU was 96%. Peak memory was about 400 MB (about 80 KB per
connection). `data/server-usage.txt` has CPU% and RSS (memory in use) every
5 s. From about 4,600 people, nothing fails, but the core is fully busy and
messages take half a second.

Monitoring warns at 80% of `CAPACITY_USERS` or at 0.5% failing. It is
critical at 100% or at 1%. We checked this at the old limit: the warning
fired at 4,000 people (`data/soak-verify*.txt`).

## Before and after the optimisation pass

Micro benchmarks (`data/bench-before.txt`, `data/bench-after.txt`). "allocs"
means memory allocations:

| Benchmark | Before | After |
|---|---|---|
| Filter on a clean English line | 3.40 µs, 40 allocs | 1.30 µs, 3 allocs |
| Filter on Hindi | 7.21 µs, 48 allocs | 4.06 µs, 3 allocs |
| Face SVG (v3) | 191 µs, 2,926 allocs | 104 µs, 378 allocs |
| Room message, 100 members | 7.37 µs, 18 allocs | 2.71 µs, 6 allocs |
| Arrival, 1,000 online | 224 µs | 192 µs |

HTTP, 16 clients per target (`data/load-before.txt`, `data/load-after.txt`):

| Target | Before | After |
|---|---|---|
| GET / | 50.8k req/s | 59.8k req/s |
| GET /me (signed in, offline user) | 12.6k req/s, p99 6.7 ms | 30.4k req/s, p99 1.7 ms |
| GET /app.js (gzip) | 6.0k req/s | 6.7k req/s |

Crowded room, 1,000 people, 100 talking (`data/load-room.txt` to
`load-room5.txt`, profiles `flame-room.pb.gz` and `flame-room-final.pb.gz`):

| | Before | After |
|---|---|---|
| Server CPU over the run | 20.3 s | 14.4 s |
| Joining p50 / p99 | 75 ms / 379 ms | 13 ms / 93 ms |
| Message trip p50 | 4.8 ms | 22.9 ms (the 40 ms write window) |

Last-seen writes went from about 2,000 statements to about 5 per 5 s. The
message writer handled 54k messages a second in our test.

## Where the CPU goes now

Latest room profile (`flame-room-final.pb.gz`):

| | Share |
|---|---|
| Writing to sockets (`writePump` -> `write`) | 75% |
| Waiting for ready sockets (`kevent`) | 11% |
| Scheduler | about 8% |
| Reading sockets | 1% |

The server encodes each room message once. It puts the same bytes in every
listener's queue. The cost is one `write` system call per listener per
40 ms window.

## Hidden tabs are written to once a second (2026-12-06)

The profile at 3,000 people showed 88% of CPU in the kernel's `write`,
so fewer writes was the lever, not faster Go code. Writes were already
coalesced per window (40-200 ms, `coalesceWindow`), which keeps writes a
second level as the crowd grows. What was left: a tab nobody is looking at
(a phone in a pocket, a background tab) still got a write every window.

Now the page sends `{"type":"hidden","hidden":true}` when the tab is
hidden, and the shared sender (`internal/fanout`, `BackgroundEvery`)
writes to it at most once a second; coming back flushes at once. It never
waits so long that a socket could be dropped as too slow.

Same build, 3,000 in a room, 300 talking, `GOMAXPROCS=1`, macOS, runs in
turns after a warm-up (`cmd/loadtest -hidden 0.5` hides half the
listeners; the talkers stay visible, so the message trip is measured on
screens someone is looking at):

| Hidden listeners | Server CPU | Message p50 | Message p99 | Frames delivered/s | Dropped |
|---|---|---|---|---|---|
| none | 27.6%, 30.6% | 41.2-41.6 ms | 77.2-77.3 ms | 430-433k | 0 |
| half | 17.8%, 16.9% | 40.2-40.5 ms | 75.1-83.6 ms | 430-433k | 0 |

About 40% less CPU when half the room is hidden, with the same frames
delivered. Real crowds on phones are mostly hidden at any moment, so the
gain in production should be at least this. Data:
`data/hidden-tabs-2026-12-06/`. Tests:
`internal/fanout/background_test.go`.

## Ideas examined and rejected

- **SIMD for broadcast.** SIMD lets the CPU work on many bytes at once. But
  nothing is done per recipient: the frame is encoded once, and frames from
  server to client are not masked. The cost is the system call for each
  socket, and SIMD does not help with that. Go already uses SIMD where it
  matters (AES for TLS, SHA-256, `bytes.Index`).
- **One shared socket for broadcasts, and a separate one for reads.** A TCP
  connection joins exactly two ends. So the kernel cannot send one write to
  many people. Multicast works only with UDP on local networks, and browsers
  cannot use it. A WebSocket already sends and receives at the same time,
  with separate read and write goroutines. A second socket would double the
  connections and still need N writes.
- **Fewer sockets.** At 4,900 people, sockets used 7% of the file-descriptor
  limit and about 20 MB of kernel socket memory. CPU is the limit, not
  sockets. Closing idle connections makes things worse: a reconnect costs
  about 4 times as much as a request on a kept-alive connection.
- **Grouped reads.** Reads are 1% of CPU. The netpoller (Go's code that
  waits for sockets) already reports all ready sockets in one call.
- **Grouped writes across sockets.** This needs io_uring, which is Linux
  only and outside Go's network code. That means a rewrite. Writes are
  already grouped per socket.
- **HTTP/2 for chat.** gorilla/websocket cannot run over it, and it saves no
  writes. Use it at the proxy for pages and images.
- **HTTP/3 / WebTransport.** Packet handling and encryption move from the
  kernel into our process. That means more CPU per byte, and CPU is already
  our limit.
- **Denormalizing tables** (keeping extra copies of data to avoid joins).
  Live traffic reads no tables: room history is in memory, online profiles
  come from the hub, and messages are written in batches. The joins that
  remain are `Recent` (run once at startup) and `selectUser` (two
  primary-key lookups for an offline user). Removing them would save
  microseconds, but we would risk two copies of the photo key. Admin counts
  are a cold path (rarely run).
- **`checkConnLiveness=false`.** +2%, which is within noise. We reverted it.
- **PGO (profile-guided optimization), 2026-12-06.** We took a 40 s CPU
  profile with 3,000 people in one room and 300 of them talking
  (`GOMAXPROCS=1`, macOS), built with `-pgo` and ran the same load in
  turns: plain, PGO, plain, PGO, plain, PGO, plain.

  | Build | Server CPU | Message p50 | Message p99 |
  |---|---|---|---|
  | Plain (runs 2-4; run 1, 44%, was a warm-up) | 35%, 29%, 30% | 42-44 ms | 78-89 ms |
  | PGO (runs 1-3) | 27%, 30%, 29% | 41-42 ms | 76-78 ms |

  There is no difference beyond noise. The profile says why: 88% of CPU is
  the kernel's `write` call (`syscall.rawsyscalln`), 6% is `kevent`, and
  Drift's own Go code is about 3%. PGO only speeds up Go code. We did not
  add a `default.pgo`: it would slow every build and need refreshing, for
  nothing. Try again if a profile ever shows Go code above about 30% of
  CPU. Data: `data/pgo-2026-12-06/`, profile:
  `profiles/cpu-3000-talk300-2026-12-06.pb.gz`.
- **Splitting the hub's lock, 2026-12-06.** The mutex profile (now on
  whenever `PPROF_ADDR` is set) showed 38 ms of lock waiting in 30 s with
  1,000 people and 100 talking, all in the shared sender's queue hand-off.
  The block profile showed only background loops idling between ticks.
  The hub's single lock is not a bottleneck, so it stays simple. Profile:
  `profiles/mutex-1000-2026-12-06.pb.gz`.

## Levers applied after this baseline

1. **Presence sent in a batch once a second**
   (`internal/chat/presence.go`). One batch of 50 joins to 5,000
   listeners takes 0.31 ms and 106 allocations (`BenchmarkFlushPresence`).
   Before, each join was sent to everyone on its own (0.25 ms per arrival
   at 1,000 online).
2. **The write window grows with the number of people.** It is 40 ms up to
   2,000 online. Then it adds 20 µs per person. From 5,000 online it is
   100 ms (`coalesceWindow` in `internal/chat/client.go`). Messages
   that arrive inside the window are sent together.
3. Together, these raised capacity from 4,900 -> 8,900 on one core.

Checked and not changed:

- **One socket per person across tabs** was already built. The tab used
  last takes the connection. Other tabs show "Drift is open in another tab".
- **MySQL pool 25 vs 5** (`data/pool-ab.txt`, runs mixed in turn, one
  core): 5 gave a slightly better median and a worse p99. Both are within
  noise. The app uses the single core, not MySQL. The default stays 25;
  `MYSQL_MAX_CONNS` sets it.

## Next levers

1. Make joining cheaper. Each new person's hello carries the card of every
   person online (about 1 MB at 9,000 online). Send it in pages, or send
   cards only for people on screen.
2. Run the soak test again on Linux, the production OS.
3. io_uring writes, but only if one server is still not enough.
- [static-files.md](static-files.md): web files served from memory, the disk looked at once a second at most.
- [browser-research-2026-12.md](browser-research-2026-12.md): Chrome, Firefox and Safari guidance checked against Drift; prerender on hover, stale-while-revalidate, dvh on iPhone.
- [database-indexes.md](database-indexes.md): nine unindexed foreign keys; deleting 2,000 guests 12 s -> 47 ms, 2,000 photos 46 s -> 8 ms.
- [ui-tonight.md](ui-tonight.md): the Tonight screens measured; a chat burst 137 ms -> 32 ms.
