# MDN JavaScript performance review

Date: 2026-12-06. We checked Drift against MDN's "JavaScript performance
optimization" guide
(https://developer.mozilla.org/en-US/docs/Learn_web_development/Extensions/Performance/JavaScript).

## Already done

- No framework; dead code removed.
- Built-in browser features: `<dialog>`, CSS animations.
- Brotli, compressed ahead of time and served from memory.
- One bundle with `modulepreload`; module scripts behave like `defer`.
- The face-blur library loads with `import()` only when needed.
- The sign-up puzzle runs in a Web Worker.
- DOM changes are batched (chat scroll once per frame; Tonight changes one card).
- `prefers-reduced-motion` is honoured.

## Changed

### 1. The staff desk loads only for staff

The desk (about 41 KB, `web/desk/desk.js` and `overview.js`) was in every
visitor's download. Now `session/screens.js` loads it with `import()` when
staff open `#desk`. The server's bundler (`internal/static/bundle.go`) turns
on esbuild code splitting and serves each `chunk-<hash>.js`, cached forever.
Code shared by the room and the desk goes in a chunk that `app.js` needs at
startup; the page preloads it, so it downloads next to `app.js`, not after.

| Production download for a visitor | Before | After |
|---|---|---|
| JavaScript, raw | 118 KB (one file) | 102 KB (app.js 44 KB + shared 58 KB) |
| JavaScript, gzip | 43 KB | 39 KB (35 KB with brotli) |
| Desk chunk (staff only, on first open) | in the bundle | 21 KB raw, 7.7 KB gzip |

Unbundled (development), the JS loaded at startup went from 273 KB to 246 KB.

Tests: `TestLazyImportIsSplitIntoACachedChunk`,
`TestPagePreloadsSharedStartupChunk`, and the desk e2e tests (bundled and
unbundled).

### 2. One click listener for all Tonight cards

Each card had two click listeners (open the card, Knock). Now the list has
one (`onTonightClick` in `web/room/people.js`), and each button says what it
does in `data-act`. With 5000 online that is up to 10000 fewer listeners.
The time to enter did not move in a way we can measure (5000 online: 30 ms
laptop, 51 ms phone), so the gain is memory and simpler code.

### 3. Long tasks: no change needed

MDN calls a task over 50 ms long. `tools/uibench` now reports the longest
task on entering. Even on the 4x slower phone with 5000 online, no task is
over 50 ms: the cards are already built in short idle-time slices. The 120
ms of total work is split, not one block, so taps stay responsive.

Raw numbers: `docs/perf/data/ui-bench-mdn-after.txt`.

## Second pass: the js-perf skill checklist (2026-12-06)

Checked against `~/.claude/skills/js-perf`. Already in place:

- Off-screen cards skip layout and paint (`content-visibility: auto` with
  `contain-intrinsic-size`).
- Flag images have a width and height.
- Fonts are self-hosted with `font-display: swap`. A preload was tried
  and made the first paint 150-550 ms later, so there is none.
- No `unload` listeners.
- No touch or wheel listeners that could block scrolling.
- Every interval is cleared.
- The page sends `Cache-Control: no-cache`, not `no-store`.

Changed:

- **Back/forward cache.** An open WebSocket stops the browser from keeping
  the page, so Back reloaded Drift from scratch. `web/core/socket.js` now
  closes the socket when the page is saved (`pagehide` with `persisted`)
  and reconnects at once when it is restored (`pageshow` with
  `persisted`). **Not verified yet**: the headless test browser never uses
  this cache (even a plain page is not restored), and full Chrome is not
  installed here. The BroadcastChannel used between tabs may also block
  the cache. Check on a real phone with DevTools > Application >
  Back/forward cache.
- **Long animation frames.** `tools/uibench` now records long animation
  frames: the worst slow-frame blocking time and the time scripts forced
  style and layout. On entering, even with 5000 online on the 4x slower
  phone, both are 0: no slow frames and no forced layout. A test frame
  made slow on purpose was caught (71 ms), so the measurement works.
