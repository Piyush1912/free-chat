# Drift: HTTP and WebSocket API

All request and response bodies are JSON. Every error looks like
`{"error": "<message>"}`, with a status code that matches the problem. If
something breaks inside the server, it returns `500` with a general message.

Calls that need a login send `Authorization: Bearer <token>`. A token lasts
24 hours. The server cancels (revokes) a token at once in three cases: when
the person is banned, when they press Leave (`POST /auth/logout`), or, for
a guest, when someone else takes their name (see 1). A request with a revoked guest token gets `401` with the message
"someone took your name while you were away, pick another". Any other
revoked token gets "session ended, please join again".

The web client saves three things in `localStorage`: the token, the card
and past private chats. So if you close the tab and come back within 24
hours, you are still logged in. After that, the page offers "Continue as
<name>". Leave deletes all three from the device and calls
`POST /auth/logout`. Leave does not wait for that call; if it fails, the
token still runs out within 24 hours.

Every answer to a signed-in call, and every sign-in answer, has
`Cache-Control: no-store`, so no cache keeps a token or an email.

---

## 1. Joining

The server refuses some networks with `403`: VPNs, proxies, Tor exits and
hosting providers. This applies to every way in (guest, register, login) and
to every later request with a token. `BLOCK_ANONYMIZERS` turns this on. The
lists are in `internal/anonymizer` and are updated daily. iCloud Private
Relay is allowed. The server never checks local and private addresses.

### GET /auth/challenge → 200
`{ "challenge": "...", "difficulty": 18, "expires": 1800000600 }`

This is a small puzzle (a signed proof of work) for one sign-up. It makes
mass sign-ups slow for bots. The browser must find a decimal `nonce` so that
SHA-256(`challenge + ":" + nonce`) starts with `difficulty` zero bits. The
browser solves it in `web/pow-worker.js` while the person fills in the form.
The server accepts each challenge once, for 10 minutes. With
`POW_DIFFICULTY=0` the challenge is empty and no proof is needed.

During a sign-up surge the puzzle gets harder. The server counts sign-up
attempts across the whole site over the last 10 minutes. Past 50, each
doubling adds one bit (twice the work), up to 22 bits (16 times the normal
work). So a thousand bots from many clean addresses still pay more for
every card (`internal/auth/surge.go`).

### POST /auth/guest → 201
Creates a profile card for one visit. No email, no password.

```json
{ "name": "rahul", "gender": "male", "age": 24, "tags": ["night owl", "cricket"],
  "about": "cannot sleep, can talk", "location": "Delhi",
  "accept_terms": true, "proof": { "challenge": "...", "nonce": "143218" }, "website": "" }
```

- `accept_terms` must be true. The server stores which terms version the
  user agreed to, and when (see `user.TermsVersion`).
- `proof` must solve a new, unused challenge.
- `website` is a hidden field that people never see. Only bots fill it in.
  If it has any text, the sign-up is refused.

Each failure returns `400` with a message to show to the user.

| Field | Rule |
|---|---|
| name | 2–32 of `A-Z a-z 0-9 . _ -`. No spaces and no other letters or signs: a name is easy to @mention and cannot copy someone with look-alike letters. Spaces around it are dropped. Staff words (admin, moderator, ...) are reserved. If someone online already uses the name (ignoring case), the server returns `409`. A guest name becomes free once its owner leaves. The next guest or member who takes it revokes the old owner's token |
| gender | male, female, non-binary, femboy, other, couple |
| age | 18–99 |
| tags | "Here to": up to 3 tags of your own choice. Each is 1-20 letters, numbers, spaces, `_` or `-`, in any script. Duplicates (ignoring case) are removed. Optional |
| about | up to 140 characters |
| location | optional, up to 40 characters ("Mumbai", "St. John's, NL") |

All text goes through the live word filter. If a name or tag matches it,
the server rejects it. In about and location, the server hides the word
with stars (masks it). If the word is a blocked word, the server rejects it.

Response: `{ "token": "...", "user": Self }`

### POST /auth/register → 201
Takes the same fields as guest sign-up (including `accept_terms`, `proof`,
`website`), plus `email` and `password` (8–72 bytes). Member names are
unique. Returns `Self`. After this, the member logs in.

The email must be at a mainstream provider: Gmail, Outlook (and Hotmail,
Live, MSN), Yahoo, iCloud or AOL (`internal/auth/email.go` has the list).
Any other domain gets `400` "use an email from Gmail, Outlook, Yahoo,
iCloud or AOL". Upgrade (`/auth/upgrade`) has the same rule. Sign-in does
not check it, so older accounts still work. `EXTRA_EMAIL_DOMAINS` adds
domains for a test server.

