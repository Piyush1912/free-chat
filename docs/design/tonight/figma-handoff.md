# Tonight: Figma handoff

How to rebuild these mockups as a Figma file, one to one. The HTML is
already laid out the way the file should be: every CSS variable is a Figma
variable, every class is a component or a layer, and every flex box is an
auto layout frame.

## Pages

Make one Figma page per HTML file, in this order:

| Figma page | From | What is on it |
| --- | --- | --- |
| 00 Cover | 00-cover.html | Title, date, status, links to pages |
| 01 Foundations | 01-foundations.html | Variables shown as swatches, text styles, space, radius, icons |
| 02 Components | 02-components.html | Every component set with all its variants |
| 03 Screens | enter, tonight, tonight-reach, tonight-empty, person, knock, chats, chat, lounge | Frames at Phone 375 and Desktop 1280 |
| 04 Panels | panels-me, panels-safety, panels-photos, panels-account | Sheets at Phone 375 (desktop shows the same content as a 480 dialog) |
| 05 States | states.html | Loading, offline, errors, ended, empty |
| 06 Flows | flows.html, flows.md | Prototype board: frames joined by arrows labelled with the trigger |
| 07 Redlines | redlines.html | Tonight and Chat with sizes |

## Frame names

`Screen / Platform Width`, for example:

- `Tonight / Phone 375`, `Tonight / Desktop 1280`
- `Tonight / Who can knock open / Phone 375`
- `Knock / Write / Phone 375` (the board label above each frame is the name)
- `Me / My card / Phone 375`

Phone frames are 375 x 812, desktop frames 1280 x 800. Boards in the HTML
print the frame name in small capitals above each frame.

## Variables

One collection, `Drift`, one mode, `Dark`. Names use slashes in Figma and
dashes in CSS (`color/text/primary` is `--color-text-primary`).

| Group | Variables |
| --- | --- |
| color | `bg #000000`, `raise #0A0A0A`, `text/primary #FFFFFF`, `text/secondary #B3B3B3`, `text/muted #8F8F8F`, `line/hairline #FFFFFF 14%`, `line/edge #6B6B6B`, `line/focus #FFFFFF`, `fill/hover #FFFFFF 6%`, `fill/pressed #FFFFFF 12%`, `ink #000000`, `scrim #000000 72%`, `accent #FF453A`, `mark #FFFFFF 16%`, `mark/me #FF453A 38%` |
| space | `2, 4, 8, 12, 16, 24, 32, 48, 64` |
| radius | `8, 12, 16, 20, pill (999)` |
| line | `1` |
| icon | `16, 20, 24`, `stroke 1.5` |
| size | `touch 44`, `bar 56`, `bar-desk 64`, `rail 360` |
| type | `12, 14, 16, 20, 24, 32, 40, 64` |

## Text styles

| Style | Font | Weight | Size / line height |
| --- | --- | --- | --- |
| Display/Hero | Bricolage Grotesque | 700 | 40 / 1.02 (64 on desktop), tracking -3% |
| Display/L | Bricolage Grotesque | 600 | 32 / 1.1, tracking -2% |
| Heading/L | Bricolage Grotesque | 600 | 24 / 1.15 |
| Heading/M | Bricolage Grotesque | 600 | 20 / 1.2 |
| Body/M | Instrument Sans | 400 | 16 / 1.5 |
| Body/M Strong | Instrument Sans | 600 | 16 / 1.5 |
| Body/S | Instrument Sans | 400 | 14 / 1.5 |
| Label | Instrument Sans | 500 | 14 / 1.5, color/text/secondary |
| Caption | Instrument Sans | 400 | 12 / 1.5 |
| Brand | Bricolage Grotesque | 700 | 20, the dot in color/accent |

Fonts are in `web/fonts`.

## Components

Each row is one component set. Properties are Figma variant properties.
The class column is the CSS that draws it.

