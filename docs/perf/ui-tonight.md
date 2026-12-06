# The Tonight screens: UI speed

Written 5 December 2026. Numbers from `tools/uibench` (one run each,
`--quick`), same laptop, before and after. Full tables:
[data/ui-bench-tonight-before.txt](data/ui-bench-tonight-before.txt) and
[data/ui-bench-tonight-after.txt](data/ui-bench-tonight-after.txt).

## The benchmark had to follow the new screens

- The chat test clicked the oldest person's card. Tonight lists the
  newest first and builds older cards later, so the card was not there.
  It now knocks on the first card shown and opens the door with a fake
  server frame (`openBenchChat` in `tools/uibench/uibench.mjs`).
- The busy-room test now opens the Lounge tab first; Tonight shows first.

## 1. A burst of chat messages forced a layout per message

- Profile (phone CPU): 398 ms of 590 ms was `scrollHeight`. Each new
  bubble read the scroll position right after the last one was added,
  so the browser laid out the chat 200 times.
- Fix (`web/room/chats.js`): read "was the reader at the bottom?" once
  per frame, before any write, and scroll to the end once, in the next
  frame.
- 200 messages in one go, to the painted frame: **137 ms -> 31.9 ms**.
  One message at a time: **3.8 ms -> 0.5 ms** each (worst 5.3 -> 1.9).

## 2. "N here now" sorted everyone on every change

- The count reused the full Tonight list, which sorts.
- Fix (`web/room/tonight.js` `hereCount`): count without sorting.
- Churn at 1,000 online, phone: 19.7 ms -> 18.6 ms a batch. Small,
  because the count already ran at most once a frame.

## Already fine, left alone

- Entering with 5,000 online: 29 ms to the painted frame on a laptop,
  49 ms on a phone. Only the first 60 cards are built at once (3,972 DOM
  nodes, against 67,024 in the old two-pane layout of November).
- Busy Lounge, 40 lines a second: no long tasks, no slow frames.
- Face images: 41 requested for 1,000 or 5,000 online (cards off screen
  are not drawn).
- The live-site bundle is 118 KB, 43 KB gzipped. The desk (about 21 KB
  before gzip) only staff use; splitting it out is possible later.
