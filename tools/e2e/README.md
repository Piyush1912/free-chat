# e2e: press every button, check every screen

This suite drives real browsers through Drift, against a real server and
the real database. It walks the state machines in
[docs/test-plan.md](../../docs/test-plan.md). Each test names the moves
(ids like `REPORT-6`) it walks. At the end the runner prints every move
in the plan as passed, failed or not covered, with the reason.

## Run it

You need Go, Node 18 or newer, and a dev database (the one `.env` points
at). Install Playwright without changing the repo:

```sh
npm i --no-save playwright-core
npx playwright-core install --only-shell chromium
node tools/e2e/run.mjs
```

You can also install `playwright-core` in a scratch folder and link its
`node_modules` folder into `tools/e2e/`.

The runner:

1. builds the server (`go build -o $TMPDIR/drift-e2e-server ./cmd/server`);
2. starts it on a free port, from the repo folder, so it reads `.env` and
   uses the dev database;
3. runs every test in `tests/`, in file order;
4. stops the server and prints the coverage table.

It never touches a server you already run. It sets these on top of
`.env`:

| Setting | Why |
| --- | --- |
| `SERVER_PORT` | a free port |
| `BEHIND_PROXY=true` | each test person comes from its own made-up address (`X-Forwarded-For: 10.x.y.7`), so sign-up limits do not get in the way. Private addresses are never checked for VPNs |
| `METRICS_ADDR=`, `PPROF_ADDR=` | so a dev server already on those ports keeps them |
| `LETTER_DELAY=60` | the shortest the server allows, so a letter arrives during the run |
| `REJOIN_GRACE=4` | a chat with someone who left ends in 4 seconds, not 45, so the leave tests do not time out |

Options:

- `--bin PATH` builds the server there. `--no-build` uses the one already there.
- `--only TEXT` runs the tests whose name or file has TEXT.
- `--headed` shows the browser.
- `--log PATH` is where the server's log goes (default `$TMPDIR/drift-e2e-server.log`).
- `--out FILE` also writes the results and the coverage table to FILE.

A full run takes about 3 minutes. The letters test waits up to two
minutes for its letter (the server checks for due letters once a minute),
so it runs beside the tests after it.

## What a test does

A test makes people, walks a machine, and checks the page (the DOM, never
screenshots) after each move. It also tries some moves that must be
refused, and checks they are.

```js
test('report: a room message', ['REPORT-1', 'REPORT-5'], async (t) => {
  const a = await t.person({ label: 'Uma' });   // a guest, in the room
  const b = await t.person({ label: 'Vic' });
  ...
});
```

- `t.person({ label, kind, phone, card })` is one test user in their own
  browser context, with their own address and storage. `kind` is
  `visitor` (no card yet), `guest` or `member`. Guests and members are
  made through the real API (with the real proof of work), then the page
  opens with their saved login. `phone: true` uses a 375 x 812 screen.
- `t.bot(label)` is a guest with a socket and no browser: a cheap other
  person to knock, or to be knocked on.
- Any console error or page error fails the test. A refused state machine
  move logs one, so it fails the test too. A test that causes a failed
  request on purpose (a 409, a 500) says so with `p.expectHttpError(path)`.

Room lines carry a code for the run (`said('text')`), because the room
keeps its last lines when the server restarts.

## Fakes, and where they are used

The suite uses the real server everywhere it can. Two kinds of fake are
marked in the coverage table:

- **fake server**: the control panel needs a staff session, and the suite
  may not make staff accounts. `lib/fake-desk.mjs` answers `/me`, the
  socket's hello and every `/admin/*` call with data in the Go handlers'
  shapes. The GIF library is faked the same way when the server has none.
- **fake frame**: a few frames come only after a staff action (kick,
  report actioned). The test hands that frame to the page's live socket.

Some tests also make the real server's answer fail on purpose
(`page.route`) to reach error states: a 500, no network, a slow answer.

## Known bugs

A test marked with `{ bug: 'ID' }` checks the right behaviour and is
expected to fail until that bug is fixed. It does not fail the run.

None right now. Add a row here when a test is marked.

| Bug | What | Repro |
| --- | --- | --- |

Fixed while building this suite (each has a test that failed first):

- The proof of work showed "Failed to fetch" when the challenge could not
  be fetched (`web/session/pow.js`).
- A message typed while the socket was down was cleared but never sent
  (`web/core/socket.js`, `web/ui/controls.js`, `web/room/letters.js`).
- A reconnect wiped the half-typed room line (`web/room/shell.js`).
- A kept chat did not offer "Knock again" when the other person came back
  (`web/session/frames.js`).
- A staff member's desk tab never stepped aside for a second tab, so two
  tabs took the one socket in turn (`web/app.js`, `web/core/state.js`).
- No way to unblock (F4): my card now lists blocked people, with Unblock
  and Undo (`web/ui/blocks.js`).
- Nothing said "offline" when the server stayed down (F7): an offline bar
  with Try now (`web/core/socket.js`, `web/session/offline.js`, `web/core/state.js`).
- No Try again for a saved login after a network error at boot (F8)
  (`web/app.js`, `web/session/enter.js`).
- A refused letter was lost (F9): the sheet now waits for the answer
  (`web/room/letters.js`, `web/core/socket.js`, `web/ui/controls.js`).
- A failed setting save kept showing the new choice (F10) (`web/ui/me.js`).
- "Answer newest" opened the older of two knocks in one second (F18)
  (`web/room/knocks.js`).

## Adding a test

1. Find the moves in docs/test-plan.md. If the screen has no table, add
   one there first.
2. Add the test to the file in `tests/` for that screen, naming the ids.
3. If a move cannot be tested yet, say why in `lib/uncovered.mjs`.
