# Static files from memory

Written 5 December 2026.

## What was there

- Every web file (app.js, CSS, icons) is read once, compressed once and
  kept in memory. Requests are served from memory.
- But every request still asked the disk "did this file change?"
  (`os.Stat`). That is a system call per request, and two for a folder.
- robots.txt and sitemap.xml are built once at start-up and kept in
  memory. They never touch the disk.

## What changed

- On a live site (`BUNDLE_WEB` on), a file is looked at on disk at most
  once a second. In between, it comes straight from memory.
- A path that is not there is remembered as missing for one second too.
  So bots asking for made-up paths (`/wp-login.php`) cost no disk call
  each. At most 4,096 missing paths are remembered; the list is emptied
  when full.
- Development (`BUNDLE_WEB` off) still looks every time, so an edit shows
  on the next reload.
- An edit on a live site shows within about one second. The bundled
  app.js already worked this way (`recheckEvery` in
  `internal/static/bundle.go`).

## Code

- `internal/static/static.go`: `fresh`, `isKnownMissing`, `noteMissing`.
- Tests: `TestLiveSiteTrustsRecentLookAtDisk`,
  `TestDevelopmentLooksAtDiskEveryTime`.
