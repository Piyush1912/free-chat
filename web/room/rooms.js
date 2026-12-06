// Drift: the public rooms this device is in. Everyone is in the main room,
// their country's and city's rooms and a room for each tag on their card
// at once; the server puts them there on arrival and says which to show
// first (internal/chat/places.go). The Lounge tab shows that one room and
// offers no picker: small cities split into empty rooms, and one public
// room is one less choice (docs/design/tonight/README.md). The room on
// screen is state.feed; the others keep their lines here.

import { $, h, toast } from '../core/dom.js';
import { send } from '../core/socket.js';
import { FEED_KEEP, MAIN_ROOM, state } from '../core/state.js';
import { t } from '../core/words.js';
import { redrawFeed } from './feed.js';

// own are this device's place and tag rooms, from hello; joined are the
// rooms the server sends lines for; feeds are the lines of joined rooms
// not on screen.
let own = [];
const joined = new Set();
const feeds = new Map();

// allRooms is every room this person can pick: their own first (city,
// country, tags), then the main room and admins' rooms.
const allRooms = () => [...own, ...state.rooms];
const isOpen = (id) => allRooms().some((r) => r.id === id);
const nameOf = (id) => allRooms().find((r) => r.id === id)?.name ?? '';

// enterRooms runs on hello. The server has already put this device in the
// main room and its own rooms; the Lounge is the one it says to show first.
export function enterRooms(f) {
  state.rooms = f.rooms || [];
  state.places = f.places || [];
  own = [...state.places, ...(f.tag_rooms || [])];
  joined.clear();
  feeds.clear();
  for (const id of [MAIN_ROOM, ...own.map((r) => r.id)]) joined.add(id);
  state.roomId = isOpen(f.first_room) ? f.first_room : MAIN_ROOM;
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
// stays quiet: only the Lounge's own room is on screen.
export function keepLine(ev) {
  if (!joined.has(ev.room_id)) return;
  const lines = feeds.get(ev.room_id) || [];
  lines.push(ev);
  if (lines.length > FEED_KEEP) lines.shift();
  feeds.set(ev.room_id, lines);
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
    if (!isOpen(id)) { joined.delete(id); feeds.delete(id); }
  }
  if (!isOpen(state.roomId)) {
    showRoom(MAIN_ROOM);
    toast(t('roomClosed', { name, main: nameOf(MAIN_ROOM) }), false, 'room-closed');
    return;
  }
  redrawRoomHead();
}

// roomHead is the Lounge's title: which public room this is.
export function roomHead() {
  return h('h2', { id: 'room-head' }, loungeName());
}

// loungeName names the room the Lounge shows: "London lounge" for a place,
// plain "Lounge" for the main room.
export const loungeName = () => (state.roomId === MAIN_ROOM || !nameOf(state.roomId)
  ? t('lounge') : t('placeLounge', { place: nameOf(state.roomId) }));

// redrawRoomHead swaps in the title after the room changed.
function redrawRoomHead() {
  const head = $('#room-head');
  if (!head) return;
  head.replaceChildren(loungeName());
}
