// Drift: private chats as data, with no DOM. Each chat's phase moves only
// through the CHAT table; messages and markers are kept with caps; ended
// chats are copied to this device so they can be read after a reload.

import { debounce } from '../core/dom.js';
import { chatsKey } from '../core/keys.js';
import { nextState, refuse } from '../core/machine.js';
import { redrawChatsSoon } from '../core/redraw.js';
import { CHAT, state } from '../core/state.js';
import { readJSON, writeJSON } from '../core/store.js';
import { isWithinDays } from '../core/time.js';

// A live chat keeps its latest LIVE_MESSAGES: every draw and closeness scan
// walks them all, and a long night must not slow the chat down. The kept
// archive holds fewer still (PAST_MESSAGES).
const LIVE_MESSAGES = 300;

// The server deletes messages and their photos after DATA_RETENTION (7 days
// by default), so older chats would only show broken pictures. The caps
// keep the store well under the browser's 5 MB localStorage quota.
const PAST_DAYS = 7;
const PAST_CHATS = 30;
const PAST_MESSAGES = 100;

// Saving serializes every kept chat, so it waits for a lull; pagehide and
// the tab going to the background flush it at once.
const SAVE_LULL_MS = 2000;

// moveChat applies event to a chat. It returns 'moved' when the phase
// changed, 'stayed' for a move within the phase (a new message), and
// 'refused' for a move the table does not allow, which is then ignored.
export function moveChat(peerId, c, event) {
  const next = nextState(CHAT, c.phase, event);
  if (next == null) {
    refuse(`chat ${peerId}`, c.phase, event);
    return 'refused';
  }
  const moved = next !== c.phase;
  c.phase = next;
  return moved ? 'moved' : 'stayed';
}

// convo is the live chat with peerId, created on first use.
export function convo(peerId) {
  let c = state.convos.get(peerId);
  if (!c) {
    c = { peer: state.online.get(peerId) || { id: peerId, name: '?' }, msgs: [], phase: 'none', unread: 0, ladder: 'face' };
    state.convos.set(peerId, c);
  }
  return c;
}

// isStarted: a knock went one way or the other, so the chat is listed.
// A chat opened but never knocked has no messages, even once they leave.
export const isStarted = (c) => c.phase !== 'none' && c.msgs.length > 0;

// hasDoor: the server holds a door for this chat, which outlives a short
// absence (a reload or a dropped connection).
export const hasDoor = (c) => c.phase === 'outgoing' || c.phase === 'incoming' || c.phase === 'open';

export const isEnded = (c) => c.phase === 'gone' || c.phase === 'past' || c.phase === 'declined';

// Chats mix messages with markers: the door opening, both getting closer,
// a promise to pick it up tomorrow. Markers have no sender.
export const isMessage = (m) => m?.from != null;

export const lastTs = (c) => c.msgs[c.msgs.length - 1]?.ts || 0;

// ladderOf is the reveal-ladder state carried by a door or closer frame.
export const ladderOf = (f) => (f.close ? 'close' : f.asked_by_me ? 'asked' : f.asked_by_them ? 'invited' : 'face');

// keepMessage adds m to c, dropping the oldest past the cap. c.msgs is
// chat state owned by the handlers, so it is changed in place.
export function keepMessage(c, m) {
  c.msgs.push(m);
  if (c.msgs.length > LIVE_MESSAGES) c.msgs.splice(0, c.msgs.length - LIVE_MESSAGES);
}

// Markers added during this visit that no chat has drawn yet. Kept apart
// from the marker itself so render state never reaches localStorage.
const undrawnMarkers = new WeakSet();

// addMarker puts a moment that is not a message into a live chat.
export function addMarker(c, fields) {
  const marker = { ...fields, ts: Date.now() / 1000 };
  undrawnMarkers.add(marker);
  keepMessage(c, marker);
  saveArchiveSoon();
  redrawChatsSoon();
}

// takeFreshMarker is true the first time a marker from this visit is
// drawn, so its reveal animation plays once.
export const takeFreshMarker = (m) => undrawnMarkers.delete(m);

// revealedPhoto is the photo part of a peer's card when shown, or a blank
// one. The photo and the id that reports it always travel together.
export const revealedPhoto = (peer, shown) => (shown
  ? { photo_url: peer?.photo_url, photo_id: peer?.photo_id }
  : { photo_url: undefined, photo_id: undefined });

// syncChat sets a chat to what hello says. It is the one move allowed from
// any phase: after a reconnect the server's doors are the truth. A reload
// keeps a waiting knock and an open chat's messages, kept on the device.
// card is theirs, from the online list or, while they are away, the door.
export function syncChat(peerId, c, card, d) {
  c.away = !!d?.away;
  if (!card) {
    c.phase = 'gone';
    return;
  }
  const ladder = d?.open ? ladderOf(d) : 'face';
  c.peer = {
    ...card, gender: card.gender || (d?.open ? c.peer.gender : undefined),
    ...revealedPhoto(d?.peer?.photo_url ? d.peer : c.peer, ladder === 'close' && card.has_photo),
  };
  c.ladder = ladder;
  if (!d) {
    // A declined knock has no door either; it stays declined until they leave.
    if (c.phase !== 'declined') {
      c.phase = 'none';
      c.msgs = [];
    }
  } else if (d.open) {
    c.phase = 'open';
    if (!c.msgs.length) c.msgs = [...(state.archive.get(peerId)?.msgs || [])];
  } else {
    c.phase = d.knocked_by_me ? 'outgoing' : 'incoming';
    c.msgs = d.knock ? [{ ...d.knock, to: d.knock.from === state.me.id ? peerId : state.me.id, knock: true }] : [];
  }
}

// pastConvo shapes a kept chat like a live one, so the list and the thread
// draw both; phase 'past' makes it read-only.
export function pastConvo(peerId) {
  const kept = state.archive.get(peerId);
  return kept && { peer: kept.peer, msgs: kept.msgs, phase: 'past', unread: 0 };
}

// pastConvos are kept chats with no live chat in their place.
export function pastConvos() {
  return [...state.archive.keys()].filter((id) => !state.convos.has(id)).map((id) => [id, pastConvo(id)]);
}

// keptChat is the part of a chat worth keeping: who it was with and what
// was said.
function keptChat(c) {
  const { id, name, gender, age, country, tags } = c.peer;
  return { peer: { id, name, gender, age, country, tags, ...revealedPhoto(c.peer, true) }, msgs: c.msgs.slice(-PAST_MESSAGES), ts: lastTs(c) };
}

// recentChats drops chats past retention and keeps the newest PAST_CHATS.
function recentChats(chats, now) {
  return chats.filter((chat) => isWithinDays(chat.ts, PAST_DAYS, now)).sort((a, b) => b.ts - a.ts).slice(0, PAST_CHATS);
}

const chatsByPeer = (chats) => new Map(chats.map((chat) => [chat.peer.id, chat]));

export function storedArchive(userId) {
  return chatsByPeer(recentChats(readJSON(chatsKey(userId)) || [], Date.now()));
}

// saveArchive copies every chat that has messages into the archive, so it
// is there after the tab closes.
export function saveArchive() {
  if (!state.me) return;
  const live = [...state.convos.values()].filter((c) => c.msgs.some(isMessage)).map(keptChat);
  const merged = new Map([...state.archive, ...chatsByPeer(live)]);
  const chats = recentChats([...merged.values()], Date.now());
  state.archive = chatsByPeer(chats);
  writeJSON(chatsKey(state.me.id), chats);
}

export const saveArchiveSoon = debounce(saveArchive, SAVE_LULL_MS);
