# Drift: UI state machines

Oct 16, 2026 · @Vedant

## Problem

The client (the app in the browser) tracked a private chat with a loose
`phase` string. Six handlers changed it directly. Nothing stopped a handler
from making a move the product never planned. This caused several problems:

- An incoming knock had only two ways out: reply or block. It came back
  after every reload, and its text was missing.
- An open chat came back empty after a reload. But its messages were saved
  on the device.
- Every message rebuilt the whole chats pane. So the door banner and its
  photo faded out and back in on each send.
- A knock was a four-second toast (a small pop-up message) at the bottom of
  the screen. It covered the room composer (the box where you type). It
  went away before most people read it.

## Constraints

- The server stays the source of truth for doors. The client only models
  what it shows. A `hello` after a reconnect can always bring it back in
  line with the server.
- No build step. We use plain ES modules and one small helper. No library.
- These safety rules hold in every state:
  - A knock is text only.
  - Photos wait until both people get closer.
  - Either person can block at any time.

## Design

Every piece of UI state that changes over time is a machine. A machine is a
table of `state -> event -> next state`. The helper is in `web/core/machine.js`.
The tables `SCREEN`, `CONN`, `CHAT` and `LADDER` are in `web/core/state.js`.

If a move is not in the table, the helper refuses it and reports it. So the
UI can never be in a state that nobody planned. On localhost, a refused
move also shows a toast. This makes the bugs that the simulator finds easy
to see.

### A private chat (one per person)

```mermaid
stateDiagram-v2
    [*] --> none
    none --> outgoing: I knock
    none --> incoming: they knock
    outgoing --> open: they reply / door opens
    incoming --> open: I reply / door opens
    incoming --> none: I decline
    outgoing --> declined: they decline
    declined --> incoming: they knock on me
    open --> open: message, marker, ladder step
    none --> gone: they leave
    outgoing --> gone: they leave
    incoming --> gone: they leave
    open --> gone: they leave
    declined --> gone: they leave
    gone --> none: they come back
    note right of gone: kept as a past chat on this device
    [*] --> past: kept from an earlier visit
```

`past` is a chat kept on this device from an earlier visit. It is in the
table, but it has no moves: it is read-only. If they are here, Knock again
starts a new live chat in `none`.

After a decline, the one who knocked cannot knock again (the server
refuses it). Only the one who declined can knock, which moves the chat to
`incoming`.

Blocking removes the chat in any state. After a reconnect, `hello` sends
the server's doors again as a `sync` event. `sync` is the one move allowed
from any state.

"They leave" means they left for good. A short absence is not a leave:

- When the other person's connection closes (a reload, a phone changing
  networks), the server keeps the chat for `REJOIN_GRACE` (45 seconds by
  default). A chat that is outgoing, incoming or open stays in its state.
  The other side sees them leave the people list, and a small note says
  they stepped away. It is marked `away` in the client.
- If they come back in time, nothing has changed: the knock still waits,
  and the ladder is where it was. Their `hello` rebuilds the chat as usual.
- While they are away, a message to them is refused with "they stepped
  away for a moment". Nothing is kept to send later, so the person who
  wrote it can see at once that it did not go.
- If they do not come back in time, the server sends `door_closed` with
  reason `left`. That is the "they leave" move above.

A chat with no door (none, declined, gone) ends at once on a leave, as
before. A decline and the count of repeated lines also wait for the person
to come back, so a reload does not undo a decline or reset the spam count.

| State | Composer | Main panel | List |
| --- | --- | --- | --- |
| none | "Write your knock" | Their card, knock help | Not listed |
| outgoing | Disabled | My knock, "wait for them" | "Knock sent" |
| incoming | "Reply to open the door" | Their knock, Decline, Block | Top of list, "Knocked" |
| open | Messages; media once close | Thread, ladder bar | By last message |
| declined | Replaced by the ended bar, no button | "{name} passed on this chat." | Faded |
| gone | Replaced by the ended bar | Thread, read only | Faded |
| past | Ended bar; Knock again while they are here | Thread, read only | Faded |

### The reveal ladder (inside open)

```mermaid
stateDiagram-v2
    [*] --> face
    face --> face: a frame with no flags
    face --> asked: I ask
    face --> invited: they ask
    face --> close: we both ask at once
    asked --> asked: the same again
    invited --> invited: the same again
    asked --> close: they ask too
    invited --> close: I ask too
    close --> close: the same again
```