| Component | Properties | Class | Auto layout |
| --- | --- | --- | --- |
| Button | Variant = Primary, Secondary, Quiet, Done, Off. State = Default, Hover, Focus, Pressed, Disabled, Loading. Size = M, S. Label (text) | `.button`, `.button--primary`, `--quiet`, `--done`, `--off`, `--s`; `.is-hover`, `.is-focus`, `.is-pressed`, `.is-disabled`, `.is-loading` | Row, centre, gap 8, padding 0/24 (S: 0/16), min height 44, radius pill |
| Icon button | Icon = Back, Close, Send. State = Default, Ready, Locked | `.icon-button`, `--ring`, `--filled`, `--locked` | 44 x 44, radius pill |
| Input | State = Default, Focus, Error, Disabled. Label (bool) | `.field`, `.input`, `.is-focus`, `.is-error`, `.is-disabled`, `.field__error` | Column gap 8; input 48 high, padding 0/16, radius 12 |
| Chip | Selected = On, Off | `.chip[aria-checked]` | Row gap 6, min height 44, radius pill; On adds check icon |
| Option row | Selected = On, Off. Hint (bool) | `.option-list`, `.option-row` | Row gap 12, min height 52, padding 8/16; list has 1px hairline and radius 16 |
| Switch | Value = On, Off | `.switch`, `.switch--on`, `.switch-row` | Track 44 x 26, knob 16; the word On/Off beside it |
| Count | Value (text) | `.count` | Min 20 x 20, padding 0/6, color/accent fill, ink text, bold 12 |
| Mask | Size = 24, 32, 40, 48, 64, Fill. Shape = Round, Square. State = Here, Gone | `.mask`, `--24` ... `--fill`, `--square`, `--gone` | Image fill from `faces/<name>.svg`; Gone at 40% opacity |
| Person card | Action = Knock, Knocked, Open, Off | `.person-card`, `--off` | Column gap 8: Mask Fill Square, name, gender-age, about (2 lines), Button S |
| Top bar | Platform = Phone, Desktop. Page = Tonight, Lounge, Chats | `.top-bar`, `.top-bar__nav` | Row, space between, 56 high (desktop 64), padding 0/16 (24) |
| Tab bar | Tab = Tonight, Lounge, Chats | `.tab-bar` | Row of 3 equal tabs, 56 high + 1px line, words only |
| Reach bar | Value = Anyone, Women, Men, Members, Nobody | `.reach-bar` | Row gap 12, padding 8/16; text column + Button S "Change" |
| Closer bar | Step = Talk, Asked, Asked you, Close | `.closer-bar`, `--close` | Row gap 12, padding 8/16; sentence + optional Button S |
| Banner | Variant = Offline, Notice | `.banner` | Row gap 12, padding 8/16, 1px edge line below |
| Chat row | State = Knock, Unread, Read, Waiting, Ended. Selected = On, Off (desktop only) | `.chat-row`, `--knock`, `--unread`, `--read`, `--waiting`, `--ended` | Row gap 12, min 72, padding 12/16; Mask 48, text column, Count |
| Bubble | Variant = Theirs, Mine, Knock, Sealed, Opened, Voice | `.bubble`, `.message--mine`, `.bubble--knock`, `.bubble--sealed`, `.bubble--opened`, `.bubble--voice` | Padding 10/14, radius 18; Sealed 220 x 165 dashed |
| Line (lounge) | Mention = None, Other, Me | `.line`, `.line--at-me`, `.mention`, `.mention--me` | Row gap 12; Mask 40, column gap 2 |
| Composer | State = Empty, Typed, Locked. Share (bool) | `.composer`, `--locked` | Row gap 8, padding 12/16; input pill 48 + Send |
| Sheet | Platform = Phone, Desktop | `.sheet`, `.sheet__grab`, `.sheet__head`, `.sheet__actions`, `.sheet__quiet` | Column gap 16, padding 8/24/24, radius 20 top (desktop: 480 wide, all corners) |
| Toast | Variant = Info, Undo, Knock | `.toast` | Row gap 12, min 52, radius pill, 1px edge |
| Empty state | Title, Body, Action (bool) | `.empty-state` | Column centre gap 12, padding 48/24 |
| Skeleton | Shape = Card, Line | `.skeleton` | Hairline outline only |

That is the whole library: 22 components. Do not add more without a
screen that needs one.

## Layers

Name layers like the BEM class without the dots: `person-card`,
`person-card__face`, `person-card__name`. Sub-parts in the HTML use
`block__part`, which maps to a nested layer named `part`.

## Prototype

On page 06, connect frames with Figma prototype links that use the trigger
written on each arrow in flows.html:

- "Tap X" is On tap on the X button.
- "They ..." and "Back within 45 s" are After delay links (use 1500 ms) and
  stand for an event from the other person or the server.
- "10 s" is After delay 10000 ms.
- Sheets open as Overlay, bottom aligned, with color/scrim behind; on
  desktop as Overlay, centred.

## Rebuilding the HTML

```
cd docs/design/tonight/src
node build.mjs     # writes the HTML pages from pages/ + base.css + macros
node shot.mjs      # screenshots at 375 and 1280, checks for side scroll, writes thumbs/
```

`build.mjs` holds the cast (names, ages, lines) and the component macros,
so a change to a component changes every screen.
