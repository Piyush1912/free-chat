# Bits audit (2026-12-05)

Where Drift spends bytes and work it does not need to. Every size below was
measured. The biggest wins are in what is **sent to everyone**, because each
byte there is multiplied by the people in the room.

## Done today

| What | Before | After |
| --- | --- | --- |
| Sign-in check on every request | 3,390 ns, 49 allocations | 464 ns, 3 allocations |
| Session token | 166 characters | 44 characters |
| HMAC (token, photo tickets, IP hash) | built from the key each time, 6 allocations | key state reused, 0 allocations |
| Saving room lines | 238,000 a second | 277,000 a second (two indexes skip room lines) |
| A room line, sent to everyone in the room | 165 bytes | 95 bytes (short array form, time read from the id) |
| A card, in the people list | 113 bytes | 70 bytes (no face address or tier) |
| A presence notice, sent to everyone online | 280 bytes | 138 bytes (short card) |
| Device writes on connect | 2 writes each time | none for a browser seen in the last hour; the rest in one batch every 5 seconds |

## Worth doing

Items 1 to 5 of the first audit are done (table above). The building cost
of a card also fell: the server no longer draws a face mark for every
card it makes.

## Measured, not worth it

| Idea | Why not |
| --- | --- |
| A hand-written parser for incoming chat frames | Parsing takes 350 ns. At 10,000 lines a second that is 0.35% of a core, against 75% for socket writes. A parser for untrusted input would carry real risk for no measurable gain. |
| Whole-number timestamps instead of text in the database | The hot table (messages) stores no timestamp at all; the time is in the id. The rest are written a few times per person. |
| Shorter IP and device hashes (32 to 16 bytes) | Written once per sign-up or browser. Too little to measure, and it needs a data migration. |
| Number codes for karma event names | Karma events are a few per person per day. |
| Shorter signatures to save time | The signature takes 107 ns. The time went on JSON and allocations, not the cryptography, and a shorter tag would let people forge sessions. |
