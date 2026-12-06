# Drift mono: a black and white design

A proposal, written 2026-12-05. Nothing in `web/` has changed yet. This file
says what the new look is, why, and what would change in the code. The
mockups are in [mockups/](mockups/), with screenshots at phone (375px) and
desktop (1280px) widths.

The owner's brief: black background, white elements, very minimal, simple
and clean. Later notes from the owner: no halos, glows or coloured light at
all; thin 1px lines; structure from lines and space, not from filled boxes.

## Who it is for

The marketing plan is **women first, men follow** (see
[../marketing/README.md](../marketing/README.md)). So the main person this
design is for is:

**Maya, 29.** Lives in a big city, uses her phone in bed at night. Has had
creepy messages and unwanted photos on other apps. Wants to flirt with
someone interesting, on her terms. She trusts what she can see working, not
what an app promises.

- **Job:** when I feel like flirting tonight, I want to talk to people I
  choose, so I can have fun without being flooded or exposed.
- **Main worry:** strangers reaching her, photos she did not ask for, being
  judged on looks, being found.
- **Second person:** Sam, 33, a respectful man. He wants a place where women
  actually want to talk, because they chose to.

The flow she follows: make a card, enter a room, read the room, look at Here
now, open someone's card, knock (or answer a knock), talk, and, only if both
want, get closer and share photos. At any point: leave and block in one tap.

