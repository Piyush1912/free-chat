# Browser performance research: Chrome, Firefox, Safari (2026-12-06)

What the browser makers' own docs say about caching, loading and runtime
speed, checked against Drift's code. Support versions come from MDN's
browser-compat-data. Where the two research passes could not open a page,
the point is marked unverified.

## Already done in Drift

| Advice | Drift | Source |
|---|---|---|
| Hashed files `max-age=31536000, immutable`; HTML `no-cache` with an ETag | yes (`internal/static`) | developer.mozilla.org/en-US/docs/Web/HTTP/Guides/Caching |
| An explicit Cache-Control on every response, never `no-store` as a default | yes: app `no-cache`, pages `public`, API `no-store` only on signed-in answers | same |
| `Vary` only on `Accept-Encoding` | yes | same |
| Brotli and gzip, made once | yes | developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Content-Encoding |
| modulepreload for start-up chunks | yes | web.dev |
| No `unload` listener (Firefox drops the page from the back/forward cache) | none in web/ | web.dev/articles/bfcache |
| Close the WebSocket on `pagehide` (persisted), reopen on `pageshow` | yes. Chrome 149+ and Safari no longer need it; Firefox still does | web.dev/articles/bfcache |
| Yield in long work, fall back where `scheduler.yield` is missing (Safari) | Tonight builds cards in slices with `requestIdleCallback` + timeout, `setTimeout` on Safari | web.dev/articles/optimize-long-tasks |
| `content-visibility: auto` with `contain-intrinsic-size: auto` | yes, on the card list | developer.mozilla.org/en-US/docs/Web/CSS/content-visibility |
| Voice notes in the format each browser records (Safari: audio/mp4) | yes, both accepted | MediaRecorder.isTypeSupported |

## Changed today

1. **Public pages: `stale-while-revalidate=86400`.** A returning visitor
   sees the page at once while it is fetched again behind. Chrome 75,
   Firefox 68.
2. **Public pages prerender the app on hover.** A `Speculation-Rules`
   header (not an inline script, so the content security policy stays
   strict) points to `/speculation-rules.json`: prerender `/` with
   eagerness `moderate`, which starts when the pointer rests on a link.
   The app's modules are then loaded before the click. The app waits for
   `prerenderingchange` before it boots, so a saved login never connects
   or shows its owner online on a hover. Chrome only; Firefox (prefetch in
   preview) and Safari ignore it. Test: `TestPagesPrerenderTheApp`.
3. **iPhone: `dvh` for sheets, the photo viewer and document pages.**
   `100vh` on iOS is the height with the toolbar hidden, so the bottom of
   a tall sheet could sit under it. `100dvh` is the visible height; `vh`
   stays as the fallback for older browsers.

## Looked at and not done

- **A service worker.** With hashed files cached a year and a `no-cache`
  page, it would add offline support only, and a chat needs the network.
  It adds start-up work and update pitfalls (web.dev, service worker
  caching). Worth it only for an offline screen.
- **103 Early Hints.** It helps when the server takes time to build the
  page; Drift's page is built once and served from memory in microseconds.
  It also needs HTTP/2 through HAProxy end to end.
- **Compression Dictionary Transport** (Chrome 130, Firefox 161). It makes
  an update download only the difference from the last bundle. Worth
  measuring once updates are frequent and the bundle is bigger; needs a
  zstd or Brotli dictionary encoder in the Go build.
- **zstd.** Brotli at build time is already smaller for static files; zstd
  wins on dynamic compression, which Drift does not do.
- **`immutable` differences.** Firefox honours it; Chrome stopped
  revalidating on reload instead. Both avoid 304 storms, nothing to do.
- **LoAF everywhere.** Long Animation Frames exist only in Chrome. The UI
  benchmark's LoAF numbers are Chromium-only; Event Timing (INP) now works
  in all three (Safari 26.2), so a cross-browser INP check is possible.
- **`isInputPending`.** web.dev no longer recommends it. Drift does not
  use it.
- **localStorage on the main thread** (Firefox docs). Drift keeps a few
  small keys there; IndexedDB would matter only for large data.

## Support gaps to remember

- Safari: no `scheduler.yield`, no `scheduler.postTask`, no
  `requestIdleCallback` on iOS, no LoAF, `content-visibility` only from 18.
- Firefox: no LoAF, no NotRestoredReasons, no prerender.
- Firefox still blocks the back/forward cache on an open WebSocket.

## Sources

- developer.mozilla.org/en-US/docs/Web/HTTP/Guides/Caching
- web.dev/articles/service-worker-caching-and-http-caching
- web.dev/articles/bfcache
- developer.mozilla.org/en-US/docs/Web/API/Speculation_Rules_API
- developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Status/103
- developer.chrome.com/blog/shared-dictionary-compression
- firefox-source-docs.mozilla.org/performance/bestpractices.html
- web.dev/articles/optimize-long-tasks
- developer.mozilla.org/en-US/docs/Web/API/PerformanceEventTiming
- developer.mozilla.org/en-US/docs/Web/CSS/content-visibility
- github.com/mdn/browser-compat-data (support versions)
