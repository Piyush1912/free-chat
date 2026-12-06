# Tonight: Drift, redesigned from scratch

Written 5 December 2026, then built the same day (see "Built" at the end).
Start with [00-cover.html](00-cover.html); every page
opens on its own in a browser. Screenshots sit next to each page as
`<page>-375.png` (phone) and `<page>-1280.png` (desktop).

Also read:

- [flows.md](flows.md): every flow as a diagram, with success and failure exits.
- [flows.html](flows.html): the same flows as a prototype board of screenshots.
- [figma-handoff.md](figma-handoff.md): pages, variables and components to rebuild in Figma.

## The problem

Today Drift opens on the public room: the busiest and most exposed screen.
A woman arriving for the first time sees a stream of strangers talking,
before she has any control. What she needs in her first ten seconds is:

1. **Control:** who can reach her, visible before anything else.
2. **No pressure:** nothing she has to answer, nothing she has to show.
3. **Proof it is alive:** real people, in her city, now.
4. **Staying anonymous:** a mask and a first name until she chooses more.

So the app now opens on **Tonight**: the people in your city right now, as
big mask cards, with "who can knock on you" at the top, and **Knock** as the
one action on each card. The public room becomes the **Lounge** tab.

## Who it is for

**Maya, 29.** Big city, phone in bed at night, tired, a bit distracted.
She has had creepy messages and unwanted photos on other apps. She wants
to flirt with someone interesting, on her terms, and leave the moment it
stops being fun. She trusts what she can see working, not what an app
promises. (From [../../marketing/](../../marketing/README.md): women stay
on guard, want safety free, and are wary of bad behaviour, not of men.)

- **Job:** when I feel like flirting tonight, I want to see who is around
  and let only the people I choose talk to me, so I can have fun without
  being flooded or exposed.