Register, guest sign-up and upgrade share one limit: 30 new profiles per network per
10 minutes. After that, the server returns `429`. A new account (register
or upgrade) also has a tighter limit: 3 per network per day ("too many new
accounts from your network today, try again tomorrow"). Guests come and go,
but an account is kept, so a bot farm on one clean address stops at 3.

If the email already has an account, register says so ("email already
registered"). This tells a stranger that the email has an account. We accept
this risk: there is no email check, so a vague message would confuse real
people, and the limit above keeps anyone from testing many emails.

### POST /auth/login → 200
`{ "email": "...", "password": "...", "accept_terms": true, "code": "123456" }` → `{ "token": "...", "user": Self }`

`code` is only for staff who turned two-step sign-in on. Without it, a
right password gets `401` with `"code": "code_needed"`, and the card shows
a code box. A wrong or already-used code gets `401`. A code is checked only
after the password, and each code works once.

`accept_terms` is required. So a member who joined before the current terms
must agree to them the next time they sign in.

The limit is 8 attempts per email and 20 per network in 10 minutes. After
that, the server returns `429`. This happens even with the right password,
until the 10 minutes end.

### POST /auth/upgrade → 200
Needs a guest's login. Body: `{ "email": "...", "password": "..." }`, with
the same rules as register (a valid email; a password of 8–72 bytes). It
turns the guest into a member and keeps everything: the same user id,
name, card, settings and open chats. The answer is `Self`, like register,
now with `"kind": "member"` and the email. The token keeps working (a
token names the account, not the kind), so there is no new token. Everyone
online gets a `presence` `update` with the member flag.

Errors: `409` "you already have an account" (already a member), `409`
"email already registered" (the same as register), `409` "that name
belongs to a member" (a guest who took an offline member's name cannot
keep it), `400` a bad email or password, `429` the shared sign-up limit
below (upgrades count in it too).

### POST /me/password → 200
Needs a member's login. Body: `{ "old_password": "...", "new_password": "..." }`.
The new password follows the register rule (8–72 bytes). On success the
server cancels every token the account has and closes its live
connection, then answers like login: `{ "token": "...", "user": Self }`.
Save the new token and reconnect with it.

Errors: `403` "only members have a password" (a guest), `403` "your
current password is not right", `400` a bad new password, `429` too many
tries (the same per-email limit as login: 8 in 10 minutes).

### DELETE /me → 204
Needs a login, guest or member. Body: `{ "name": "..." }`, the account's
own name typed again (case and spaces at the ends do not matter). The
server closes the live connection and deletes the account the same way
the retention job deletes old guests: the user row and everything that
hangs off it (messages, letters, blocks, images and their files, karma,
devices), and their lines in the rooms' recent history. Reports and the
moderation log keep their rows with the person's id cleared. The name and
email are free again at once. Everyone online sees a `leave`.

Errors: `400` "type your name exactly to delete your account".

### POST /auth/logout → 204
Needs a login. Cancels every token the account has, on every device, and
closes its live connection. A second call with the same token gets `401`.

### GET /me → 200, PATCH /me → 200
PATCH can change only these fields: `tags`, `about`, `location`, `photo_id`
and the settings below. `photo_id` is an image you uploaded; `null` removes
it. Fields you do not send keep their value. Name, age and gender cannot
change during the visit. Only members can set a photo. Guests get `403`, and
others always see their face instead. Everyone online receives a `presence`
update.

| Setting | Values | Effect |
|---|---|---|
| knocks_from | anyone (default), members, women, men, nobody | Who can start a private chat with you. `women` lets in only people whose stored gender is female, `men` only male. The server checks the gender given at sign-up, also when the knocker hides it. Everyone else (non-binary, femboy, other, couple) is refused under both |
| hide_gender | true, false | Cards that strangers see do not include `gender`. People you talk to still see it |
| hide_city | true, false (default) | Your card leaves out `city`, and the server does not put you in your city's room: only your country's room. The card changes at once; the room change takes effect at the next connect |

### Card and Self
A Card is what other people see about you. Self is what you see about
yourself.

```json
{
  "id": 7, "kind": "guest", "role": "user",
  "name": "rahul", "gender": "male", "age": 24, "tags": ["night owl", "cricket"],
  "about": "...", "location": "Delhi",
  "country": "IN", "city": "Mumbai",
  "has_photo": true,
  "online_since": 1791490000
}
```
- There is no face address: the client draws the face from `name` and
  `gender` (`GET /avatar/v3/{gender}/{name}`, section 2c; `unset` when the
  gender is hidden).
- `country` is a two-letter code (ISO 3166-1 alpha-2). The server finds it
  from the visitor's IP at sign-up. It is empty when unknown. Show it as an
  SVG flag, not an emoji.
- `city` is the name of the person's city room, the same as the city
  entry in their own `hello.places`. The server finds it from the address
  each socket connects from and never stores it. It is missing when
  unknown, or when the person turns on `hide_city`.
- `gender` is missing when the person hides it from strangers. It comes in
  the `door` event once a chat opens. Clients colour names by gender only
  inside an open chat. This way nobody can search the room for women.
- Clients draw a halo round the face from `gender`: blue for male, pink
  for female, none for other genders or when `gender` is missing.
- `knocks_from` is `members`, `women`, `men` or `nobody` when the person
  limits who can knock. It is missing when anyone can. Clients turn off
  Knock and say why ("Not taking knocks", "Takes knocks from members",
  "Takes knocks from women"), so nobody writes a knock that will be turned
  away.
- `role` is `user`, `moderator` or `admin`. Clients show a moderator's or
  admin's name in the staff colour (lime, `--staff`) everywhere, with a
  shield and the word "Moderator" or "Admin" next to it. The staff colour
  replaces the gender colour.
- A Card never includes a photo. Everyone is shown as their face.
  `has_photo` says that a member has a photo. `photo_url` appears in `Self`,
  and in a `closer` event once both people choose to get closer. With it
  comes `photo_id`, the photo's image id, so the viewer can report the
  photo (`target_type: media`).
- `Self` also includes `knocks_from` (always, `anyone` too), `hide_gender`
  and `hide_city`. `Self.city` is your own city even when `hide_city` is
  on, so the settings screen can name what it hides. `GET /me` and
  `PATCH /me` include it while you are connected.

---

## 2. Images

### POST /media/upload → 201
Send `multipart/form-data` with one field, `image`. It must be JPEG, PNG,
GIF or WebP, up to 10 MB, and at most 40 megapixels. The server re-encodes
the image (saves it again as a new file). This removes EXIF and GPS data.
If a phone photo's EXIF says to turn it, the server turns it first, so it
shows the right way up.

```json
{ "id": 12, "url": "/media/own/12/full", "thumb_url": "/media/own/12/thumb",
  "width": 1280, "height": 960 }
```
Errors: 413 too large, 415 not an image, 403 a banned image, 429 more than
20 uploads in 10 minutes. A 415 for a HEIC photo says "HEIC photos are not
supported yet. Choose a JPEG or PNG." A 415 for a moving (animated) WebP
says "Moving WebP images are not supported. Send it as a GIF."

"Too large" also covers images that would take too much memory to open,
even when the file is small. A progressive JPEG counts about 4 bytes more
per pixel for each colour channel, so a colour progressive JPEG can be at
most about 10 megapixels (about 17 for a normal phone photo's colour
layout).

An animated GIF (two or more frames) stays animated. The server re-encodes
it as a GIF. It keeps only the frames, colour palettes and timing; it drops
comments and extra bytes at the end. The response adds `"animated": true`.
Some animated GIFs become a still JPEG of the first frame: those over 1280
px on a side, over 600 frames, or over 64 megapixels when you add up all
frames. You can send an image you uploaded before again (by `media_id`).

**No image has a public URL.** Every image request needs
`Authorization: Bearer`. Every response has
`Cache-Control: no-store, private`. To show an image, fetch it and draw the
bytes. An `<img src>` cannot send the token. If the viewer is not the owner,
the server adds a faint mark across the image (a watermark). The mark
repeats the viewer's name, account id and the time. Animated GIFs do not
get the mark. We cannot block screenshots, but the mark shows who leaked an
image.

### POST /media/{id}/blurred → 201
A multipart upload with one `image` part: a copy of one of your photos that
the app blurred in the browser. The app finds faces on the device with
MediaPipe, served from this server at `/vendor/mediapipe/` (`make
mediapipe`), so the photo never goes to a face service. The copy is stored
exactly like one from `/blur`: it points at the original, which only you
and staff can open. It must be the same size as the original's full
image. It counts as one upload. The response is the same as an upload
response, with `original_url`.

Errors: 403 not yours or removed, 415 a GIF, 400 a different size.

### POST /media/voice → 201
Uploads a voice note: a multipart form with `duration_ms` (the recorder's
measure) and then a `voice` file, Opus in WebM (Chrome, Firefox, Android)
or MP4 (Safari), at most 640 KB. With ffmpeg (`VOICE_FFMPEG`, default
`ffmpeg`) the server re-encodes it to mono Opus at 24 kbit/s in WebM,
speech settings, low rumble and hiss cut, every tag dropped, cut at 60
seconds, and measures its length itself; a file ffmpeg cannot decode is
refused. Without ffmpeg it is stored as recorded and `duration_ms` must be
1 to 60,000. It counts as an upload (the same limit as photos).

```json
{ "id": 9, "url": "/media/own/9/full", "voice": true, "duration_ms": 4200 }
```

It is sent like a photo: `media_id` in a `dm` (rooms are text only), with `view_once`
to make it play once. A message's `image` then has `voice: true` and
`duration_ms`, and no `thumb_url`. Voice notes follow the photo rules:
only after both people choose to get closer in a private chat, and
reported, hidden and removed the same way. They are not watermarked.

Errors: 415 not a recording, 413 longer than 60 seconds (or over the
size), 400 no recording.

### POST /media/{id}/blur → 201
`{ "whole": false }`

Makes a copy of one of your photos with every face it finds blurred out
completely. With `whole: true`, it blurs the whole photo. A separate face
service (the sidecar at `BLUR_URL`) does the work. The app uses this only
when it cannot blur in the browser (`/blurred` above). It counts as one upload.
If you blur a blurred copy, the server starts again from the original.

The response is the same as an upload response, plus `faces` (how many
faces it found) and `original_url`. Show the result before sending, because
the service can miss small faces or faces turned to the side. Send the copy
by its `id`.

The original stays on the server. Only its owner and staff can see it. The
data retention job (`DATA_RETENTION`) deletes it later, with its copies.

Errors: 403 not yours or removed, 415 a GIF, or `can't blur photos right
now` when the face service is off or fails. The server never sends the
unblurred photo instead.

### GET /media/own/{id}/{full|thumb|original} → 200
Your own image, without a mark. `original` is the photo behind a blurred
copy. Staff can open any image, including hidden ones. Their copy has their
name on it. The server writes each such open to the moderation log as
`view_media`. Anyone else gets `404`.

### GET /media/t/{ticket}/{full|thumb} → 200
An image someone shared. Message events and revealed profile photos include
these URLs. The ticket is signed. It names who can open it:

- a room image (from before rooms became text only): everyone who is signed in;
- a private chat image: the two people in the chat;
- a profile photo: the one viewer.

A message's ticket lasts as long as the message (`DATA_RETENTION`). A
profile photo's ticket lasts 24 hours, and the client gets a new one at
every reconnect. If someone forwards the URL, it opens nothing for anyone
else.

When a moderator removes the message (or reports hide it), its image no
longer opens through the message's ticket, for anyone, the sender included:
`410` ("this message was removed"). The sender can still open it at
`/media/own/{id}`. If the reports are dismissed, it opens again.

A **view-once** image (`image.once`) has no thumbnail. Each viewer can open
its `full` one time. The sender can always open their own. The first open
sends `viewed` to the sender. Any later open returns `410` ("already
opened"). An open counts once it starts, even if the download stops.

### POST /media/t/{ticket}/captured → 204
The viewer's browser saw a screenshot shortcut, PrintScreen or a print
while a private photo was on screen. This works only for private-chat
tickets, and only from the other person in that chat (otherwise `404`). The
sender gets a `captured` event
(`{ "type": "captured", "id": message id, "by": viewer }`).

### GET /gifs?q=&next= → 200
Searches a GIF library. When `q` is empty, it returns trending GIFs. It
works only when the server sets `GIF_PROVIDER` (giphy, rating r; or tenor,
contentfilter off) and `GIF_API_KEY`. Otherwise it returns `404`. Each
person can search 60 times a minute.
```json
{ "results": [{ "id": "abc", "title": "...", "preview_url": "https://media.giphy.com/...", "width": 200, "height": 150 }],
  "next": "24", "provider": "giphy" }
```
Show the provider's name and logo (attribution) in the picker.

### POST /gifs/import → 201
`{ "id": "abc" }`

The server downloads that GIF from the library's own media servers. It
stores it as your upload, with the same limits, rate and response as
`POST /media/upload`. Send it with its `media_id` like any image.

---

## 2b. Faces

Every name has a pixel-art animal face. The same name always gives the same
face. Case, spacing and characters that look alike do not matter. Because
of this, the server stores nothing. Responses are cached for a year.

### GET /avatar/v1/{name}?scale=1..16&blink=1 → 200 image/png
24 x 24 pixels for each scale step (default 1). `blink=1` draws the eyes
closed, for an idle animation. Show it with `image-rendering: pixelated`.

### GET /avatar/v1/{name}/info → 200
```json
{ "name": "night_owl", "tier": "common", "species": "mouse", "animal": "Mouse",
  "colour": "Field", "face": [16, 14], "roundness": 2.19, "ears": "round",
  "ear_size": 3, "eye_shape": "sparkle", "eye_size": 2, "eye_gap": 3,
  "muzzle": [4, 3], "mouth": "o", "markings": "none", "blush": true,
  "extra": "shades", "url": "/avatar/v1/night_owl" }
```
`tier` is common (75%), rare (17%), epic (6%) or legendary (2%).

### GET /avatar/rules → 200
Returns the limits every animal follows (face size, ears, eye shapes and
sizes, mouths, colours), the chance of getting each animal, and an
`example` name that draws it.

---

## 2c. Society marks (faces V2)

Clients show the V3 face (`GET /avatar/v3/{gender}/{name}`, a bust with a
mask; `unset` for a hidden gender), made from the card's name and gender. The server still serves V2
below, for old links. The `/faces` page uses V3 too: you type a name, pick a
gender, and see the face.

Some V3 faces are rare. The name decides it, like everything else about the
face. A rare face keeps its animal, shape and colours, and gets a finish on
top:

| Finish | How often | Look |
|---|---|---|
| Gilded | 1 in 10 | gold edge and gold inlays |
| Pearl | 1 in 25 | a pale, shiny mask with a white-gold edge |
| Obsidian | 1 in 100 | a dark mask with a glowing edge in the gender colour |

Nothing else shows the rarity: no badge, no label. You see it in the face.

Before V3, everyone's face was a society mark. A mark has an animal mask, a
metal, a mark on the forehead, a rank and a member number. The server makes
all of it from the name alone. In V2 the rank was initiate (75%), adept (17%), keeper (6%) or
grandmaster (2%).

### GET /avatar/v2/{name}?style=poly|pixel&scale=1..16&anim=1
`poly` is a low-poly SVG. `pixel` is a 32 x 32 PNG (`scale` multiplies it).
`anim=1` adds the Grandmaster shine (sheen) to a poly mark. It is hidden
when the user asks for reduced motion. Without `style`, the server's
`AVATAR_STYLE` config decides, and the response is cached for a day. With
`style`, it is cached for a year.

### GET /avatar/v2/{name}/info → 200
```json
{ "name": "night_owl", "rank": "grandmaster", "title": "The Lantern Fox", "number": "2101",
  "animal": "Fox", "metal": "Gold", "eyes": "glow", "glow": "Lantern", "mark": "third eye",
  "frame": "Circle", "face_width": 0.95, "ears": 0.88, "snout": 0.99, "url": "/avatar/v2/night_owl" }
```

### GET /avatar/parts → 200
Returns every part a mark can have (animals, metals, eyes, glows, marks,
frames) and the chance of each rank.

---

## 3. WebSocket: GET /ws?token=...&device=...&print=...

`device` and `print` are optional device signals (internal/device):
`device` is a random id the browser keeps (16 to 64 letters, digits or
`-`), `print` a 64-digit hex SHA-256 of coarse traits. The server stores
only keyed hashes of them and ignores values of the wrong shape. A ban
keeps the banned account's device hashes, with its network's, until it
ends; an unban drops them. Device rows not seen for the data retention are
deleted.

Before the upgrade, a strong match against a running ban bans the account
at once and answers `403` ("you are banned"): the same `device`, or the same
`print` from the banned account's network. The new ban ends with the old
one, the audit log records it as automatic (no actor), and the account's
own devices join the list, so the next account is caught too. Staff are
never banned this way. A `print` match from another network bans no one; it
is listed for moderators (`GET /admin/evasion`).

When the server is too busy to take more people (its sender is a second or
more behind), it answers the upgrade with `503` and a `Retry-After` of 2 to
6 seconds, instead of taking you in and slowing everyone down. Try again
after that, with some randomness, so a crowd does not all come back at once.

Each frame is one JSON object. Sometimes several frames wait for the same
client. Then the server sends them as one WebSocket message, with one frame
per line (separated by `\n`). This way a busy room costs one write, not
hundreds. Clients must split every message on newlines before parsing.

The server writes to each connection at most once per time window. After a
quiet time, the first frame goes out at once. If more frames come soon
after, the server waits until the window ends and sends them together. The
window is 40 ms when up to 2,000 people are online. After that it grows by
20 µs for each extra person, up to 200 ms at 10,000 people. This keeps the
number of writes per second the same as more people join.

The server sends `presence` frames in a batch once a second. A batch has
each person's latest change in that second, for everyone, in one message.
For example, a card edit right after a join is still sent as a `join`. A
join and then a leave is sent as just the `leave`. A `leave` can name
someone the client never saw join; ignore it. The batch also goes to the
people it is about, so you may see your own `join` or `update`; treat it
like any other card update. Your own card edits also come back to you at
once. If someone knocks before their `join` was sent, the server
sends that `join` first.

### Server → client

| type | When | Payload |
|---|---|---|
| `people` | on connect, just before `hello` | `people`: everyone online (you included; leave yourself out), each Card in short form: `[id, name, gender, age, online_since, flags, tags?, about?, location?, country?, knocks_from?, city?]`; `flags` adds 1 member, 2 has a photo, 4 moderator, 8 admin; empty fields at the end are left off, and an empty field before a set one keeps its place (`""`, or `null` for tags), so a card with a city and no limit on knocks ends `..., "", "Mumbai"]`; `gender` is "" when hidden. Every newcomer in the same second gets the same message |
| `hello` | on connect | `you` (Self), `rooms` (`[{id, name}]`), `rate_limit` (`{remaining, reset_in_seconds}`: seconds left in the current window), `doors` (`[{with, open, knocked_by_me?, knock?{id, from, content, ts}, asked_by_me?, asked_by_them?, close?, peer?, away?, card?}]`). `doors` lists your private chats that are still open or knocking, the waiting knock, and how far you are on the reveal ladder. Once close, `peer` is the other's Card plus `photo_url` and `photo_id`. `away` means they dropped off and the chat is waiting for them; `card` is their Card, since they are not in `online`. After a reconnect, rebuild the chat state from this. `places` (`[{id, name}]`, city first, then country; only the country when `hide_city` is on) and `tag_rooms` (`[{id, name}]`, one per tag on your card) are your own rooms, and `first_room` is the room to show first: the most specific place room with 5 people in it, else the main room. Right after hello the server puts you in the rooms listed in `in` (room ids) and sends a `history` for each: do not send `join` for them. `in` is the main room, your places and tag rooms minus any you left, plus other rooms you joined: the server remembers each `leave` and `join` (in memory, and in the `room_choices` table, so across reconnects and restarts). The main room cannot be left; a `leave` for it is ignored. `letter_to` (`[{id, name, until}]`, left out when empty; members only): people whose open chat with you ended less than 24 hours ago, whom you may still send one `letter`; `until` is the Unix second the chance ends. `busy` (`{place_id, from_utc, to_utc}`, left out when there is no data): the busiest 4 hours of the first of your `places` (city, then country) with a week of samples; `place_id` is that room's id from `places`, and the hours are UTC hours of the day (0 to 23) from `from_utc` up to, not including, `to_utc`, which may wrap past midnight (`22` to `2`). See Busy hours |
| `rooms` | an admin opened, renamed or closed a room | `rooms` (`[{id, name}]`): the main room and every room an admin opened, in order. Place and tag rooms are not in it; each person gets their own in `hello`. If your room is gone, the server has already taken you out of it; show another (the main room) |
| `presence` | someone joins, edits, leaves (sent in a batch each second) | `event`: `join` (also a reconnect), `update`, `leave`; `user_id`; `user` (the Card in the same short form as `people`, not on leave) |
| `history` | after `join` | `room_id`, `messages`: up to 20 chat events, **newest first** |
| `chat` | a room message | Sent as an array to save bytes, since everyone in the room gets it: `["c", id, room_id, sender_id, name, content, image?, filtered?]`, empty fields at the end left off; `image` is `{media_id, url, thumb_url?, once?, animated?}`. There is no time: it is in the id, `(id >> 12)` milliseconds after 2026-01-01 UTC. `history` still lists messages as objects with `ts` |
| `dm` | a private message (the sender gets a copy too) | `id, from, to, content, image?, ts, knock?, filtered?` (`image` as in `chat`) |
| `door` | someone answered a knock | `with`: the other person's Card, gender included |
| `door_closed` | someone declined a knock, or a chat ended because they did not come back | `with`, `reason` (`declined` or `left`), `by_me?` (true for the person who declined), `letter_until?` (Unix seconds; only when an open chat between two members ended because they did not come back: you may still send them one `letter` until then, even while they are offline) |
| `closer` | either side asks to get closer | `with`, `asked_by_me?`, `asked_by_them?`, `close?`; once `close`, `peer` is the other's Card plus `photo_url` and `photo_id` |
| `tomorrow` | the other side wants to continue the chat later | `from` |
| `letter` | it is time to deliver a letter, and you are online | `id, from, name, content, sent_at` |
| `letter_sent` | the server saved your letter | `to`, `deliver_at` |
| `viewed` | someone opened your view-once image (the viewer's own tabs get it too) | `id` (the message), `by` |
| `removed` | a moderator removed a message | `message_id` |
| `notice` | you were muted, kicked or banned, or staff acted on a report you sent | `code` (`muted`, `kicked`, `banned`, `report_actioned`), `text, until?` |
| `error` | a command failed | `error`, `code`: INVALID, FORBIDDEN, NOT_FOUND, RATE_LIMITED, CONFLICT, UNSUPPORTED, RECONSIDER, ... |

### Client → server

| type | Fields | Notes |
|---|---|---|
| `join` / `leave` | `room_id` | Room 1 is the main room, and it cannot be closed. The app is in one room at a time: it leaves the old one before joining the next. A room that is not open answers NOT_FOUND |
| `chat` | `room_id`, `content`, `confirm?` | You must join the room first. Rooms are text only: a `chat` with `media_id` (a photo, GIF or voice note) is refused with `UNSUPPORTED` "rooms are text only; send photos in a private chat". Old room images in `history` still show |
| `dm` | `to`, `content` and/or `media_id`, `view_once?`, `confirm?` | See Knocking |
| `closer` | `user_id` | Ask to go one step up the reveal ladder. Needs an open chat |
| `tomorrow` | `user_id` | Tell them you want to continue the chat later. Needs an open chat |
| `decline` | `user_id` | Say no to their knock. Only the person who was knocked on can do this, and only before the door opens (`NOT_FOUND`) |
| `letter` | `to`, `content`, `confirm?` | Members only, to a member you have an open chat with, or had one with (the door opened) that ended less than 24 hours ago, even if they are offline now (they are in your `letter_to`). It arrives `LETTER_DELAY` later (default 6 hours). One waiting letter per person (`CONFLICT`). Otherwise `FORBIDDEN`: no open or recent chat, a guest on either side, a block between you (a block also ends the 24 hours), or they stepped away from an open chat for a moment |
| `block` / `unblock` | `user_id` | Works both ways. The other person is not told |
| `hidden` | `hidden` (bool) | The tab is hidden (true) or back (false). Send it on every connect. `hidden: false` is answered at once with `{"type": "awake"}`: a page coming back into view that gets no `awake` within 5 seconds treats the socket as dead (it can die without closing while a phone sleeps), closes it and reconnects. While hidden, the server writes to this socket at most once a second, so frames wait and arrive together; coming back sends what waited at once. Nobody is reading a hidden tab, and it would otherwise cost one write per write window |

If a message has a masked word, the server refuses it once with
`RECONSIDER`. This gives the sender a chance to change it. If they send it
again with `confirm: true`, the server delivers it with the word masked.
The server still refuses blocked words outright.

### Knocking (private chat)
1. Your first message to someone is a **knock**. It must be text. A knock
   follows their `knocks_from` setting (`FORBIDDEN`). Each person can start
   at most `KNOCK_RATE_LIMIT` chats per `KNOCK_RATE_WINDOW` (default 6 per
   10 minutes, then `RATE_LIMITED`).
2. Until they reply, you cannot send a second message (`FORBIDDEN`).
3. When they reply, both sides receive `door` with the other's Card. If
   they `decline` instead, both receive `door_closed`. Then the knocker
   cannot knock on them again until one of them leaves and does not come
   back within `REJOIN_GRACE` (`FORBIDDEN`).
4. **Reveal ladder:** first the face, then talk, then photos. Either side
   can send `closer`. When both have sent it, both receive `closer` with
   `close` and the other's `photo_url`. After that, photos can be sent in
   the chat. Before that, an image in the chat is `FORBIDDEN`.
5. **A short absence does not end a chat.** When someone's connection
   closes (a reload, a phone changing networks), everyone gets their
   `presence` `leave` at once. But their chats, waiting knocks, declines
   and repeat-spam count wait for them for `REJOIN_GRACE` (default 45
   seconds):
   - If they come back in time, their `hello` has the same `doors`, and
     both sides carry on.
   - While they are away, anything you send them in the chat (a message,
     `closer`, `tomorrow`, a letter) is refused with `FORBIDDEN` "they
     stepped away for a moment". Nothing is held for later.
   - If they do not come back in time, each person they were talking to
     gets `door_closed` with `reason: "left"`, and the chat has ended.

   You get `NOT_FOUND` when you message someone who is offline with no
   chat waiting, or someone on either side of a block. Blocking ends the
   chat at once: the blocked person gets `door_closed` (`left`), then a
   `leave`, the same as if the blocker had gone.
6. **A letter after the chat.** When an open chat between two members
   ends because one did not come back, each may still write the other
   one `letter` for 24 hours, even while the other is offline. The
   server keeps only the two ids, the other's name and the end time, in
   memory: a restart forgets them, like the chats themselves. The person
   still online gets `letter_until` on `door_closed`; both find the other
   in `hello.letter_to` until the 24 hours are up. A block ends it. Each
   person keeps at most 50 of these (the oldest go first).

### Busy hours
Early in every hour (UTC) the server counts the people in each city and
country room and adds the count to a running average for that place and
hour of the day, saved in the database (`place_hours`), so it survives a
restart. A place whose room has closed counts as zero for that hour. A
restart within the hour does not count it twice. Once every hour of a
place's day has at least 7 samples (a week), `hello.busy` shows its
busiest 4 hours (the highest sum of averages; the earliest start wins a
tie). A place that was always empty, or has less data, shows nothing:
the numbers are never made up. Windows are worked out once an hour, so
a hello reads them from memory.

---

## 4. Safety

### Automatic filtering (internal/filter)
Every message, card and letter goes through the word filter:

| Rule | Effect |
|---|---|
| Moderators' words (`banned_words`) | `mask` replaces the word with stars and asks the sender to confirm. `block` refuses the message |
| Built-in slurs | Refuse the message |
| Built-in insults (bitch, slut, ...) | Replaced with a silly word ("biscuit", "sweet pea"), with the same upper or lower case. No confirmation is asked |
| Other apps' names (Instagram, Snapchat, Discord, Telegram, WhatsApp, ...) | Replaced with `[hidden]`. This includes look-alike spellings (`sn@p`, `1nsta`, `s n a p`). Allowed only in a private chat where both people chose to get closer |
| Phone numbers (9 digits or more, also spaced out, with `+` or brackets, or written as words), UPI IDs (`name@okaxis`) and email addresses | Replaced with `[hidden]`, the same as app names |
| Links to other websites (`https://`, `www.`, `pics.com`, `t.me/x`, `pics dot com`) | Refuse the message everywhere, also in close chats, with the warning "links to other websites are not allowed on Drift". The third link within 10 minutes mutes the sender for 10 minutes (`muted` notice). A card with a link is refused too |

If a moderator adds a rule for a word, it replaces the built-in rule.

### Repeat spam
Sending the same line (ignoring case, punctuation and numbers) to the same
room or person more than 3 times within 2 minutes counts as spam. A line
of 16 letters or more counts as a copy of any of the sender's lines in
those 2 minutes, so rotating a few pitches does not get past. A shorter
line ("lol") counts only when it is said again in a row. The server does not send it. The sender gets a `muted` notice and is
muted for 10 minutes. The server saves the mute, so reconnecting does not
remove it. The count of repeats also survives a reconnect within
`REJOIN_GRACE`.

### POST /reports → 204
```json
{ "target_type": "message", "target_id": 123, "reason": "harassment", "note": "optional" }
```
`target_type`: message, media, user. `reason`: spam, harassment, nudity,
violence, hate, underage, scam, other.

You can only report what you could see:

- a private message: only from inside that conversation;
- an image: only if it was posted in a room, sent in one of your private
  chats, or is the profile photo of someone you both chose to get closer to.

Every image a client sees names its id: `media_id` in a chat or dm image,
`photo_id` on a closer card. The id alone opens nothing; only the ticket in
the URL does.

Otherwise the server returns `404`, the same answer as for a message that
does not exist, so nobody can learn that a private message exists. The
server keeps a copy (snapshot) of the evidence with the report.

When a message or image has 3 open reports (you can change this number)
from trusted people, the server hides it until a moderator reviews it. A
trusted person is a member, or a guest whose account is at least 30 minutes
old. This stops a few new guests from hiding anything they like. Reports
from new guests still go to the moderators. It is not deleted. If the
moderator removes it, it stays removed. If the moderator dismisses every
report, it comes back. Staff content is never hidden automatically. When a
moderator acts on a target, everyone online who reported it gets a
`report_actioned` notice.

---

### The same pitch to many people

A long message (16+ letters of shape, numbers aside) sent in private to 5
different people within 30 minutes costs karma (`pitch_spread`, -10, at
most 3 a day), which staff see on the trust score. To 10 different
people it mutes the sender for spam, like repeats. Short greetings never
count, and repeats inside one chat are counted by the repeat rule
instead (internal/chat/pitch.go).

## 5. Moderation (moderator or admin)

| Method and path | Body | Effect |
|---|---|---|
| GET /admin/reports?status=open | | Report list, oldest first |
| POST /admin/reports/{id}/dismiss | | |
| POST /admin/messages/{id}/remove | | Hidden everywhere, right away. Its image stops opening by ticket too |
| POST /admin/media/{id}/remove | | Files deleted, the image's hash banned forever |
| GET /admin/users/{id}/messages | | Their recent messages |
| POST /admin/users/{id}/kick | | Disconnect them now |
| POST /admin/users/{id}/mute | `{"minutes": 30}` | `minutes` (1 to 525600) is required |
| POST /admin/users/{id}/unmute | | Ends a mute now, also for someone online. Written to the audit log |
| POST /admin/users/{id}/ban | `{"minutes": 1440, "ip": true, "reason": "..."}` | Send `minutes` (1 to 525600) or `"permanent": true`, never both and never neither: an empty body is `400`. IP bans last at most 7 days |
| POST /admin/users/{id}/unban | | |
| PUT /admin/users/{id}/role | `{"role": "moderator"}` | **Admin only**. Works on members only |
| GET /admin/words | | Banned words |
| POST /admin/words | `{"word": "...", "action": "mask"}` | `mask` or `block`. Phrases can only use block. Works at once |
| DELETE /admin/words/{id} | | |
| GET /admin/audit | | Every moderation action, newest first. `actor_name` is the staff member's name |

Nobody can act on themselves, or on someone with the same or a higher role.
This includes removing their messages and images. `GET /admin/reports`
lists open reports oldest first, and closed reports newest first.

---

## 6. Control panel

| Method and path | Who | Returns |
|---|---|---|
| GET /admin/overview | moderator, admin | Live counts (online, guests, members, staff, open chats, knocks waiting, by country and top tags), sign-ups for 24h and 7 days, messages per hour for 24h, open reports, report reasons for 7 days, bans, mutes, device bans |
| GET /admin/mutes | moderator, admin | Everyone muted now: `[{"user_id": 7, "until": "..."}]`. Only staff see mutes; Cards never show them |
| GET /admin/karma?ids=1,2,3 | moderator, admin | Trust scores for up to 200 users: `[{"user_id", "points", "band": "low"\|"normal"\|"trusted", "reasons": [{"event", "why", "count", "points"}]}]`, reasons largest first. A score is the last 30 days' karma events, each capped per day, worth what `internal/karma` Rules say now |
| GET /admin/evasion | moderator, admin | Possible ban evasion: accounts seen in the last 7 days, not banned, on a device an account with a running ban used. `[{"user_id", "name", "last_seen", "banned_user_id", "banned_name", "signal": "id"\|"print"}]`, newest first, at most 200. `id` is the same browser (strong); `print` a similar device (weak: two people with the same phone model can match). Strong matches are banned on arrival and never listed here; this is the weak ones, a hint for a moderator, never acted on by itself |
| GET /admin/staff | admin | Every moderator and admin, with email |
| POST /admin/staff | admin | Creates a staff account. Body: the member sign-up fields plus `"role": "moderator"` or `"admin"`. Written to the audit log |
| GET /admin/rooms | admin | Open rooms: `[{"id": 1, "slug": "main", "name": "Main Room", "people": 12}]`. `people` is how many are in it now |
| POST /admin/rooms | admin | `{"name": "Night owls"}` opens a room for everyone at once. A name is 2 to 32 letters, numbers, spaces or & ' -. Two names that differ only in case or punctuation are the same room (409). Opening the name of a closed room brings that room back. At most 30 open rooms. Written to the audit log |
| PATCH /admin/rooms/{id} | admin | `{"name": "..."}` renames it, same rules. Written to the audit log |
| DELETE /admin/rooms/{id} | admin | Closes it; the people in it move to the main room. The main room cannot be closed (403). Written to the audit log |
| GET /admin/switches | moderator, admin | `[{"name": "signups"\|"guests"\|"photos", "off": false, "changed_by": "name", "changed_at": "..."}]` |
| PUT /admin/switches/{name} | moderator, admin | `{"off": true}` pauses that way in at once, no restart; `false` turns it back on. Saved, so a restart keeps it. Written to the audit log. Paused: `signups` stops new accounts and guests saving their card; `guests` stops new guest cards; `photos` stops photo and voice uploads. The refused request gets `503` with a plain "paused for a short while" (no reason) |
| POST /admin/users/{id}/two-step/reset | admin | Removes that person's two-step secret (lost phone) and signs them out. Written to the audit log |

### Page errors (internal/clienterrors)

`POST /client-errors` with `{"message": "...", "source": "/file.js line:col"}`
answers `204`. No login. 20 reports per network in 10 minutes. The server
keeps one line of each, at most 160 characters, counted by kind in memory
(at most 300 kinds; more count as "other"). It drops query strings and
any source that is not this site (browser extensions). `GET /admin/overview`
lists the 10 most reported as `page_errors` (`[{message, source, count,
last}]`). The page sends each kind once per page load, five at most, and
skips failed loads and refused requests.

### Tap counts (internal/uievents)

`POST /events` with `{"events": {"rooms_open": 2}}` answers `204`. No
login. 30 reports per network in 10 minutes. Only names on the server's
list count (`uievents.Names`, the same as `web/core/events.js`); each
name counts at most 50 per report. Counts are kept per hour for 24 hours,
in memory, with nothing about who sent them. `GET /admin/overview` has
them as `taps_24h` (`{"name": count}`). The page sends once a minute and
when the tab is hidden or closed.

### Metrics for alerts

Besides the capacity numbers, `/metrics` (on `METRICS_ADDR` only) has
`drift_signup_surge_bits` (above 0 is a sign-up surge),
`drift_open_reports` and `drift_memory_bytes`. `deploy/watch.sh` alerts on
them.

### Two-step sign-in for staff (internal/twostep)

Staff sign in with a password and a 6-digit code from an authenticator app
(RFC 6238: 30-second codes, SHA-1, one step of clock drift allowed). With
`STAFF_TWO_STEP=true` (the default), every moderator and admin route
answers `403` with `"code": "two_step_needed"` until the person turns it
on. Only these routes let staff in before that:

| Method and path | Returns |
|---|---|
| GET /staff/two-step | `{"on": false}` |
| POST /staff/two-step/start | `{"secret": "BASE32", "link": "otpauth://totp/Drift:email?..."}`. A new secret each time, until it is on (409 after) |
| POST /staff/two-step/on | `{"code": "123456"}` turns it on, then signs out every session, so the next sign-in uses the code. `204` |

The secret is kept in the `staff_two_step` table, not in `users`.

Staff cannot sign themselves up: `/auth/register` always creates a normal
member. To remove someone from staff, set their role to `user` with
`PUT /admin/users/{id}/role`.

### Capacity monitoring (internal/capacity)

`CAPACITY_USERS` is the largest number of people the server held in a test
for 5 minutes, with under 1% of requests failing. Run the test like this:

    go run ./cmd/loadtest -url http://localhost:8080 -soak   # server with BEHIND_PROXY=true

A request is a connection attempt or a room line (message). A request fails
when:

- the server refuses a proper connection from Drift's own page. A refused
  connection from another website, or a plain request that is not a
  WebSocket, is the caller's fault and does not count;
- the server drops a listener because it is too slow to keep up;
- a line is lost or takes over 5 s.

The server also counts these things itself: failed upgrades, slow-consumer
drops, and lines the database writer dropped. Every 10 s it compares these
counts, and the number of people in the room, with the limit:

| Level | When | Log |
|---|---|---|
| ok | under 80% of capacity and under 0.5% failing over the last minute | `capacity back to normal` (Info) |
| warning | 80% of capacity or more, or 0.5% failing | `capacity warning` (Warn) |
| critical | at capacity, or 1% failing | `capacity critical` (Error) |

The failure rate raises the level only when the last minute had at least
200 requests. In a quiet room one failure is not a real problem.

The server logs only when the level changes. `/admin/overview` includes the
same data as `capacity` (online, peak, capacity, utilization, failure_rate,
level). The control panel shows it as the Capacity tile. If `METRICS_ADDR`
is set (loopback only), the server also serves Prometheus metrics at
`/metrics`: `drift_online`, `drift_online_peak`, `drift_capacity`,
`drift_utilization`, `drift_failure_ratio`, `drift_capacity_level` (0 ok, 1
warning, 2 critical), `drift_requests_total`, `drift_failures_total`. Set an
alert on `drift_capacity_level >= 1`.

---

## 7. Public pages (internal/site)

The server builds these pages as HTML, for people and for search engines.
It never makes a new page for each search query.

| Route | What |
|---|---|
| `/chat-with-strangers`, `/anonymous-chat`, `/talk-to-strangers`, `/random-chat` | Landing pages with real content for those searches. Each has a title, description, canonical link, link-preview tags and schema.org data |
| `/terms`, `/privacy` | Terms of use and privacy policy. `SITE_OPERATOR`, `SITE_CONTACT`, `SITE_JURISDICTION` fill in who runs Drift (if empty, the page shows "[to be added]") |
| `/robots.txt` | Allows the pages. Keeps search engine crawlers away from `/auth/`, `/media/`, `/avatar/`, `/admin`, `/me`, `/ws` |
| `/sitemap.xml` | Home, every page above, and `/faces`, as full URLs from `PUBLIC_URL`. Without `PUBLIC_URL` there is no sitemap (`404`), and `robots.txt` does not name one |

The server never uses the request's `Host` header in a page: anyone can
send any host. With `PUBLIC_URL` set, canonical links are full URLs. Without
it, they are just the path (`/terms`).

### Security headers
Every response has these headers:

| Header | Value |
|---|---|
| `Content-Security-Policy` | `default-src 'self'`; images also from `blob:`, `data:` and the GIF hosts (`*.giphy.com`, `*.tenor.com`); `font-src 'self'`; `connect-src 'self'` plus the `wss://` address of `PUBLIC_URL`; `frame-ancestors 'none'`; `object-src 'none'`; `base-uri 'none'`; `form-action 'self'` |
| `X-Frame-Options` | `DENY` |
| `Referrer-Policy` | `same-origin` |
| `X-Content-Type-Options` | `nosniff` |

No inline script or style attribute is allowed. The schema.org blocks
(`<script type="application/ld+json">`) are data, not code, so the policy
does not block them.

## 8. The app files (internal/static)

The server sends the files in `web/` from memory, with an ETag. It
reads a file again when the file changes on disk.

Text files are packed smaller before they are sent. The server packs each
file once, in two ways: Brotli and gzip. Each browser gets the smallest one
it can read (Brotli for all modern browsers). Each way has its own ETag, so
a cache never mixes them up. Files up to 128 KB use Brotli's best setting;
bigger files use a faster one, so the first request for them is not slow.
Faces and the pages in `internal/site` are made while someone waits, so
they use gzip only.

`BUNDLE_WEB` decides how the app's JavaScript is sent. It is on by
default when `PUBLIC_URL` is set.

| Mode | `/app.js` | `/` (index.html) |
|---|---|---|
| Off | `web/app.js` as written. The browser then loads each module it imports | As written, with its `modulepreload` links |
| On | One small file: `app.js` and every module it imports, made at startup. It is also sent as `/app.<hash>.js` (see below). `/app.js.map` maps it back to the source files | The same page with the `modulepreload` links taken out, loading `/app.<hash>.js` |

When bundling is on:

- If the code has an error, the server does not start.
- The server checks the files at most once a second. If one changed, it
  builds the file again. If the new build fails, it keeps sending the last
  good one and logs the error.
- `web/pow-worker.js` and `web/faces.js` are not in the bundle. They are
  sent as written.
- The bundle's name holds a hash of its contents, like
  `/app.3fcc0d6b60.js`. The name changes only when the contents change, so
  browsers keep it for a year and do not ask again. `index.html` is always
  checked with the server, so after a change the browser sees the new name.
- `index.html` must have exactly one
  `<script src="/app.js" type="module"></script>` tag. If it does not, the
  build fails, so the page can never point at the wrong file.
- The server also keeps the build before the newest one. A page that got
  the old `index.html` just before a rebuild can still load its bundle.
  Older builds return 404. A restart forgets old builds, but the same code
  gives the same name, so a restart without code changes breaks nothing.
- `/app.js` still works for pages opened before this change. It is
  checked with the server on every load.
- The source map for `/app.<hash>.js` is `/app.<hash>.js.map`.
