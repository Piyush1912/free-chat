# Tonight: flows

Each flow is a diagram. Boxes are screens (their file name is in brackets).
Labels on arrows are what the person taps, or what happens by itself.
Every flow ends in a box that starts
with **Done** (success) or **Stopped** (failure), so you can read it in
plain text too.

The same flows, drawn with real screenshots, are in
[flows.html](flows.html). Tap counts and the walk-throughs are in the
[README](README.md#tap-counts).

## 1. First visit and the guest card

```mermaid
flowchart TD
  A[Landing page or link] --> B["Enter: guest card (enter)"]
  B -->|Type age, tap I am, tap Enter| C{Server checks}
  C -->|OK| D["Done: Tonight (tonight)"]
  C -->|Name taken 409| E["Stopped: name error, suggestion shown (states: enter-errors)"]
  C -->|Age under 18| F["Stopped: 'Drift is for adults' (states: enter-errors)"]
  C -->|VPN or proxy 403| G["Stopped: 'Turn off your VPN to use Drift'"]
  C -->|Too many sign-ups 429| H["Stopped: 'Too many new cards from this network. Try in 10 minutes'"]
  E -->|Edit name, tap Enter| C
  B -.->|Browser still solving the puzzle| I["Button reads 'Checking your browser...'"]
  I -.-> C
  B -->|Tap Sign in| J[Flow 2]
```

The name field starts with a suggested free name, so a tired person only
types an age and taps two buttons.

## 2. Member sign-up and sign-in

```mermaid
flowchart TD
  subgraph Sign in
    A["Enter (enter)"] -->|Tap Sign in| B["Sign in sheet (panels-account: sign-in)"]
    B -->|Type email and password, tap Sign in| C{Server}
    C -->|OK| D["Done: Tonight"]
    C -->|Wrong email or password| E["Stopped: field error (sign-in-error)"]
    C -->|8 tries in 10 min 429| F["Stopped: 'Too many tries. Wait 10 minutes'"]
    E -->|Fix, tap Sign in| C
  end
  subgraph Save my card: guest to member
    G["Me menu (me-menu)"] -->|Tap Save my card| H["Save my card (save-card)"]
    H -->|Type email and password, tap Save my card| I{Server}
    I -->|OK| J["Done: same card, now a member, chats still open"]
    I -->|Email already has an account| K["Stopped: 'This email has an account. Sign in instead'"]
    I -->|Password under 8| L["Stopped: field error"]
  end
```

Server work: today a guest cannot become a member and keep the card
(register makes a new account). See the README.

## 3. Browse Tonight and knock

```mermaid
flowchart TD
  A["Tonight (tonight)"] -->|Tap a face| B["Person card (person)"]
  A -->|Tap Knock| C["Write knock (knock: knock-write)"]
  B -->|Tap Knock| C
  C -->|Type, tap Send knock| D{Server}
  D -->|OK| E["Waiting (knock-waiting)"]
  D -->|6 knocks in 10 min| F["Stopped: 'Try again in 4 minutes', words kept (knock-limit)"]
  D -->|Their setting changed| G["Stopped: reason shown (knock-closed)"]
  D -->|They left| H["Stopped: 'noah left' (person-gone)"]
  E -->|They reply| I["Done: chat open (knock-answered)"]
  E -->|They pass| J["Stopped: 'Not this time' (knock-passed)"]
  E -->|They leave Drift| K["Stopped: chat ended (chat-ended)"]
  J -->|Tap Back to Tonight| A
```

A card whose setting turns you away shows the reason in place of Knock
("Takes knocks from members"), and those cards sort to the end, so nobody
writes a knock that bounces.

## 4. Being knocked on: answer or pass

```mermaid
flowchart TD
  A[Any screen] -->|A knock arrives| B["Toast: 'leo knocked' + See (knock-toast); Chats count goes up"]
  B -->|Tap See| C["Knock (knock-received)"]
  B -->|Ignore| D[Toast goes after 6 s; count stays on Chats]
  D -->|Tap Chats, tap the row| C
  C -->|Type, tap Send| E["Done: chat open (knock-answered)"]
  C -->|Tap Pass| F["Done: knock gone; leo sees 'not this time'"]
  C -->|Tap Block| G["Done: leo blocked, Undo toast for 10 s"]
  C -->|Do nothing| H[Knock waits until leo leaves]
```

## 5. Private chat and get closer

```mermaid
stateDiagram-v2
  [*] --> Knocking: first message sent
  Knocking --> Talk: they reply
  Knocking --> Passed: they tap Pass
  Talk --> AskedByMe: I tap Get closer
  Talk --> AskedByThem: they tap Get closer
  AskedByMe --> Close: they tap Get closer
  AskedByThem --> Close: I tap Get closer
  Talk --> Away: they lose connection
  AskedByMe --> Away
  AskedByThem --> Away
  Close --> Away
  Away --> Talk: back within 45 s (step kept)
  Away --> Ended: not back in 45 s
  Talk --> Ended: either taps Leave
  AskedByMe --> Ended
  AskedByThem --> Ended
  Close --> Ended
  Passed --> [*]
  Ended --> [*]
```

What the closer bar says in each state:

| State | Closer bar | Button |
| --- | --- | --- |
| Talk | Photos open when you both tap Get closer. | Get closer |
| Asked by me | Waiting for amara to get closer too. | none |
| Asked by them | amara wants to get closer. Yes opens photos and voice notes for you both. | Get closer (primary) |
| Close | Close. Photos and voice notes are open. | none; Share appears by the message box |
| Away | amara lost her connection. The chat waits 45 seconds. | message box locked |
| Ended | amara left. This chat has ended. | Write a letter (members) |

## 6. Send and open a view-once photo

```mermaid
flowchart TD
  A["Close chat (photo-sealed)"] -->|Tap Share| B["Share sheet (share-sheet)"]
  B -->|Tap Photo, pick from phone| C["Send photo (send-photo)"]
  C -->|Faces found| C2[Faces blurred, 'check nothing was missed']
  C -->|Tap Send photo| D{Server}
  D -->|OK| E["Done: sealed photo in chat, 'Sent'"]
  D -->|Too big or wrong type| F["Stopped: 'That photo could not be sent. Try a smaller one'"]
  D -->|They stepped away| G["Stopped: 'amara stepped away. Try when she is back'"]
  E -->|They tap the photo| H["Open, with the viewer's name over it (photo-open)"]
  H -->|Tap Close, or 10 s pass| I["Done: 'Opened' for both"]
  H -->|Screenshot likely| J["Sender sees a warning (photo-screenshot)"]
  B -->|Tap Voice note| K["Recording (voice-record)"]
  K -->|Tap Stop and send| L["Done: voice note, plays once"]
  K -->|Microphone blocked| M["Stopped: 'Allow the microphone in your browser settings'"]
```

## 7. Block and report

```mermaid
flowchart TD
  A["Chat (chat)"] -->|Tap Leave| B["Leave sheet (leave-sheet)"]
  B -->|Tap Leave and block| C["Done: chat closed, blocked, Undo 10 s (leave-done)"]
  B -->|Tap Just leave| D["Done: chat closed"]
  B -->|Tap Report| E["Report sheet (report)"]
  F["Person card (person)"] -->|Tap Block| G["Done: blocked, Undo toast (block-card)"]
  F -->|Tap Report| E
  E -->|Pick a reason, tap Send report| H{Server}
  H -->|OK| I["Done: 'Thank you', blocked if the switch was on (report-sent)"]
  H -->|Failed| J["Stopped: 'Not sent', choice kept, Try again (report-failed)"]
  J -->|Tap Try again| H
  C -->|Tap Undo| K[Unblocked. The chat stays closed.]
```

## 8. Leaving

```mermaid
flowchart TD
  A[Any screen] -->|Tap Me| B["Me menu (me-menu)"]
  B -->|Tap Leave Drift| C["Leave Drift? (leave-drift)"]
  C -->|Tap Leave Drift| D["Done: chats closed, token revoked, device forgets you (left)"]
  C -->|Tap Stay, or Close| B
  D -->|Tap Come back| E["Enter (enter)"]
  B -->|Member: Account, Delete my account| F["Delete, type your name (delete-account)"]
  F -->|Name typed, tap Delete my account| G["Done: account deleted"]
  F -->|Tap Keep my account| B
```

Leave never fails from the person's side: the device is cleared at once,
and the server token runs out within 24 hours even if the logout call
fails (as today).

## 9. Reconnect after a dropped connection

```mermaid
flowchart TD
  A[Connected] -->|Socket closes| B["Banner: 'No connection. Trying again...' (offline)"]
  B -->|Back by itself, with backoff| C{Within 45 s?}
  B -->|Tap Try now| C
  C -->|Yes| D["Done: same chats and knocks, from hello.doors"]
  C -->|No| E["Done: chats ended; Tonight reloads"]
  B -->|Server busy 503| F["Banner: 'Drift is busy. Trying again in a few seconds'"]
  F --> C
  B -->|Token revoked| G["Stopped: 'Someone took your name while you were away' to Enter"]
```

The other side sees flow 5's Away state while this happens.

## 10. Empty city

```mermaid
flowchart TD
  A[Tonight loads] --> B{People in my city}
  B -->|6 or more| C["Done: Tonight as normal (tonight)"]
  B -->|1 to 5| D["'Quiet in London right now' + them, then 'Also up in the United Kingdom' (tonight-empty)"]
  B -->|0| E["'Nobody in London right now' + the country list"]
  E --> F{People in the country}
  F -->|0| G["Everyone online, newest first, with 'Nobody near you yet'"]
  D -->|Tap Lounge| H["Lounge (lounge): the busiest of city, country, main"]
  E -->|Tap Lounge| H
```

No fake people, ever. The numbers are true counts. "Busiest 9 pm to 1 am"
shows only when the server has a real figure for that city.
