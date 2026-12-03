# Design: read every socket from one epoll loop

## Problem

Writes already go through one shared sender, but every connection still
has a goroutine blocked reading it: its stack and read buffer are most of
the ~25-30 KB each person costs. At 24,000 people on one core the server
peaked at 1,201 MB against a 1,400 MB cap (a 2 GB box), with the CPU at
50% in the hold. Memory is the next ceiling; reads are rare (a line every
few seconds), so they do not need a goroutine each.

## Idea

On Linux, one goroutine waits on an epoll set holding every socket the
shared sender owns. When a socket is readable it reads into one shared
64 KB buffer and parses WebSocket frames there. An idle connection holds
no goroutine and no read buffer, only a small struct.

- **Frames** (`wsread.go`, platform independent): client frames are
  masked; text and binary messages may be fragmented, with control frames
  (ping, pong, close) allowed between fragments; control frames are at
  most 125 bytes and never fragmented. A frame split across reads keeps
  only its own bytes. Messages over the limit close the connection.
- **Compression:** the upgrader only agrees to permessage-deflate with no
  context takeover, so each compressed message inflates on its own, with a
  pooled inflater and the same size limit after inflating.
- **Order and blocking:** commands from one person run in order, on a
  short-lived goroutine that exists only while that person has messages
  waiting; the loop never runs a command itself (some touch the database).
  A person with too many messages waiting is closed.
- **Ping, pong, close:** a ping is answered through the sender; a close is
  answered and the connection finished. Anything read counts as alive; a
  connection silent for longer than the pong wait is closed, as the read
  deadline does today.
- **Closing safely:** a socket is removed from the epoll set and the map,
  under the reader's lock, before its descriptor is closed, and every read
  happens under that lock, so a reused descriptor number can never be read
  as the old connection.

## Fallback

macOS, a server without the shared sender, and sockets the sender could
not take keep today's reader goroutine. The chat code does not change
apart from where messages come from.

## Trade-off

A hand-written frame parser instead of the library's: it gets unit tests
for every rule above and a fuzz test, and the library still does the
handshake.

## Measure

Peak memory and CPU at 24,000, 28,000 and 32,000 people with the 1,400 MB
cap, before and after.