- **Second person: Sam, 33**, a respectful man. He wants a place where
  women actually want to talk, because they chose to. Clear rules ("Takes
  knocks from women") help him too: no wasted knocks, no guessing.

**How we know it works:** the share of women who send or answer a first
knock on their first night, and the share who come back the next night.

## The owner's rules, and how the design follows them

1. **One job per screen, one obvious main action.** Enter: Enter. Tonight:
   Knock. Person card: Knock. A knock: Reply (the message box). Chat: talk,
   with Get closer as the one extra button. Sheets have one white button.
2. **Fewer elements.** No filters, no tags on cards, no badges, no flags,
   no icons inside buttons, no ladder graphic. At most 5 tappable things on
   a phone screen besides the people (see the counts below).
3. **Plain words on every button.** Knock, Reply, Pass, Leave, Get closer,
   Share, Change. Icon-only buttons only for back, close and send.
4. **Nothing hidden.** No long press (view-once photos open with a tap), no
   swipe-only actions, no "..." menu in the chat. Me is one list; each row
   opens one panel.
5. **Defaults do the work.** The guest card asks only name, age and I am.
   A free name is suggested. Everything else (about, tags, hide gender,
   photo) is optional and lives in My card. The city comes from the
   connection; no location field.
6. **Nothing goes badly wrong with one tap.** Leave opens a sheet with the
   choices spelled out. Blocking always has Undo for 10 seconds. Leave
   Drift asks once. Deleting an account asks you to type your name.
7. **Tested on paper** with a tired person at night: see
   [Tap counts](#tap-counts).

Two principles from the earlier round still hold: **words, not looks**
(masks, no likes, no ratings; gender is always a word, "Woman, 29") and
**quiet and honest** (true counts only, no fake people, no guilt text).

## Information architecture

```
Enter (guest card)          Sign in (sheet)
   |
   v
+---------------------------------------------------+
| Tonight        | Lounge          | Chats (count)  |   phone: tab bar at the bottom
+---------------------------------------------------+   desktop: the same 3 in the top bar
   |                 |                 |
   Person card       Person card       Knock (answer or pass)
   Knock sheet       (tap a name)      Chat
                                         Leave sheet -> Report
                                         Share -> Photo, Voice note

Me (top right, every screen): My card, Who can knock, Sounds,
Blocked people, Save my card / Account, Leave Drift
```

- **Tonight** is home. It shows people in your city, newest first, with
  people whose setting turns you away moved to the end. When the city is
  quiet, the country follows below it on the same screen.
- **Lounge** is one public room, picked for you: your city if it has 5 or
  more people, else your country, else the main room (the server already
  does this with `first_room`). Text only.
- **Chats** has two groups: Knocks for you, and Chats (waiting, talking,
  close, ended). The red count is knocks plus unread chats.
- **Me** holds everything about you. It is a list, never a menu in a menu.
- Desktop is the phone design with more room: the top bar holds the three
  tabs; Tonight shows 6 cards a row; Chats shows the list and the open chat
  side by side; sheets become 480px dialogs.

## Screen by screen

Counts are tappable things on a phone screen besides people's faces and
rows.

| Screen | File | Main action | Taps on screen |
| --- | --- | --- | --- |
| Enter | [enter](enter.html) | Enter | Name, Age, I am, Enter, Sign in = 5 |
| Tonight | [tonight](tonight.html) | Knock | Me, Change, 3 tabs = 5 |
| Who can knock (open) | [tonight-reach](tonight-reach.html) | Pick one (saves at once) | 5 options + Close |
| Quiet city | [tonight-empty](tonight-empty.html) | Knock | Me, Change, 3 tabs = 5 |
| Person card | [person](person.html) | Knock | Knock, Block, Report, Close = 4 |
| Knock: write, waiting, knocked on you, answered, passed | [knock](knock.html) | Send knock / Reply | Write: box, Send, Close = 3. Knocked on you: Back, box, Send, Pass, Block = 5 |
| Chats | [chats](chats.html) | Open a row | Me, 3 tabs = 4 |
| Chat | [chat](chat.html) | Talk; Get closer | Back, Leave, Get closer, box, Send = 5 |
| Lounge | [lounge](lounge.html) | Say something | Me, box, Send, 3 tabs = 6 |

**Enter.** Headline "Flirt on your terms.", one line, then the card. The
mask changes with the name. Six "I am" choices in a 3 x 2 grid (all
visible, 44px each). One white button, "Enter". The line under it says
that entering means you are 18+ and agree to the rules. Fits one screen
at 375 x 812 and 1280 x 800 with room to spare. Errors: name taken (with a
suggestion), under 18, browser check running ("Checking your browser...").

**Tonight.** The reach bar says, in one sentence, who can knock on you and
whether you are on Tonight; "Change" opens the choice in place. Then
"Tonight in London, 38 here now" and the cards: mask, name, "Woman, 29",
one line about them, and one button that changes with the state (Knock,
Knocked, Open chat, or a dashed button that says why not: "Takes knocks
from members"). Loading: hairline card outlines. Offline: a banner with
"Try now". A new knock: a toast with "See" (and the Chats count).

**Who can knock.** Five plain choices: Anyone, Only women, Only men, Only
members, Nobody right now. "Nobody right now" also takes you off Tonight;
you can still browse and knock. Tap one and it is saved; a failed save
puts the old choice back and says so.

**Quiet city.** "Quiet in London right now. 3 people are here." Their
cards, then "Also up in the United Kingdom" with more cards. No button to
press, no fake people. At zero, the country list alone; at zero in the
country, everyone online. The busy hours line shows only when real.

**Person card.** Big mask, name, "Woman, 32 · London · member", their
line, what they are into, and whether a photo waits behind getting
closer. One white Knock. Block and Report are quiet, below, never next to
Knock. If they leave while it is open: "noah left", Knock disabled.

**Knock.** Write: one box, one rule ("One message until she replies"),
Send knock. Waiting: your knock and "Waiting for amara to reply". Knocked
on you: their card, their knock, Pass and Block, and the reply box (to
reply is to open the chat). Passed: "Not this time. No hard feelings" and
Back to Tonight. Too many knocks: words kept, "Try again in 4 minutes".

**Chats.** Knocks for you first, then chats. Each row: mask, name, a state
word (knocked you, waiting for reply, left), last line, time, red count.
Empty: "No chats yet" with Go to Tonight.

**Chat.** Header: back, mask, name, "Woman, 32 · here", and **Leave**
always visible. Under it the closer bar: one sentence and at most one
button (see flows.md, flow 5). When close, a "Share" word button appears
by the message box (photo or voice note). They step away: "The chat waits
45 seconds", box locked. They leave: "amara left", and for members "Write
a letter".

**Lounge.** "London lounge, 38 here, public" and a line saying everyone in
London can read it. Lines with mask, name, "Man, 31 · 4 min". Mentions
look like a marker pen; a mention of you is tinted red with a red rule.
Text only. Muted: a banner with the time you can write again.

**Panels** ([me](panels-me.html), [safety](panels-safety.html),
[photos](panels-photos.html), [account](panels-account.html)): Me menu, My
card, member photo, Who can knock, Sounds, Blocked people, Letter, Leave
sheet, Leave done with Undo, Report (and failed), Report sent, Block from
a card, Share, Send photo, photo in the chat, photo open with your name
over it, voice note, screenshot warning, Sign in (and wrong password),
Save my card, Account, Delete account, Leave Drift, Left. All loading,
empty and error states are on [states](states.html).

**Moderators' desk:** out of scope for this round. It keeps the mono look
from the previous round. Staff still show the word "Moderator" on their
Lounge lines and card.

## Tap counts

Walk-through for each main flow as a first-time, tired, distracted person
on a phone at night. "Tap" counts presses; typing is listed apart.

| Flow | Taps | Typing | Today's app |
| --- | --- | --- | --- |
| Open Drift to first knock sent | 5 | age, the knock | about 9 (fields, tags, Enter the room, Here now tab, find, Knock, write, Send) |
| Change who can knock | 2 | none | 3+ (open card, find setting, choose, save) |
| Answer a knock from the toast | 2 | the reply | 2 (tray) |
| Answer a knock later | 3 | the reply | 3 |
| Pass on a knock | 2 to 3 | none | 2 to 3 |
| Get closer | 1 | none | 1 |
| Send a view-once photo | 4 | none | 5 (photo, pick, view once switch, send...) |
| Open a view-once photo | 1 (closes by itself) | none | press and hold |
| Leave and block | 2 | none | 1 |
| Report from a chat | 4 | none | 4+ (menu, report, reason, send) |
| Leave Drift | 3 | none | 1 to 2 |
| Sign in | 2 | email, password | 3 (tab, fields, button) |

Walk-throughs:

1. **First knock.** She lands on Enter. The name is already filled with a
   free suggestion and her mask shows. She taps Age, types 29 (1), taps
   Woman (2), taps Enter (3). Tonight: she reads "Anyone can knock on you",
   scrolls, taps Knock on amara (4), types, taps Send knock (5). Cut on the
   way: tags, about, location, the terms checkbox, the Guest/Join/Sign in
   tabs, landing in a room, finding the people tab.
2. **Who can knock.** Change (1), Only women (2). Saved, panel closes, the
   bar now says "Only women can knock on you". Cut: the Done button.
3. **Being knocked on.** A toast "leo knocked" with See (1). She reads his
   card and knock, types, taps Send (2). If she does not want to: Pass (2).
4. **Get closer.** The closer bar says "amara wants to get closer" with a
   white Get closer. One tap. Ignoring it is fine: "her ask waits".
5. **Photo.** Share (1), Photo (2), pick from the phone (3), Send photo
   (4). View once is always on, so there is no switch to forget.
6. **Leave and block.** Leave is always in the chat header (1); the sheet's
   white button is "Leave and block leo" (2). Undo for 10 seconds if it
   was a slip. This is one tap more than today's panic button, on purpose:
   a mistaken one-tap block that also ends a good chat cannot be undone.
   **Open question 3.**
7. **Report.** Leave (1), Report leo (2), pick a reason (3), Send report
   (4). "Also block leo" is on by default.
8. **Leave Drift.** Me (1), Leave Drift (2), Leave Drift (3).

## What is cut or moved from today's app, and why

| Today | Now | Why |
| --- | --- | --- |
| App opens on the public room | Opens on Tonight; room is the Lounge tab | The first screen should give control, not exposure |
| Room picker: main, country, city, a room per tag | One Lounge, chosen for you | One job; small cities split into empty rooms. Tag rooms stay on the server, hidden |
| Photos and GIFs in public rooms | Lounge is text only | Unwanted images in public are the top fear |
| Here now filters (Everyone, Women, Men) and order (Longest here, A-Z) | None. Newest first; people you cannot knock last | Fewer choices; the order does the work |
| Tags and country flags on people cards | Name, "Woman, 29", one line, one button | Less to read; tags are on the person card |
| Gender halos, coloured names, closeness glow, "Keep it plain / Bring back the glow" | Gone | Rule: no glows; gender is a word |
| Three-step ladder (Face, Talk, Photos) | One sentence and one button (closer bar) | Same meaning, fewer parts |
| "Pick this up tomorrow" | Cut | A browser-only promise; letters do this for members |
| Note to self | Cut | Rarely needed, adds a menu |
| "You talked before" line on the card | Cut | Chats are meant to leave no record |
| Openers chips in the knock box | Cut | Less on screen; the hint says "write to her card" |
| Floating knock cards; "2 knocks waiting / See all / Answer newest" tray | Chats count plus one toast with See | One place to find knocks |
| Guest card: tags, location, about, photo, hide gender, terms checkbox | Name, age, I am. The rest in My card | Defaults do the work |
| Free-text location | City from the connection, "Show my city" switch | Nothing to type; no false cities on Tonight |
| Guest, Join, Sign in tabs | "Sign in" link; joining is "Save my card" in Me | A guest never needs an account |
| Live count on the enter screen | Shown on Tonight, per city | Proof where it matters, three taps later |
| Sounds panel with 4 switches (sounds, room chatter, knocks, vibrate) | 2 switches: sound, vibrate | Room chatter was off by default and noisy |
| View-once switch when sending | Always view once in private chats | No way to forget it |
| Press and hold to view a photo | Tap to open; closes after 10 seconds | No hidden gestures |
| GIF search and recents in chats | Cut for now; Share has Photo and Voice note | Fewer parts; can come back |
| Icon-only buttons (photo, mic, sound, "...") | Word buttons; no "..." menu | Plain words |
| "Decline" | "Pass" | Softer, plainer |
| Leave (log out) in the top bar | "Leave Drift" in Me, asked once | Not one slip away |
| Desktop: room and people side by side | Desktop mirrors phone | One design to learn |
| DB-IP credit under the people grid | Moves to the privacy page | Flags are gone from cards; the licence asks for credit where countries show |

Kept: knocks and their rate limit, the reach rule shown on cards, the
get-closer rule, view-once with the viewer's name, screenshot warning,
voice notes, letters (members), block, report, mentions, the 20-line
Lounge memory, the offline banner, "Continue as" after 24 hours.

## What needs server work

Plainly: some of this design does not work on today's server.

| Need | Today | Change |
| --- | --- | --- |
| Tonight shows people **in my city** | The client gets everyone online with a free-text `location` and a `country` code. The city is only used to put people in place rooms; it is not on the card. | Add the person's place (city room id or name) to the short Card in `people` and `presence`, city level only, or send the city room's member list. Count per city for "38 here now". |
| "Show my city" off (country only) | Not possible | A card setting that places you only in the country room and leaves the city off your card |
| Who can knock: **Only women, Only men** | `knocks_from` is anyone, members or nobody | Add `women` and `men`. The server checks the knocker's real gender, so a hidden gender cannot slip through. Decide what counts (open question 1) |
| "Nobody right now" also **hides you from Tonight** | `nobody` only blocks knocks; you stay in `people` | Leave people with `nobody` out of other people's lists (staff still see them) |
| Guest to member, **keeping the card and chats** | `/auth/register` makes a new account | An upgrade call for a signed-in guest |
| **Delete account**, change password | No endpoints | `DELETE /me` (with the typed name) and a password change |
| Letter **after the chat ended** | Letters need an open chat | Allow one letter to someone you talked to in the last day |
| Lounge text only | Rooms take images | Refuse images in rooms (or the client hides the button only) |
| "Busiest 9 pm to 1 am" | No per-city history | Keep an hourly count per city, or let staff set open hours per city (growth plan) |
| Suggested free name on Enter | None | A check that a name is free, or generate one on the client and retry on 409 |
| Tap-to-open view-once with a 10 s close | Tickets exist; hold-to-view is client | Client only |
| Always view once in private chats | `view_once` is optional | Client only (the server could enforce it) |

Not needed: knocks, passing (`decline`), get closer, view once, voice
notes, block, report, `first_room` for the Lounge, the 45-second grace.

## Open questions for the owner

1. **Only women / Only men:** do couples, non-binary and femboy people
   count? Proposed: "Only women" means `female` only; add "Women and
   couples" later if asked for.
2. **Small city:** show the country under the city on Tonight (proposed),
   or keep Tonight to the city and let the person widen it?
3. **Leave and block:** two taps with Undo (proposed), or keep today's
   one-tap panic in the chat header as a second button?
4. **Lounge text only:** OK to drop photos and GIFs from public rooms?
5. **GIFs in private chats:** cut for now (proposed) or keep in Share?
6. **Terms:** is "By entering you say you are 18 or older and agree to the
   rules" enough, or must it be a checkbox? Needs legal advice per market.
7. **Busy hours line:** real data per city, or fixed open hours from the
   growth plan?
8. **Name:** prefill a suggested free name (proposed) or leave it empty?
9. **Tonight order:** newest first (proposed: proof it is alive) or
   longest here?
10. **Tag rooms:** hide them (proposed) or bring them back as a second
    Lounge later?

## Files

- `README.md` (this), `flows.md`, `figma-handoff.md`
- Pages (each with `-375.png` and `-1280.png`): `00-cover`,
  `01-foundations`, `02-components`, `enter`, `tonight`, `tonight-reach`,
  `tonight-empty`, `person`, `knock`, `chats`, `chat`, `lounge`,
  `panels-me`, `panels-safety`, `panels-photos`, `panels-account`,
  `states`, `flows`, `redlines`
- `faces/`: the masks, saved from `/avatar/v3/<gender>/<name>`
- `media/sample-photo.svg`: a stand-in photo
- `thumbs/`: small screenshots used by `flows.html`
- `src/`: `base.css` (tokens and components), `pages/` (screen sources),
  `build.mjs` (writes the pages), `shot.mjs` (screenshots and checks)

To rebuild: `cd src && node build.mjs && node shot.mjs`. The shot script
fails loudly if any page scrolls sideways or anything sticks out past the
right edge at 375 or 1280.

## Changes after review (2026-12-05)

- The chat screen said "get closer" twice: once in the bar at the top and once as a grey line under the messages. The grey line is gone. The bar alone asks.

## Built (2026-12-05)

The owner said "implement it". The open questions were answered with the
proposed choice each time, so they can be changed later:

| Question | Built as |
| --- | --- |
| 1. Only women / Only men | `female` only / `male` only, checked on the real gender |
| 2. Small city | The country shows under a quiet city (fewer than 5) |
| 3. Leave and block | Two taps (Leave, then "Leave and block") with Undo |
| 4. Lounge text only | Yes. The server refuses room photos (`UNSUPPORTED`) |
| 5. GIFs in private chats | Kept for now (see "Not done yet") |
| 6. Terms | The line under Enter; `accept_terms` is sent as true. Still needs legal advice per market |
| 7. Busy hours | Not shown: no real data yet |
| 8. Name | A free-sounding name is filled in ("Sol 72") |
| 9. Order | Newest first; people who turn you away go last |
| 10. Tag rooms | Hidden in the app; the server still has them |

### Client (web/)

- Three tabs: Tonight (home), Lounge, Chats. Top bar on a wide screen,
  bottom bar on a phone. One tab shows at a time on every screen.
  (`room/layout.js`, `room/shell.js`, `ui/topbar.js`)
- Tonight: the "who can knock" bar with Change (`ui/reach.js`), "Tonight in
  London, N here now", mask cards with name, "Woman, 29", one line, one
  button. The rules for who is listed are pure functions in
  `room/tonight.js`, with unit tests in `tools/e2e/unit/tonight.test.mjs`.
- The person sheet: one white Knock; Block and Report quiet below.
- Knocks: a toast "leo knocked" with See; the floating tray is gone
  (`room/knocks.js`).
- Chat: Leave in the header opens the Leave sheet ("Leave and block",
  Report, a letter for members). The 3-step ladder is now the closer bar:
  one sentence, at most one button (`room/thread.js`).
- Lounge: the first room the server picks, no picker, no photo or GIF
  buttons (`room/rooms.js`).
- Me: My card, Who can knock, Sounds (2 switches), Blocked people, Save my
  card (guests) or Account (change password, delete account), the desk for
  staff, Leave Drift with a confirm (`ui/me.js`).
- Enter: name, age and I am, one Enter button, the 18+ line, and Sign in
  in a sheet (`session/enter.js`).
- Removed for good: notes to self, "pick this up tomorrow", the closeness
  glow and heart, openers, the "you talked before" line, the people
  filters, halos on cards, the room picker (`room/closeness.js` is gone).
- The black and white look (v2) is now the default. `?ui=v1` still shows
  the old colours, and only a look asked for in the address is remembered.

### Server

See [../../tonight-server.md](../../tonight-server.md): the city on
cards, `hide_city`, `knocks_from` women and men, text-only rooms,
`POST /auth/upgrade`, `DELETE /me`, `POST /me/password`.

### Second round (same day): the rest

- Share: one word button in a close chat, with Photo and Voice note
  (`media/media.js` `shareButton`). GIFs are gone from chats (question 5).
- Photos in private chats are always view once. A view-once photo opens
  with a tap and closes after 10 seconds; no press and hold.
- A letter after a chat ended: "Write a letter" on the ended chat for
  members, for 24 hours (`hello.letter_to`, `door_closed.letter_until`).
- Busy hours: "London is busiest from 9 PM to 1 AM." on Tonight, in your
  own time, only after the server has a week of real counts
  (`hello.busy`, `internal/busy`).
- The desk menu marks the open page with a straight line and bold text;
  tags no longer spill over on a phone.

### Still open

- Turning on "Hide my city" moves you out of the city room only at the
  next connect.
- A guest who saves their card after a chat ended gets no letter chance
  for that chat (docs/tonight-server.md).