The server sends two flags. The client turns them into a ladder state. It
refuses any move that would go back down the ladder.

An ask cannot be taken back: the server has no command for it. So while
the ladder is `asked`, the bar says "Waiting for {name}. Your ask stays
until they answer." Taking an ask back is a follow-up that needs a server
command.

### Knock notifications

A knock asks the person to decide something. So it is not a toast. It goes
to a tray under the top bar, on the right side, where the Chats tab is. It
stays until the person opens it or declines it, or until the knocker
leaves.

Several knocks stack on top of each other, newest first. The tray shows at
most three, plus a "+N more" line. The tray never covers either composer.

### Screen and connection

```mermaid
stateDiagram-v2
    [*] --> boot
    boot --> enter
    boot --> room
    boot --> desk: staff opens a #desk link
    enter --> enter: switch tabs, or an error
    enter --> room: card made / signed in
    enter --> desk: staff signs in on #desk
    room --> room: hello redraws it
    room --> enter: leave, kicked, session ended
    room --> elsewhere: another tab took over
    room --> desk: staff opens the panel
    desk --> desk: hello or a hash change
    desk --> room
    desk --> enter
    desk --> elsewhere: another tab took over
    elsewhere --> room: use here
    elsewhere --> enter: left in the other tab
    elsewhere --> desk: use here, on #desk
```

```mermaid
stateDiagram-v2
    [*] --> idle
    idle --> connecting
    idle --> closed: session ended
    connecting --> live: hello
    connecting --> retrying: socket closed
    live --> retrying: socket closed
    retrying --> reconnecting: backoff elapsed
    reconnecting --> live: hello
    reconnecting --> offline: socket closed again
    offline --> reconnecting: backoff elapsed, or Try now
    connecting --> closed: session ended
    live --> closed
    retrying --> closed
    reconnecting --> closed
    offline --> closed
    closed --> connecting: start again
    closed --> closed: ended again
```

A first drop is a blip: a "Reconnecting..." toast, and most of the time
the next try works. If that try fails too, the server or the network is
down. Then the page shows a calm bar under the top bar: "Offline. Trying
to reconnect...", with Try now. The bar stays until the socket is live
again, or the session ends. Tries keep going on their own, waiting 0.5 s,
then twice as long each time, up to 15 s.

### A view-once photo (one per message, recipient side)

The table is `ONCE` in `web/media/private-image.js`. docs/private-images.md has
the full design. `spent` is the last state; nothing leaves it.

The server decides. Once the server has answered an open with the photo,
the photo is spent on this side. This is true even if drawing the photo
fails.

```mermaid
stateDiagram-v2
    [*] --> sealed
    sealed --> opening: open
    opening --> open: shown
    opening --> spent: gone (410, removed)
    opening --> sealed: failed (no answer, nothing claimed)
    open --> spent: close
    open --> spent: expose (focus lost, tab hidden, PrintScreen, print)
    open --> spent: timeout (10 s)
```

The machine runs only while one tap opens the photo. A bubble is drawn
from the list of spent photos (`state.spent`), so a photo opened in
another tab is simply drawn as spent; it is not a move. (The table in the
code still lists `sealed -> spent`; nothing sends it, and it should go.)

The sender's bubble has two states: `sent` and `opened`. The server's
`viewed` event moves it from one to the other.

## Server changes

- `decline {user_id}`: the person who got the knock declines it. The server
  removes the door. Both sides get `door_closed {with, reason: "declined"}`.
- The door keeps its knock (id, text, time). `hello` sends it again. So
  after a reload, the person sees the same knock, not an empty panel.
- A person's doors wait `REJOIN_GRACE` after their last connection closes
  (see above). Each wait is one timer, stopped when they come back.
  `hello` marks a door whose other person is away with `away` and their
  card. When the wait ends, each person they were talking to gets
  `door_closed {with, reason: "left"}`.

## Rendering

Some moves stay inside one state, like a new message in an open chat. These
add one bubble and update one list row. Only a change of state redraws the
chat view. The door banner animates only once, when it first appears.

## Trade-off

A table for each machine takes more work than setting a string. But it
gives us one place to read every allowed move. And a refused move points to
the exact bug. A stranger-chat app with knocks, ladders, reconnects and
blocks needs this most.

## Testing

`cmd/simulate` connects scripted guests (bots). They chat in the room,
knock, reply, decline, get closer, leave and come back. Run it against a
local server while you use the app in a browser. You will see every state
from both sides.
