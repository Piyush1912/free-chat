// Drift: what each server frame does to the client (SPEC.md lists them).
// Handlers change state, then ask the panes that show it to catch up;
// chat phases and the reveal ladder move only through their tables.

import { refreshDeskPeople } from '../desk/desk.js';
import { cardFromCompact } from '../core/cards.js';
import { toast } from '../core/dom.js';
import { spentKey } from '../core/keys.js';
import { nextState, refuse } from '../core/machine.js';
import { forgetMentionNames, isAtMe } from '../ui/mentions.js';
import { rememberProfile } from './profile.js';
import { renderSignedIn } from '../core/redraw.js';
import { endSession } from './session.js';
import { markSpent, redrawOnce } from '../media/shots.js';
import { notify } from '../ui/sounds.js';
import { FEED_KEEP, LADDER, conn, screen, state } from '../core/state.js';
import { readJSON } from '../core/store.js';
import { clock } from '../core/time.js';
import { t } from '../core/words.js';
import { redrawChatsSoon, showNewMessage } from '../room/chats.js';
import { greetPromised } from '../room/closeness.js';
import {
  addMarker, convo, hasDoor, keepMessage, ladderOf, moveChat, revealedPhoto, saveArchive, saveArchiveSoon, syncChat,
} from '../room/convos.js';
import { addFeed, redrawFeed } from '../room/feed.js';
import { renderKnockTray } from '../room/knocks.js';
import { isRoomVisible, isViewing, refreshCounts, renderMobileTabs } from '../room/layout.js';
import { keepLetter } from '../room/letters.js';
import { markPeopleStale, refreshPerson } from '../room/people.js';
import { openReconsider } from '../room/reconsider.js';
import { enterRooms, followRooms, forgetLine, keepHistory, keepLine } from '../room/rooms.js';

// GOOD_NOTICES are the notices that bring good news, shown calmly; every
// other notice is a warning.
const GOOD_NOTICES = new Set(['report_actioned', 'unmuted']);

// endLeftChat ends a chat because they left, and reports whether its phase
// changed.
function endLeftChat(peerId, c) {
  c.away = false;
  const moved = moveChat(peerId, c, 'left') === 'moved';
  // A chat never started leaves nothing worth keeping once they go.
  if (!c.msgs.length && state.active !== peerId) state.convos.delete(peerId);
  return moved;
}

// cardsById keys a list of Cards by id.
const cardsById = (cards) => new Map(cards.map((c) => [c.id, c]));

