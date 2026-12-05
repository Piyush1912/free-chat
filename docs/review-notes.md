# Review notes (2026-12-04, deeper review 2026-12-05)

A review of what Drift does today. Every item below was checked against
the code, or seen in the running app; nothing here is a guess. Each says
what is wrong, why it matters, and the fix.

## Fixed (2026-12-05)

1. **Repeated blocks lowered karma each time.** A block now counts only
   when it is new, and karma counts the people who blocked someone, not
   their blocks: one person blocking ten times counts once. Each karma
   event now keeps who caused it (`actor_id`, database version 6).
   While testing this, a second bug turned up and is fixed: on shutdown
   the karma queue was written in one statement with more values than
   SQLite allows, so the last events were lost.

2. **ffmpeg guessed the voice note's format.** It is now told the format
   the upload check found (`-f matroska` or `-f mov`) and may open only
   files (`-protocol_whitelist file`).

3. **The phone composer was cramped.** On a phone the microphone now
   takes Send's place until there is something to send, as in WhatsApp,
   and the room hint is now "Message the room", which fits even on a
   375 px phone. Text put in the box by the app (a restored draft, a
   suggested opener, "Edit" after a refused message) counts as typing, so
   Send shows for it too. Checked on screen at 375 px.

4. **Gender was shown by colour alone.** A people card now always starts
   its second line with gender in words ("Woman · Loves long walks..."),
   unless the person hides it.

5. **The privacy page was behind.** The date is updated, and "How long we
   keep it" now lists device signals and the karma record.
   **Still open:** "[to be added]" stands for the operator's name until
   the company name is chosen (`SITE_OPERATOR`). This blocks launch.

## Fix (deeper review)

8. **A stranger can take the name of someone whose connection dropped**
   (`internal/chat/online.go:36`). Sign-up refuses a name only while its
   owner is connected. For the 45 seconds after a connection drops (a
   reload, a phone changing networks) the name is free. Anyone who signs
   up with it ends the owner's session (they come back to "pick a new
   name"), and appears with the same name and the same face, because
   faces come from the name. The owner's chats end when the 45 seconds
   are up. Seen in a test: while asha was away, a new guest named asha
   was accepted, and asha's own reconnect was refused (401). Fix: hold a
   name for the grace period after its owner leaves, as their chats are.

9. **A similar phone on the same network can be banned for good,
   automatically** (`internal/moderation/service.go:458`,
   `internal/device/device.go:145`). The automatic ban on a "similar
   device" match (same screen, time zone, languages, cores and platform,
   from the same IP address) copies the old ban's end, which can be
   forever. Phones of the same model in one city share those traits, and
   mobile carriers and campus Wi-Fi put many people behind one address.
   So an innocent person can be banned for good with no human ever
   looking, and their own browser then joins the banned list. Bans by
   network are capped at 7 days for exactly this reason (the privacy page
   says so). Fix: a ban from a similar-device match lasts at most 7 days,
   like a network ban, and shows in the desk's evasion box so a moderator
   can make it longer; only the same browser copies the full ban.

10. **Letters from a banned person still arrive**
    (`internal/letters/letters.go:68`). A letter arrives 6 hours after it
    is written, and banning the writer does not stop it. Someone banned
    for harassing a person can still reach them hours later. Fix: delete
    the writer's undelivered letters when they are banned.

11. **The repeat rule skips anything without words**
    (`internal/chat/safety.go:214`). Photos, GIFs, voice notes, and lines
    of only emoji, numbers or punctuation have no "shape", so they never
    count as repeats. One uploaded picture (an advert, or something nasty)
    can be posted to the room 30 times a minute without a mute, and so
    can a line of three fire emoji. Seen in a test: three fire emoji,
    "1234567" and "!!!" all have an empty shape. Fix: when a message has no words, compare its exact
    text and its picture instead, with the short-line rule (only copies
    in a row count).

12. **The privacy page leaves out past chats kept on the device**
    (`internal/site/legal.go:129`). It says the browser keeps "your
    session and a few settings". In fact Drift keeps up to 30 past private
    chats there (100 messages each, for 7 days), with notes, letters and
    the block list, until Leave is pressed. Fix: say so, and say that
    Leave wipes them.

## Improve

6. **"Enter the room" is below the fold** on the desktop enter screen,
   after the optional fields. Fold tags, location and about under "More
   about you (optional)", so the button is in view on the screen where
   people decide to join.

7. **Undo after the panic exit brings back only the block**, not the
   chat. Keep the chat for the few seconds the Undo is shown, so a mis-tap
   costs nothing.

13. **Karma can be farmed, or turned on someone, with extra accounts.**
    Nothing acts on karma yet, so this matters once something does. With
    today's placeholder numbers: idling two hours a day reaches "trusted"
    in 5 days from time online alone; a person with a second account can
    reach it in about a day (knocks answered, long chats and getting
    closer, all with their own second account); and seven brand-new
    accounts blocking someone push them to "low" in a day. Fix, when the
    rules are set: record the other person for knock answered, long chat
    and got closer, and count each person once, as blocks now are; give
    time online far fewer points than what other people do for you; and
    let blocks from brand-new guests count less, as auto-hide already does
    for reports (it ignores guests younger than 30 minutes).

## Checked and fine

- The new `/admin/karma` endpoint is staff-only, and its ids are checked.
  Scores appear nowhere else.
- Every new query uses placeholders; the desk builds the karma tag as
  text, so nothing from the server can run as script.
- Text contrast passes everywhere (the dimmest text is 7.5:1 on the page).
- Every karma event was seen working live with bots; a guest and a member
  doing the same thing get the same score.
- Every staff page and action needs a moderator or admin, nobody can act
  on someone of their own rank or above, and a role change reaches a live
  connection at once.
- Sign-in: an unknown email takes as long as a wrong password, logins are
  limited by address and by email, and tokens must be signed and unexpired.
- One report per person per item (the database enforces it), and a report
  that is already closed cannot be dismissed again.
- The sign-in token in the socket's address never reaches a log (the
  server logs no requests), and the profiler and metrics may only listen
  on the machine itself.
- GIFs are fetched only from the library's own hosts (redirects too),
  with a size cap and a timeout.
- Photos are measured before they are decoded, and animations have frame
  and pixel caps, so a small file cannot blow up memory.
- The vendor file route cannot leave its folder.
- The shared sender drops a socket that falls 256 lines behind, so one
  slow reader cannot hold memory.
- The browser app builds every screen from text nodes: nothing the server
  sends becomes HTML.
- Database upgrades run in one transaction, so a failed one changes
  nothing.
