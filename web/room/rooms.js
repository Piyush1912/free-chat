// Drift: the public rooms this device is in. Everyone is in the main room,
// their country's and city's rooms and a room for each tag on their card
// at once; the server puts them there on arrival and says which to show
// first (internal/chat/places.go). Admins also open rooms on the desk,
// which people join by picking them. The room on screen is state.feed;
// the others keep their lines here, with an unread count.

import { $, h, toast } from '../core/dom.js';
import { ROOM_KEY } from '../core/keys.js';
import { send } from '../core/socket.js';
import { FEED_KEEP, MAIN_ROOM, state } from '../core/state.js';
import { readStore, writeStore } from '../core/store.js';
import { t } from '../core/words.js';
import { redrawFeed } from './feed.js';

// own are this device's place and tag rooms, from hello; joined are the
// rooms the server sends lines for; feeds and unread are the lines and
// counts of joined rooms not on screen.
let own = [];
const joined = new Set();
const feeds = new Map();
const unread = new Map();

// allRooms is every room this person can pick: their own first (city,
// country, tags), then the main room and admins' rooms.
const allRooms = () => [...own, ...state.rooms];
const isOpen = (id) => allRooms().some((r) => r.id === id);
const nameOf = (id) => allRooms().find((r) => r.id === id)?.name ?? '';

// enterRooms runs on hello. The server has already put this device in the
// main room and its own rooms; it shows the room it was on before, if that
// is still there, or the one the server says to show first.
export function enterRooms(f) {
  state.rooms = f.rooms || [];
  own = [...(f.places || []), ...(f.tag_rooms || [])];
  joined.clear();
  feeds.clear();
  unread.clear();
  for (const id of [MAIN_ROOM, ...own.map((r) => r.id)]) joined.add(id);
  const saved = Number(readStore(ROOM_KEY));
  state.roomId = isOpen(saved) ? saved : (f.first_room || MAIN_ROOM);
  state.feed = [];
  if (!joined.has(state.roomId)) join(state.roomId);
  redrawRoomHead();
}

function join(id) {
  joined.add(id);
  send({ type: 'join', room_id: id });
}

// showRoom puts room id on screen. It never leaves a room: the others keep
// their lines and count what was missed. A desk room not joined yet is
// joined, and its history fills the feed.
function showRoom(id) {
  if (id === state.roomId) return;
  if (isOpen(state.roomId)) feeds.set(state.roomId, state.feed);
  state.roomId = id;
  state.feed = feeds.get(id) || [];
  feeds.delete(id);
  state.unseenFeed = 0;
  unread.delete(id);
  writeStore(ROOM_KEY, String(id));
  if (!joined.has(id)) join(id);
  redrawFeed();
  redrawRoomHead();
}

// keepHistory takes a room's history; it reports whether that room is on
// screen, for the caller to draw it.
export function keepHistory(roomId, oldestFirst) {
  if (roomId === state.roomId) return true;
  feeds.set(roomId, oldestFirst);
  return false;
}

// keepLine keeps a line for a joined room that is not on screen, and
// counts it as unread.
export function keepLine(ev) {
  if (!joined.has(ev.room_id)) return;
  const lines = feeds.get(ev.room_id) || [];
  lines.push(ev);
  if (lines.length > FEED_KEEP) lines.shift();
  feeds.set(ev.room_id, lines);
  unread.set(ev.room_id, (unread.get(ev.room_id) || 0) + 1);
  redrawRoomHead();
}

// forgetLine drops a removed message from the rooms not on screen.
export function forgetLine(id) {
  for (const [room, lines] of feeds) feeds.set(room, lines.filter((m) => m.id !== id));
}

// followRooms takes the server's new list of desk rooms. Someone looking
// at a room that closed is told and moved to the main room; the server has
// already dropped them from it.
export function followRooms(rooms) {
  const name = nameOf(state.roomId);
  state.rooms = rooms;
  for (const id of joined) {
    if (!isOpen(id)) { joined.delete(id); feeds.delete(id); unread.delete(id); }
  }
  if (!isOpen(state.roomId)) {
    showRoom(MAIN_ROOM);
    toast(t('roomClosed', { name, main: nameOf(MAIN_ROOM) }), false, 'room-closed');
    return;
  }
  redrawRoomHead();
}

// roomHead is the room pane's title. With one room it reads as before;
// with more it is a picker, a native select so it works the same with a
// keyboard, a screen reader and a phone, with each room's unread count.
export function roomHead() {
  return h('h2', { id: 'room-head' }, roomTitle());
}

function roomTitle() {
  const rooms = allRooms();
  if (rooms.length < 2) return t('room');
  return h('select', {
    class: 'room-pick', 'aria-label': t('pickRoom'), 'data-key': 'room-pick',
    onchange: (e) => showRoom(Number(e.target.value)),
  }, rooms.map((r) => {
    const n = unread.get(r.id);
    return h('option', { value: r.id, selected: r.id === state.roomId }, n ? `${r.name} (${n > 99 ? '99+' : n})` : r.name);
  }));
}

// redrawRoomHead swaps in the title for the current list, keeping focus
// on the picker when the list changes while someone is choosing.
function redrawRoomHead() {
  const head = $('#room-head');
  if (!head) return;
  const focused = head.contains(document.activeElement);
  head.replaceChildren(roomTitle());
  if (focused) head.querySelector('select')?.focus();
}
