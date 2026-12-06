# The login page

What was wrong (2026-12-06 review):

- Only the guest card showed. Sign in was a small link, and there was no
  way to create an account at all.
- The Terms of Service were a grey line under the button, called "rules".
- The age box was a full-width bar for two digits, with a number spinner.
- Errors were one small white line by the button, and empty fields went
  to the server first.
- On a wide screen the headline sat at the top with empty space under it;
  on a phone the card was not lined up with the headline.
- The top bar said "Me" instead of your name.

What it is now:

- One card with three tabs: **Guest**, **Sign in**, **Create account**.
  A member saved on the device opens on Sign in with the email filled in.
- Guest: name (a free one filled in, like `Nova_42`), age beside it in a
  small box, "I am", tags (your own or the ideas, up to 3), the Terms box.
- Create account: the same plus email and password. Tags are added later
  in My card, so the card fits one screen.
- Sign in: email, password, and a line saying signing in agrees to the
  Terms of Service and Privacy Policy.
- A new card must tick "I am 18+ and agree to the Terms of Service and
  Privacy Policy". It starts unticked.
- Every error is red with an icon, under its field (see
  `docs/design/form-states.md`).
- The card fits without scrolling: measured submit button bottom on
  390x664 (iPhone with browser bars) guest 560, sign in 351, create 596;
  on 1366x657 (laptop) 591, 367, 557.
- The top bar shows your mask and your name.

Name rule: 2 to 32 of `A-Z a-z 0-9 . _ -`, no spaces, the same on the page
and the server (`internal/user/model.go`, `web/session/entrycheck.js`).

Sources: `web/session/enter.js`, `web/session/entrycheck.js`,
`web/core/forms.js`, `web/style.css` (Enter section), `web/v2.css`.
