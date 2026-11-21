# Playbook: measure, model, simulate

This is a general way to make an app fast and correct. It is not only for
Drift. You can copy it into any project. CLAUDE.md sets the coding rules.
This file sets the order of work.

The loop is always the same:

1. Model the behaviour, so bugs have nowhere to hide.
2. Simulate real users, so bugs show up without waiting for real users.
3. Measure, so you fix what is really slow, not what looks slow.
4. Change one thing. Measure again. Keep the benchmark.

## 1. Model UI behaviour as state machines

Some UI state changes over time: a chat, a request, a connection, a wizard,
a page. Treat each one as a machine. A machine is a table of
`state -> event -> next state`.

A loose status string that several handlers change directly is already a
bug, even before anything goes wrong.

Rules:

- Use one table for each thing that changes. Keep it as data, not as a long
  chain of `if`s:
  ```js
  const chat = {
    none:     { knock: 'outgoing', knocked: 'incoming', left: 'gone' },
    incoming: { reply: 'open', decline: 'none', left: 'gone' },
    // ...
  };
  ```
- One tiny helper applies moves: `createMachine(name, table, initial)`.
  Its `send(event)` returns whether the move was allowed. Do not add a
  library unless the project already uses one.
- If a move is not in the table, refuse it and report it. In development,
  make it loud: a console error and a toast (small pop-up) on the page.
  Then you see every unplanned path the first time it happens.
- Rendering reads the state. It never decides the state. Handlers send
  events. They never set the state directly.
- The server stays the source of truth. Give every machine one `sync`
  event. `sync` is allowed from any state. It brings back the server's view
  after a reconnect or reload.
- For each state, decide on purpose what survives a reload. Write it down.
  "Comes back empty after refresh" is a missing state, not a missing
  feature.
- Draw each table in a design doc (Mermaid `stateDiagram-v2`), next to the
  problem it solves. Go through every state and ask: "How does the user get
  out of here?" A state with no way out, or a way out nobody planned, goes
  on the bug list.
- Unit-test the tables as plain data. Check that every listed move lands
  where the doc says. Check that a sample of unlisted moves is refused.

## 2. Simulate users to find bugs

Clicking by hand finds the normal path. Scripted users find the rest.

- Build a simulator (`cmd/simulate`). It runs bots that join, act,
  reconnect, leave and come back. A small decision function drives them.
  Keep that function pure (no side effects) and unit-tested.
- Run it against a dev server with the machines in loud mode. Every refused
  move it causes is a real bug, and you have a script that repeats it.
- Include the hard cases: two users acting at the same moment, a reload in
  the middle of an action, the other side leaving, a blocked user, a slow
  network.
- Keep the simulator in the repo. Run it again after every change in
  behaviour.

## 3. Measure before changing anything

Never optimise from a feeling. Get a number. Find where the time goes. Then
change the code.

Tools, from cheapest to most realistic:

- Micro benchmarks (`go test -bench=. -benchmem`) on the hot functions (the
  code that runs most often): encoding, the join path, caches, query
  builders. Report ns/op, B/op and allocs/op.
- A load tester (`cmd/loadtest`). It reports p50/p95/p99 latency (the time
  that 50%, 95% and 99% of requests stay under). It has a hammer mode to
  find the breaking point at real scale (for example 1000 users online).
- Profiles: run `pprof` on a loopback-only address (only reachable from the
  same machine), turned on by an env var (`PPROF_ADDR`). Never put it on the
  public listener. Capture CPU, heap, allocs, mutex and block profiles while
  the app is under load.
- Browser: use the Performance panel for long tasks, layout thrash and
  paint. Use the Network panel for payload size and request count.

Write down the baseline (the starting numbers) before the change. Every
performance claim in a commit needs before and after numbers from the same
machine, for example:
`arrival at 1000 online 1.69 ms -> 0.17 ms`. Keep the benchmark that proved
it. Then if it gets slower again, `go test -bench` shows it.

## 4. System design levers

A lever is a known way to make things faster. Check them in this order,
which is roughly the order of how much they usually help. Use one only where
a profile points to the problem.

Do less work:

- Cache the encoded result, not only the data. If every arrival encodes N
  records again, cache each encoded record and join the cached pieces.
- Skip writes that change nothing. Compare before you write. Skip the
  re-read when nothing changed.
- Query only what you need now: only online users, only the visible page,
  only the needed columns.
- Give every cache a size limit and a rule for removing old entries.
  Approximate LRU (look at a few random keys and remove the oldest) is
  simpler than exact LRU (least recently used) and almost as good.

Fewer round trips:

- One DB round trip, not N. Use a batch, a join, or `IN (...)`.
- Combine small network writes into one frame or one flush.
- If the driver supports it, put the DB parameters into the query on the
  client side. This removes the extra "prepare" round trip.
- Make the idle connection pool the same size as the open limit. Then
  bursts do not need to open new connections.

Fewer bytes and allocations:

- Compress only above a size threshold. Small frames cost more to compress
  than to send.
- Reuse buffers with a pool (`sync.Pool`) on hot write paths.
- Serve static files from memory, gzipped in advance, with an ETag. Mark
  files with a content hash in their name (fingerprinted assets) as
  immutable.

Stay up under load:

- Put timeouts on every dial, read and write. Put limits on every queue,
  body and input.
- Do no I/O while you hold a lock. Copy what you need, unlock, then write.
- One slow client must never block the others. Give each client its own
  send queue. Drop messages or disconnect the client when the queue is
  full.

Client:

- Update the DOM in small pieces. Never rebuild a whole pane for one
  change.
- Group DOM writes per frame. Read the layout before you write to it.
- Animate only `transform` and `opacity`, so the compositor (the part of
  the browser that draws layers) does the work.
- Cache values you compute from other data (parsed names, formatted
  notes). Clear them on the event that changes them.

## 5. Order of work for a change

1. Write down the problem, the constraints and the trade-off. Write a short
   design doc for anything bigger than a fix.
2. Draw or update the state tables that the change touches.
3. Add or update the benchmark and the simulator script for it.
4. Record the baseline numbers.
5. Make the change. Use one lever at a time.
6. Run the benchmarks, the load test and the simulator again. Keep the
   change only if the numbers got better and no refused moves appeared.
7. Run the checks in CLAUDE.md (gofmt, vet, golangci-lint, tests, ESLint).
8. Commit, and put the measured before and after numbers in the message.

## 6. What not to do

- Do not optimise a cold path (code that rarely runs) if it makes the code
  harder to read.
- Do not add a cache without a size limit and a rule for clearing it.
- Do not claim a speedup without numbers. Do not keep a speedup whose
  benchmark was deleted.
- Do not let a handler set UI state directly, not even "just this once".
- Do not put pprof, simulators or load tools on a public address.
