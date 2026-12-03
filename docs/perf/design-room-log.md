# Design: one log per room

## Problem

A room line goes to every listener in the room. Today the hub loops over
every member and queues the line on each connection: a lock and an append
per listener, and the hub's main lock is held for the whole loop. At
12,000 people that is 12,000 lock-and-append steps per line, and it was
19% of the CPU after batches were compressed once (`docs/perf/README.md`,
2026-12-03). While the loop runs, nobody can join, leave or knock.

## Idea

Do what a market-data feed does: publish once, let each reader keep its
own place. Each room gets a **topic** in the shared sender: an append-only
log of its messages. A connection that joins the room is a subscriber with
a cursor (how far it has read). Publishing a line is one append under the
topic's own lock. In each pass the sender gives every subscriber the log
from its cursor on, then moves the cursor.

The work per line drops from O(listeners) to O(1). The work per pass stays
O(listeners), but a pass carries every line of its window (one write per
socket either way), and the compressed frame for "the log from cursor X"
is made once and shared (`memo.go`), since most subscribers share a cursor.

## Rules that must not break

- **Blocks.** Someone must never get a line from a person on either side
  of a block. Each log entry carries a skip list: the subscribers that
  must not get it, worked out by the hub when it publishes (from the
  sender's block set, almost always empty). A subscriber in any skip list
  in the pass gets its own filtered copy; everyone else shares.
- **Order inside a room.** Lines, "removed" events and closing all go
  through the same log, so a removal never arrives before its line.
- **History first.** On join the hub, under its lock, takes the history
  snapshot and subscribes with the cursor at the log's end. A pass sends a
  connection's own queue (history, DMs, presence) before its room log, so
  history always comes before newer lines and no line is in both.
- **Slow readers.** A subscriber whose cursor falls more than `MaxQueue`
  entries behind is dropped, exactly like a full queue today. A backlogged
  socket keeps its cursor until its backlog is sent.
- **Memory.** After each pass the log drops entries every subscriber has
  read.
- **Plain sockets.** A connection the sender could not take (no file
  descriptor) still gets lines one by one, as now.

## Trade-off

Across a connection's own queue and its room logs, order holds within
each, not between them: a DM queued just after a room line may arrive just
before it, within one window (at most 200 ms). Nothing in the client
depends on that order.

## Measure

`BenchmarkRoomFanout` (publish one line to N listeners) before and after,
then the 12,000-person trial: CPU, memory, p99.