**How we know it works:** the share of women who send a first message
(the plan's main number), and the share who come back the next night.

## Five principles

1. **You choose, and you can see that you chose.** Every gate is on screen:
   who can knock you, where you are on the get-closer ladder, whether a photo
   is view once. Control that is hidden does not feel like control.
2. **Words, not looks.** Faces are masks drawn in grey. Names and words are
   big; faces are small. No likes, counts of followers or ratings. "You are
   judged on how you talk, not how you look."
3. **White fill means "the one thing to do".** Each screen has at most one
   solid white button. Everything else is a thin outline or plain text.
4. **Safety is one tap, visible and free.** "Leave and block" sits in the
   header of every private chat, never behind a menu.
5. **Quiet and honest.** No glow, no colour alarms, no fake numbers, no guilt
   buttons, leaving is one tap (see
   [../marketing/research/dark-patterns-laws.md](../marketing/research/dark-patterns-laws.md)).

## The accent colour: none

The amber accent goes. The brand mark stays "Drift." with a **white** dot.

Why:

- The owner asked for pure black and white, and leaned towards no accent.
- Colour must never carry meaning on its own anyway, so every state already
  needs a shape or a word. Once that is true, an accent adds nothing.
- On black, the strongest signal there is, is white (21:1). A white fill for
  the one main action beats any accent colour.
- One fewer thing to keep consistent, and it fits "quiet and honest".

What stays in colour: **people's own content.** Photos and GIFs people send
are shown as they are. The UI around them is black and white.

## Tokens

### Colours

| Token | Value | Contrast on #000 | Use |
| --- | --- | --- | --- |
| `--bg` | `#000000` | | The page, everywhere |
| `--raise` | `#0A0A0A` | | Behind faces only |
| `--text` | `#FFFFFF` | 21:1 | Main text, the primary button, focus ring, selected edges |
| `--text-2` | `#B3B3B3` | 10.0:1 | Secondary text, body of help |
| `--muted` | `#8F8F8F` | 6.5:1 | Meta (age, time), hints, placeholders |
| `--edge` | `#6B6B6B` | 3.9:1 | Borders of things you can press or type in |
| `--hairline` | white at 14% (about `#242424`) | 1.4:1 | Dividers only, never the only edge of a control |
| `--scrim` | black at 72% | | Behind sheets and dialogs |
| `--ink` | `#000000` | 21:1 on white | Text on the white button |

All text passes WCAG AA: the lowest text colour, `--muted`, is 6.5:1 on
black (AA needs 4.5:1). Controls use `--edge` (3.9:1; AA needs 3:1 for
control edges). Hairlines are decoration, so they may be faint.

### Type

Same two fonts as today: Bricolage Grotesque for headings and the brand,
Instrument Sans for everything else.

| Token | Size | Use |
| --- | --- | --- |
| `--t-xs` | 12px | Times, small labels |
| `--t-sm` | 14px | Meta, help, chips |
| `--t-md` | 16px | Body and messages (up from 15px: night, phone, bed) |
| `--t-lg` | 20px | Pane titles, brand |
| `--t-xl` | 24px | Form titles |
| `--t-2xl` | 32px | Person name on a card |
| `--t-3xl` | 48px | Reserved |
| hero | 40px phone, 72px desktop | Enter screen only |

Line height 1.5 for body, 1.15 for headings. Weights: 400, 500, 600 for
text; 700 only for the brand and the enter headline.

### Space, radius, lines, icons

- **Space** (8-point grid): 4, 8, 12, 16, 24, 32, 48, 64 (`--s1` to `--s8`).
  Side margin 16px on phones, 24px on desktop.
- **Radius:** 8 (small), 12 (inputs), 16 (cards, photos), pill (buttons,
  chips, bubbles at 18px).
- **Lines:** always 1px. Solid means "real, pressable, done". Dashed means
  "not yet" or "not possible". No thick outlines, no filled panels.
- **Icons:** one thin-stroke set, 24px grid, 1.5px stroke, drawn in
  `currentColor`.
- **No shadows, no glow, no gradients, no blur effects.** Depth comes from a
  hairline and a scrim.
- **Motion:** 150 to 250ms fades only. Loading outlines "breathe" (the line
  gets a little brighter); with reduced motion they stay still.
- **Touch targets:** 44px or more for everything you can press.
- **Focus:** a 2px white ring, 3px away from the control.

## States without colour

Every state uses a word, a shape or a line style, never colour alone.

| State | How it shows |
| --- | --- |
| **Gender** | A word next to the age: "Woman, 29". It appears on cards, in the room feed and in chat headers. Hidden gender shows the age alone: "27". The pink/blue halo, the coloured names and gender-coloured masks all go. No gender symbols (some phones draw them as emoji). |
| **Here (online)** | Everyone in Here now is here, so there is no dot. In chats the word "here" or "left" is in the header and the list. |
| **Left** | The word "left" by the name, the face at 40%, "This chat has ended." and a "Knock again" button. |
| **Unread** | Bold name, white (not grey) preview text, and the number in a thin white ring. In the room picker: "61 here, 9 new". A mention shows "@" in the ring and "you were mentioned". |
| **A line aimed at me** | In the feed: a 1px white rule down the left and slightly heavier text. My own lines: the word "you" in the meta. |
| **Knock** | Solid outline "Knock". After: dashed outline with a check, "Knocked". Closed by their setting: dashed outline, grey text that *is* the reason: "Takes knocks from members", "Not taking knocks". |
| **Knock waiting for reply** | "waiting for reply" by the name in the list, a clock icon and "You can write more once maya replies." The message box is locked, with a lock icon. |
| **Knocked on you** | A bar under the top bar: two small faces, "2 knocks waiting", "Answer newest". In the list: "leo knocked". |
| **Getting closer** | Three labelled steps: Face, Talk, Photos. Done: thin circle with a check. Where you are: circle with a filled centre, bold label. Not yet: dashed circle with a lock. |
| **Close (photos open)** | All three steps checked, and the line "You both chose to get closer. Photos are open." |
| **View-once photo** | Sealed: a dashed frame with an eye icon, "Photo, view once. Tap to open. Marked with your name." Opened: a small solid pill with a crossed eye, "Opened". Sent: "Sent, not opened yet". |
| **Screenshot warning** | A toast with an alert icon: "maya may have taken a screenshot of your photo. It carries her name." |
| **Staff** | Shield icon and the role word in a thin ring: "Moderator", "Admin". |
| **Error** | Alert icon, a sentence saying what happened and how to fix it, and a white edge on the field. No red. |
| **Disabled** | Dashed edge and grey text, and a label that says why. Never just faded. |
| **Selected** | Check icon, white edge and bold text. Never only a tint. |
| **Offline** | A bar with a crossed-out wifi icon, "Offline. Trying to reconnect..." and "Try now". |
| **Loading** | Hairline outlines in the shape of the content. |

## Screen by screen

### Enter (make your card)

Mockup: [enter](mockups/enter.html), screenshots `enter-375.png`, `enter-1280.png`.

- Headline "Flirt on your terms." (from the lines to test in
  [message.md](../marketing/message.md)), one sentence, then four proof
  lines with thin icons: who can knock, photos only when both get closer, no
  real name or email or phone, leave and block in one tap.
- A real live count ("142 people here now"), only ever the true number.
- The form: face preview (grey mask from the name), name, age, "I am" as
  chips with a check, "Hide my gender from strangers" switch, **who can
  knock** (Anyone, Members, Nobody) shown on the first screen so control is
  visible from the start, "Here to" tags (up to 3).
- One white button: "Enter the room". Fine print below.
- Desktop: headline on the left (sticky), form on the right.
- Empty and error: the button stays pressable; on submit, missing fields get
  a white edge, an alert icon and a sentence ("Pick who you are."). Under 18:
  "Drift is for adults. You must be 18 or older to enter." Proof-of-work
  wait: the button reads "Checking your browser..." with a thin spinner.

### Room feed with composer

Mockup: [room](mockups/room.html).

- Top bar: brand, live count (desktop), your face as the card button.
- Pane title is the room picker: "London" with a caret, "38 here" beside it.
- Each line: small face, bold name, grey "Woman, 29 · 3 min", text below.
  Lines from the same person run together without the face again.
- A mention of you is bold and underlined. Moderator lines carry the badge.
- "Only the last 20 lines are kept" sits at the top, small and grey.
- New messages while you read back: an outlined pill "3 new messages".
- Composer: photo button, a pill-shaped field "Message the room", and a
  round send button that is an outline while empty and fills white once
  there is text.
- Phone: bottom tabs Room, Here now, Chats (with the unread ring).
  Desktop: feed on the left, Here now / Chats on the right.
- Empty room: "It is quiet in London right now. Say hi, or try the Main
  room." Loading: three hairline line shapes. Error sending: the line stays
  in the box with "Not sent. Try again."

### Room picker with unread counts

Shown open in the desktop room mockup. A list in a thin-edged panel,
grouped: Places (Main room, country, city) and Your tags. Each row: name,
"61 here, 9 new". Unread rows are bold with the number in a ring; the
current room has a check and a white rule on the left. On phones it is a
bottom sheet with the same rows. A room that closes: toast "Night owls
closed. You are back in the Main room."

### Here now (people grid)

Mockup: [people](mockups/people.html).

- Filters as chips: Show (Everyone, Women, Men) and Order (Longest here,
  A-Z). The selected chip has a check.
- Cards: grey mask in a hairline square, bold name, "Woman, 29 · London",
  tags, and one outlined action that changes with the state (Knock, Knocked,
  Open chat, or the dashed reason it is closed). A lock icon by the name
  means "has a photo you see once you both get closer".
- No white buttons here: there are many cards, so no single one is "the"
  action. Knocks waiting show in the bar under the top bar.
- Empty: "Nobody matches right now. People drift in all night, check back in
  a minute." With a filter on: "Nobody here matches. Try Everyone." and a
  button "Show everyone". Loading: hairline card shapes.

### Person card sheet

Mockup: [sheet](mockups/sheet.html).

- Phone: a bottom sheet with a grab handle over a dimmed room. Desktop: a
  centred dialog with a thin edge.
- Grey mask, name large, "Woman, 29 · London · member", the about line,
  tags, then what you share ("You talked yesterday, 14 messages. You are
  both into night owls."), then facts with icons: who can knock, whether
  there is a photo behind the ladder.
- One white button: "Knock on maya" (or "Open chat", or the dashed reason).
- Quiet text buttons below: Block, Report, Close. Block and report never sit
  next to the main button's position.

### Knock (write, waiting, answer)

Mockup: [knock](mockups/knock.html), four states side by side on desktop.

1. **Write:** "Knock on maya", the rule in one line ("you get one until they
   reply"), a box, openers as chips, white "Send knock", quiet "Cancel".
2. **Waiting:** your knock as a bubble, a clock icon and "You can write more
   once maya replies.", the message box locked.
3. **Knocked on you:** their knock as a bubble, a line that says what
   happens next, quiet "Decline" and "Block", and the reply box "Reply to
   open the door...". Declining tells them nothing more than "passed".
4. **Door open:** the ladder appears at "Talk", with "Get closer" outlined.
- Declined (theirs): "maya passed on this chat. No hard feelings."

### Private chat with the get-closer ladder

Mockup: [chat](mockups/chat.html).

- Header: back (phone), face, name, "Woman, 29 · here", then **"Leave"**
  (phone) or **"Leave and block"** (desktop) as a visible outlined button,
  and a menu for report, block, note to self.
- The ladder sits under the header: Face, Talk, Photos.
- Bubbles: theirs on the left with a hairline edge; yours on the right with
  a brighter `--edge` line. No fills, no tints.
- When they ask to get closer, an inline card: lock icon, "maya wants to get
  closer", what saying yes means, and the white "Get closer too". When you
  asked: "Waiting for maya. Your ask stays until she answers."
- After both say yes: all steps checked, photos and voice notes unlock.
- View-once photos: dashed sealed frame, then "Opened".
- Desktop: chats list on the left, chat on the right.
- Ended: header greyed, "maya left. This chat has ended.", "Knock again".
  Error sending: the message stays with "Not sent. Tap to try again."

### Chats list

Shown on the right of the desktop room mockup. One row per chat: face, name
with a state word ("knocked", "waiting for reply", "left"), last line. Unread
rows are bold with a ring count. The open chat has a white rule on the left.
Empty: "No chats yet. Knock on someone in Here now to start one." with a
button "Go to Here now".

### Moderators' desk

Not mocked; it follows the same rules:

- Left nav as plain text rows; the current page bold with a 1px underline
  (today an amber bar).
- Tiles: hairline boxes, big numbers, labels in small caps grey.
- The hourly chart today uses amber for room and blue for private. In mono:
  room is solid white, private is an outline (or diagonal hatching), and the
  legend names both.
- Report reasons as thin-ring chips. Ban and kick buttons are outlined with
  the verb and the name ("Ban maya"); the confirm dialog repeats it. No red.
- Errors: the hairline error box with an icon and "Try again".

## What would change in `web/style.css`

### Tokens

| Today | New |
| --- | --- |
| `--bg: #0E0F13` | `--bg: #000000` |
| `--panel`, `--card` | removed; surfaces are `--bg` with a hairline (`--raise` only behind faces) |
| `--line` | `--hairline` (white at 14%) |
| `--line-2` | `--edge: #6B6B6B` |
| `--text: #F2EEE6` (cream) | `--text: #FFFFFF` |
| `--text-2: #C9C5BD` | `--text-2: #B3B3B3` |
| `--muted: #A3A1A8` | `--muted: #8F8F8F` |
| `--amber`, `--amber-hi`, `--amber-ink`, `--amber-soft` | removed; primary uses `--text` and `--ink` |
| `--danger`, `--danger-soft`, `--ok`, `--warn-line` | removed; icon and words instead |
| `--g-male` ... `--g-other`, `--staff`, `--staff-soft` | removed; gender and role are words |
| `--ember`, `--rose`, `--peach` | removed (closeness glow goes) |
| `--radius: 14px` | `--r-sm 8`, `--r-md 12`, `--r-lg 16`, `--r-pill` |
| (none) | `--s1`...`--s8`, `--t-xs`...`--t-3xl`, `--scrim`, `--ink` |

### Components

- `.btn.primary`: white fill, black text. `.btn.outline` becomes the plain
  `.btn`. `.btn.danger` and `.sheet-item.danger`: outline plus icon, no red.
- `.btn.knock-off` becomes the general `.btn.off` (dashed, reason as label);
  "Knocked" uses a dashed `.btn.done` with a check.
- `.icon-btn.send`: outline when empty, white once there is text.
- `:focus-visible`, `.input:focus`, `.room-pick:focus-visible`: white ring.
- `a`: white and underlined.
- `.brand b`: white dot.
- `.who-name[data-gender]` colours: deleted. The feed, cards and chat
  headers show the gender word (feed.js line meta, people.js, thread.js
  already have `genderAge`).
- All halo rules: `.line[data-halo]`, `.msg[data-halo]`, `.avatar[data-halo]`
  with its breathing glow, `.pcard[data-halo]`, `.sheet-photo[data-halo]`:
  deleted, and the `data-halo` attributes in the JS with them.
- `.line.mine`, `.line.at-me`: amber band and raised band become a 1px white
  left rule (at-me) and the "you" word (mine).
- `.mention`, `.mention.me`: bold and underlined.
- `.badge` (amber count): `.count`, a thin white ring.
- `.tag-chip`, `.reason`, `.chip[aria-pressed]`: hairline chips; selected
  adds a check icon (ui/controls.js needs to add it).
- `.switch` checked: knob fills white and moves, plus the word On or Off.
- `.live-dot`: no dot and no glow, just the text.
- `.hero em`, `.hero li svg`: white.
- `.jump`, `.toast`, `.knock-card`, `.mention-pop`: black with an `--edge`
  border, shadows removed. The knock cards move from floating top-right to
  one bar under the top bar.
- `.msg.mine .bubble`, `.knock-msg.mine`: `--edge` outline instead of
  amber-soft. Theirs: hairline outline instead of `--card` fill.
- `.ladder .step.done`: check icon in a thin circle, not rose; add the
  "now" and "not yet" (dashed, lock) styles.
- `.memory`, `.letter.unread`, `.door-banner`: hairline rows, no rose,
  peach or gradient.
- Closeness glow: `.convo[data-phase]`, `.convo[data-glow]`, the blur of
  other chats, and the heart: deleted. The "Keep it plain / Bring back the
  glow" setting then has nothing to switch and can go (closeness.js,
  features.js, keys.js).
- `.error-state`, `.error-text`: hairline box or white text with an alert
  icon.
- `.pcard .pill.staff`, `.tag.staff`: the thin-ring Moderator badge.
- Desk: `.desk nav` current page underline; `.legend` and `.stack` room vs
  private as solid vs outline; `.tile.alert` uses an icon, not colour.
- `.flag`: country flags are colour. Show the place name as text instead
  (open question below).
- Outside the CSS: `<meta name="theme-color">` and `site.webmanifest` to
  `#000000`; `favicon.svg` and `apple-touch-icon.png` with a white dot.

### Faces

The masks come from the server (`internal/avatar`) with a gender colour and
a name accent. The mockups grey them with a CSS filter as a stand-in. The
real change should be a mono finish drawn by the server (grey and white
facets, transparent background), so the browser does no filtering work and
the colour is not just hidden. This is a face change, so it needs rendered
options shown first.

## Files

- `docs/design/README.md`: this file.
- `docs/design/mockups/*.html`: enter, room, people, sheet, knock, chat, and
  states (a board of every state). Each opens on its own; they use the real
  fonts from `web/fonts`.
- `docs/design/mockups/*-375.png` and `*-1280.png`: screenshots.
- `docs/design/mockups/faces/*.svg`: sample masks from the face route.
- `docs/design/mockups/src/`: the source. `base.css` holds the tokens and
  components once; `pages/` holds each screen; `node build.mjs` writes the
  self-contained HTML files; `shot.mjs` takes a screenshot.

## Open questions for the owner

1. **Faces:** draw a mono finish on the server (needs rendered options
   first), or keep coloured masks as the one place colour appears?
2. **Flags:** drop country flags for the place name, or keep them in grey?
3. **Photos and GIFs:** keep them in full colour (proposed), or grey until
   tapped?
4. **Headline:** "Flirt on your terms." on the enter screen, or keep "Walk in.
   Say hi. Leave no trace."?
5. **Who can knock on the first screen:** shown in the form (proposed), or
   left in the card settings?
6. **Closeness glow:** it goes with the colour. Is the ladder enough, or do
   you want a quiet mono sign of a warm chat (for example the word "close"
   in the chats list)?
7. **Women/Men filter:** still open from 2026-11-29; the mockup keeps it.

## Built as UI v2 (2026-12-05)

The design is in the app as **UI v2**, next to the old look (v1):

- Open the app with `?ui=v2` to switch to it, and `?ui=v1` to go back. The
  device remembers the choice (`drift.look`). v1 is still the default.
- `web/v2.css` loads after `web/style.css` and only overrides it.
  `web/ui/look.js` turns it on before the first screen is drawn.
- Choices the owner made after seeing the mockups:
  - **Masks keep their colour.** Members' photos and GIFs do too.
  - **One red accent** (`#FF453A`) for what needs you: the dot in
    "Drift.", unread counts, and lines that mention you.
  - **Mentions are highlighted** like a marker pen. A mention of you is
    tinted red.
  - **The guest card fits one screen** with no scrolling at 1280x800 and
    375x812. Location and About sit side by side, the face caption goes,
    and on a phone the pitch is the headline alone.
  - **The elements themselves are redrawn**, not only recoloured: pill
    buttons, round icon buttons, open people cards (the face is the card),
    underlined tabs, and chat rows split by hairlines.
- Not done yet: knock cards as one bar under the top bar, ladder step dots,
  view-once and staff icons from the mockups, and the desk in detail.
  Country flags are grey in v2.

## Red dot everywhere (2026-12-05)

- The dot in "Drift." is red (`#FF453A`, token `--brand-dot` in `web/style.css`) in every look, not only v2.
- The favicon is a white D with a red dot on black: `web/favicon.svg`, `web/favicon.ico` (16 and 32 px) and `web/apple-touch-icon.png` (180 px). The PNG and ICO were made from the SVG with ImageMagick: `magick -density 1200 favicon.svg ...`.