const HANDLERS = {
  // people arrives just before hello: everyone online, as short cards
  // (web/core/cards.js), the same list for every newcomer. hello uses it.
  people(f) {
    state.online = cardsById(f.people.map(cardFromCompact));
  },

  hello(f) {
    if (!conn.send('hello')) return;
    state.me = f.you;
    state.pace = f.pace || null;
    state.spent = new Set(readJSON(spentKey(f.you.id)) || []);
    rememberProfile(f.you);
    // The people list came just before (the people frame); older servers
    // put it in hello itself, as people or online.
    if (f.people || f.online) state.online = cardsById(f.people ? f.people.map(cardFromCompact) : f.online);
    state.online.delete(f.you.id);
    forgetMentionNames();
    markPeopleStale();
    // The server is the source of truth for private chats: doors survive a
    // quick reconnect but close when either side really disconnects. A
    // door with someone away carries their card, since they are not online.
    const doors = new Map((f.doors || []).map((d) => [d.with, d]));
    const cardOf = (id) => state.online.get(id) || doors.get(id)?.card;
    for (const id of doors.keys()) if (cardOf(id)) convo(id);
    for (const [id, c] of state.convos) syncChat(id, c, cardOf(id), doors.get(id));
    for (const card of state.online.values()) greetPromised(card);
    enterRooms(f);
    if (screen.is('room')) renderSignedIn();
    // The desk is not redrawn on hello: only its people list and the count
    // in its top bar follow the room.
    else refreshCounts();
    refreshDeskPeople();
  },

  rooms(f) {
    followRooms(f.rooms);
  },

  history(f) {
    // History arrives newest first; one rebuild and one scroll for all of it.
    const lines = f.messages.toReversed().slice(-FEED_KEEP);
    if (!keepHistory(f.room_id, lines)) return; // a room not on screen
    state.feed = lines;
    redrawFeed();
  },

  chat(f) {
    const atMe = isAtMe(f);
    if (f.room_id !== state.roomId) {
      keepLine(f);
      if (atMe && f.sender_id !== state.me?.id) {
        notify('mention');
        toast(t('mentioned', { name: f.name }), false, 'mention');
      }
      return;
    }
    addFeed(f, atMe);
    if (f.sender_id === state.me?.id) return;
    if (!atMe) {
      notify('room');
      return;
    }
    notify('mention');
    if (!isRoomVisible()) {
      state.mentions++;
      toast(t('mentioned', { name: f.name }), false, 'mention');
      renderMobileTabs();
    }
  },

  presence(f) {
    if (Array.isArray(f.user)) f = { ...f, user: cardFromCompact(f.user) };
    forgetMentionNames();
    if (f.user_id === state.me?.id) {
      if (f.user) state.me = { ...state.me, ...f.user, photo_url: f.user.has_photo ? state.me.photo_url : undefined };
      return;
    }
    const c = state.convos.get(f.user_id);
    let moved = false;
    if (f.event === 'leave') {
      state.online.delete(f.user_id);
      if (c && hasDoor(c)) {
        // The server keeps the chat a short while in case they reload or
        // their connection drops; door_closed 'left' ends it if they do not
        // come back.
        c.away = true;
        toast(`${c.peer.name} stepped away. Your chat stays open in case they come back.`, false, `away-${f.user_id}`);
      } else if (c) {
        moved = endLeftChat(f.user_id, c);
      }
    } else {
      state.online.set(f.user_id, f.user);
      if (f.event === 'join') greetPromised(f.user);
      if (c) {
        c.away = false;
        // A hidden gender stays known to someone you are talking to.
        const known = c.phase === 'open' ? c.peer.gender : undefined;
        c.peer = { ...f.user, gender: f.user.gender || known, ...revealedPhoto(c.peer, f.user.has_photo) };
        // The door closed when they left; a new knock starts over.
        if (c.phase === 'gone' && moveChat(f.user_id, c, 'returned') === 'moved') {
          c.msgs = [];
          c.ladder = 'face';
          Object.assign(c.peer, revealedPhoto(c.peer, false));
          moved = true;
        }
      }
    }
    refreshCounts();
    refreshPerson(f.user_id);
    refreshDeskPeople();
    // A kept chat with them offers Knock again only while they are here.
    if (moved || (!c && state.archive.has(f.user_id))) redrawChatsSoon();
    renderKnockTray();
  },

  dm(f) {
    const mine = f.from === state.me.id;
    const peerId = mine ? f.to : f.from;
    // A line they sent just before I blocked them can still arrive; it
    // must not open a new chat with someone blocked.
    if (state.blocked.some((p) => p.id === peerId)) return;
    const c = convo(peerId);
    const move = moveChat(peerId, c, f.knock ? (mine ? 'knockSent' : 'knockIn') : 'message');
    if (move === 'refused') return;
    if (f.knock) {
      c.ladder = 'face';
      c.knockSeen = false;
      c.msgs = []; // a knock opens a new conversation; the old one ended with its door
    }
    keepMessage(c, f);
    if (!mine) {
      const viewing = isViewing(peerId);
      notify(f.knock ? 'knock' : viewing ? 'tick' : 'dm');
      if (!viewing) c.unread++;
    }
    saveArchiveSoon();
    if (move === 'stayed') {
      showNewMessage(peerId, c, f);
      return;
    }
    refreshPerson(peerId); // Knock becomes Open chat on their card
    redrawChatsSoon();
  },

  door(f) {
    const c = convo(f.with.id);
    if (moveChat(f.with.id, c, 'opened') === 'refused') return;
    c.peer = f.with;
    c.ladder = 'face';
    addMarker(c, { door: true });
    notify('door');
    refreshPerson(f.with.id);
  },

  door_closed(f) {
    const c = state.convos.get(f.with);
    if (f.reason === 'left') {
      // They did not come back in time; the chat ends as a leave does.
      if (c && endLeftChat(f.with, c)) redrawChatsSoon();
      refreshPerson(f.with);
      renderKnockTray();
      return;
    }
    if (!c || moveChat(f.with, c, f.by_me ? 'decline' : 'declined') === 'refused') return;
    if (f.by_me) {
      state.convos.delete(f.with);
      if (state.active === f.with) state.active = null;
    }
    refreshPerson(f.with);
    redrawChatsSoon();
  },

  closer(f) {
    const c = state.convos.get(f.with);
    if (!c) return;
    const was = c.ladder;
    const next = nextState(LADDER, was, ladderOf(f));
    if (next == null) {
      refuse(`ladder ${f.with}`, was, ladderOf(f));
      return;
    }
    c.ladder = next;
    if (f.peer) {
      c.peer = { ...c.peer, ...f.peer };
      refreshPerson(f.with); // their photo now shows on the card
    }
    if (next === 'close' && was !== 'close') {
      addMarker(c, { ladder: 'close' });
      notify('door');
      return;
    }
    if (next === 'invited' && was !== 'invited') {
      notify('knock');
      if (!isViewing(f.with)) toast(t('closerAsked', { name: c.peer.name }), false, `closer-${f.with}`);
    }
    saveArchiveSoon();
    redrawChatsSoon();
  },

  tomorrow(f) {
    const c = state.convos.get(f.from);
    if (!c) return;
    addMarker(c, { tomorrow: 'them' });
    notify('dm');
    if (!isViewing(f.from)) toast(t('tomorrowTheirs', { name: c.peer.name }), false, `tomorrow-${f.from}`);
  },

  letter(f) {
    keepLetter(f);
    notify('dm');
    toast(t('letterIn', { name: f.name }), false, `letter-${f.id}`);
    redrawChatsSoon();
  },

  letter_sent(f) {
    toast(t('letterSent', { time: clock(f.deliver_at) }));
  },

  viewed(f) {
    if (f.by === state.me?.id) {
      markSpent(f.id); // opened in another tab
      return;
    }
    state.openedByThem.add(f.id);
    redrawOnce(f.id, true);
  },

  captured(f) {
    const name = state.convos.get(f.by)?.peer.name || state.online.get(f.by)?.name || 'Someone';
    notify('dm');
    toast(t('captured', { name }), true, `captured-${f.id}-${f.by}`);
  },

  removed(f) {
    const kept = (m) => m.id !== f.message_id;
    state.feed = state.feed.filter(kept);
    forgetLine(f.message_id);
    for (const c of state.convos.values()) c.msgs = c.msgs.filter(kept);
    // A message a moderator removed must not survive on the device either.
    // Most removals are room lines, which no kept chat holds.
    const holding = [...state.archive].filter(([, chat]) => !chat.msgs.every(kept));
    for (const [id, chat] of holding) state.archive.set(id, { ...chat, msgs: chat.msgs.filter(kept) });
    if (holding.length) saveArchive();
    // Redraw rather than delete the node: the next line may need its face
    // and name back if the removed one headed its group.
    if (screen.is('room')) redrawFeed();
    if (state.side === 'chats') redrawChatsSoon();
  },

  notice(f) {
    if (f.code === 'kicked' || f.code === 'banned') {
      endSession(f.text);
      return;
    }
    toast(f.code === 'report_actioned' ? t('reportThanks') : f.text, !GOOD_NOTICES.has(f.code));
  },

  error(f) {
    if (f.code === 'RECONSIDER') openReconsider(f.error);
    else toast(f.error, true);
  },
};

// handleFrame runs the handler for one frame; unknown types are ignored,
// so an older client keeps working next to a newer server.
export function handleFrame(frame) {
  HANDLERS[frame.type]?.(frame);
}
