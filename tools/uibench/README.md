# uibench: how fast is the web page?

This tests only the page in the browser. No Go server and no database run.
The script serves the files in `web/` itself. A fake WebSocket inside the
page acts as the server, so every run gets the same people and messages.

## Run it

You need Node 18 or newer. Install Playwright without changing the repo:

```sh
npm i --no-save playwright-core
npx playwright-core install --only-shell chromium
node tools/uibench/uibench.mjs --out docs/perf/data/ui-bench.txt
```

You can also install `playwright-core` in a scratch folder and link its
`node_modules` folder into `tools/uibench/`.

Options:

- `--web DIR` tests another copy of the web folder (default: `web/`).
- `--runs N` runs each test N times (default 5). `--quick` runs it once.
- `--profile hello5000|churn|busy|dm --out FILE` saves a CPU profile of
  one test on the slow CPU. Open it in Chrome DevTools, Performance tab.

A full run takes about 5 minutes. Each test runs in a fresh page. The table
shows the middle result (median) and the worst one.

"Laptop" is this computer. "Phone" makes the CPU 4 times slower, like a
mid-range phone.

## What the numbers mean

1. **Cold load**: the page opens for someone who was here before.
   - First / Largest Contentful Paint: when the first thing, and the
     biggest thing, appear on screen.
   - DOMContentLoaded: when the HTML has been read.
   - JS and CSS bytes: the size of the code, before and after gzip.
2. **Enter the room** with 100, 1,000 or 5,000 people online.
   - hello to painted frame: from the server's welcome message to the room
     on screen. Waiting for the next frame alone takes up to 17 ms, so
     about 17 to 33 ms is the lowest possible.
   - handler (script only): the JavaScript alone.
   - main thread busy: JavaScript plus style, layout and paint.
   - DOM nodes and JS heap: how much the page holds afterwards.
3. **Churn**: 30 rounds of 50 people joining, editing their card or
   leaving. Time spent per round.
4. **Busy room**: 40 room messages a second for 10 seconds.
   - long tasks: times the page froze for more than 50 ms.
   - frames slower than 20 ms: moments where scrolling would stutter.
   - main thread busy: how much of the time the page was working. Near
     100% means the page cannot keep up.
   - LayoutCount, RecalcStyleCount: how often the browser redid layout
     and styles.
5. **DM chat**: 200 private messages, first all at once, then one by one.
6. **Faces**: enter a room of 1,000 or 5,000 people and wait 3 seconds.
   Counts the face pictures the page asked for. Cards off screen are not
   drawn, so this should stay near the number of cards on screen.

The page loads its fonts from `web/fonts/`. Any request to another site
is refused and listed under "Problems seen".

Lower is better for every number except "bubbles drawn".
