# Thinking like a social app in production

Written 2026-12-06. This is a look at Drift the way a team running a live
social app would. The question it answers: what breaks, or gets us in
trouble, on the first busy night with real strangers?

What is already in place (checked in the code):
- proof of work, plus a harder one during a sign-up surge
- VPN, proxy and Tor block
- device bans
- karma muting
- a word filter
- reports and the moderation desk
- an audit log
- daily backups with an integrity check
- metrics on a private port
- the health check
- HAProxy with automatic certificates
- the 3-accounts-a-day limit per network

## Gaps, most urgent first

### 1. Accounts have no email check and no password reset

- A member who forgets their password loses the account for good. There
  is no "Forgot password".
- A bot can type any unused `@gmail.com` address. The provider rule raises
  the bar, but it does not prove a real inbox (docs/signup-defenses.md).
- Fix: send a 6-digit code by email. Use it to confirm the address, and
  also for "Forgot password". Until the code is entered, the account stays
  limited (no knocks, no photos).
- Needs: an email sending service (Amazon SES is about 0.10 USD per 1000
  emails; Postmark is easier to set up). This is the owner's choice.

### 2. Law and safety work that must exist before launch

From docs/go-to-market.md:
- **CSAM:** photos are not matched against known-abuse hash lists (the
  code has no PhotoDNA or PDQ matching). US law requires reporting to the
  NCMEC CyberTipline. A public photo app needs a matching step on upload
  and a written process.
- **TAKE IT DOWN Act (US):** a form to report intimate images shared
  without consent, and removal within 48 hours.
- **UK Online Safety Act:** typing in your age is not enough. Either add
  real age checks, or block the UK at launch. The UK and Australia
  decision is still open.

### 3. Staff second factor: done (2026-12-06)

Staff now sign in with a password and a 6-digit code from an
authenticator app (`internal/twostep`, SPEC section 6). Until a staff
member turns it on, every staff tool refuses them, so a leaked password
alone reaches nothing. Turning it on signs out every old session. Each
code works once. An admin can reset it for a lost phone. Test: e2e
`13-staff.mjs`, DESK-34 to DESK-44.

The secret is sealed (AES-256-GCM) with a key made from the server's
JWT_SECRET, and tied to its row, so a stolen database file alone cannot
make codes. Changing JWT_SECRET means every staff member sets up again.

### 4. Attack switches: done (2026-12-06)

The Switches page on the control panel pauses, in one tap and with no
restart (`internal/switches`):
- new accounts (and guests saving their card)
- guest cards
- photo and voice uploads

Moderators can use it too, so a night-time wave does not wait for the
admin. Every change goes to the audit log, and a restart keeps it.
"Links in messages" is not a switch: links are always refused already
(`internal/chat/safety.go`).

### 4b. Password guessing

What stops it today (`internal/auth/service.go`, Login):
- 20 tries per network and 8 per email in 10 minutes
- bcrypt makes each guess slow
- a wrong email takes as long as a wrong password
- VPNs, proxies and Tor are refused, so new addresses are not cheap

Done 2026-12-06: the 20,000 most used passwords of 8+ characters (UK
NCSC breach list) are refused at sign-up, card saving and password
change (`internal/auth/common.go`). The check costs 47 ns. A botnet can
still try about 1,150 guesses a day at one account, but no longer the
ones it tries first. Staff also have two-step.

### 5. One box, one database file: written, needs a bucket

Litestream copies the database every second (`deploy/litestream.yml`,
docs/deploy.md section 6a), with a monthly restore test
(`deploy/restore-test.sh`). Drift lets Litestream run the checkpoints
(`LITESTREAM=true`). Not yet run against a real bucket: the owner must
make one.

Alerts (`deploy/watch.sh`) and staging (`STAGING=true`) are in
docs/deploy.md section 8.
### 6. Seeing problems before users do

- Done 2026-12-06: `deploy/watch.sh` alerts a phone (ntfy) once per change
  on: health check, capacity and error rate, disk, backups.
- Left: alerts on a sign-up surge, the report queue length and memory
  (these need new metrics), and an outside uptime monitor (owner's
  choice of service).
- Page errors are not collected. Send browser errors to a small endpoint
  and count them by message, never with message text or names.

### 7. Moderation at scale

- Reports need a target time (for example: first look within 1 hour at
  night), a queue sorted by severity (under 18 and intimate images
  first), and a weekly count of what was decided.
- Repeated scam lines across many DMs should be caught by matching the
  same text sent to many people, not only by the word list.

### 8. Shipping safely

- Done 2026-12-06: `STAGING=true` (noindex on every page) and the
  staging steps in docs/deploy.md section 8. Needs a second server.
- Run the e2e suite on staging before every deploy.
- Deploy while people are online: sockets reconnect already (CONN moves
  in docs/test-plan.md). Check that a restart in the busiest hour loses
  no messages.

## Edge cases and UI

Checked in a real browser on 2026-12-06 (320x568, 390x664, 1366x657).

Fixed today:

| Case | What happened | Now |
|---|---|---|
| Phone back button with a sheet open | Left Drift (went to the previous site) | Closes the sheet; an open chat closes back to the list (`web/core/back.js`). Test ENTRY-33 |
| Your name on a phone | Hidden; only the mask showed | Shown, cut with ... when long. Test ENTRY-31 |
| Login card on a 320 wide phone | Button 43 px below the screen; "Create account" cut off | Fits on every tab. Test ENTRY-28 |
| A 32-character name | - | Fits in the top bar with ...; no sideways scroll |

Still to check or build. Each one should get a test-plan row when built:

| Case | Why it matters | What to do |
|---|---|---|
| Phone keyboard covering the message box | iPhone Safari does not resize the page for the keyboard. The code does not use `visualViewport`, so the box may hide under the keyboard. | Test on a real iPhone. If it hides, move the composer with `visualViewport` |
| Two tabs signed in as the same person | Messages and knocks may show in only one tab, or both may play sounds | Decide: one live tab, the other says "Drift is open in another tab" |
| A very long word with no spaces in a message, about or tag | Can push the bubble wider than the screen | Check `overflow-wrap: anywhere` on bubbles, about and tags |
| Right-to-left text (Arabic, Hebrew) in a message | Punctuation and @names come out in the wrong order | Add `dir="auto"` on message text |
| Slow 3G | People tap twice when nothing seems to happen | Forms now lock while sending (FORM machine). Check knock and send buttons the same way |
| Session ends while the page is open (banned, password changed on another device) | Must land on the enter card with the reason, never a blank page | Covered for kicked and refused logins (ENTRY-18). Check a ban during an open chat |
| Photo upload: huge file, wrong type, iPhone HEIC | HEIC is converted on the server. Huge or wrong files need a clear message | One e2e step for each |
| Tab hidden for hours, then shown | The socket is dead; the screen looks alive but is stale | The offline bar exists. Check that it shows within seconds of coming back |
| Zoom to 200%, large system text | People with low vision | Check that the login card and chat still work. Scrolling is fine at that size |
| Screen reader | Sheets must hold focus; errors must be read out | Errors use `aria-describedby` and `role=alert` now. Check sheets with VoiceOver |
| Clock wrong on the phone | Times like "in 5 minutes" | Times come from the server; check the letter countdown |

## Suggested order

1. Staff second factor and attack switches: done.
2. Email codes (verify and reset), once a provider is picked.
3. CSAM hash matching, the takedown form and the UK decision, before any
   public launch.
4. Litestream, alerts and staging.

Sources: docs/go-to-market.md (law, with its source list),
docs/signup-defenses.md, docs/deploy.md, deploy/backup.sh, SPEC.md.
