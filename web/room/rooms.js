// Drift: the public rooms. Everyone starts in the main room, their
// country's and city's rooms and a room for each tag on their card; the
// server puts them there on arrival and says which to show first
// (internal/chat/places.go). The Lounge shows one room at a time; its
// title opens the Rooms sheet, where people switch, join the rooms admins
// opened, and leave the ones they do not want. The room on screen is
// state.feed; the others keep their lines here and count what was missed.

import { $, h, icon, toast } from '../core/dom.js';
import { sheet } from '../ui/controls.js';
import { send } from '../core/socket.js';
import { FEED_KEEP, MAIN_ROOM, state } from '../core/state.js';
import { t } from '../core/words.js';
import { redrawFeed } from './feed.js';
import { countTap } from '../core/events.js';

// own are this device's place and tag rooms, from hello; joined are the
// rooms the server sends lines for; feeds are the lines of joined rooms
// not on screen.
let own = [];
const joined = new Set();
const feeds = new Map();
// unseen counts lines that came to a joined room while another was shown.
const unseen = new Map();

// allRooms is every room this person can pick: their own first (city,
// country, tags), then the main room and admins' rooms.
const allRooms = () => [...own, ...state.rooms];
const isOpen = (id) => allRooms().some((r) => r.id === id);
const nameOf = (id) => allRooms().find((r) => r.id === id)?.name ?? '';

// enterRooms runs on hello. The server has already put this device in the
// rooms hello lists as in: the main room, its own rooms not left, and rooms
// joined before, so a Leave or Join outlasts a reconnect. The Lounge is the
// one it says to show first.
export function enterRooms(f) {
  state.rooms = f.rooms || [];
  state.places = f.places || [];
  own = [...state.places, ...(f.tag_rooms || [])];
  joined.clear();
  feeds.clear();
  unseen.clear();
  for (const id of f.in || [MAIN_ROOM, ...own.map((r) => r.id)]) joined.add(id);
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
  countTap('room_switch');
  if (isOpen(state.roomId)) feeds.set(state.roomId, state.feed);
  state.roomId = id;
  state.feed = feeds.get(id) || [];
  feeds.delete(id);
  unseen.delete(id);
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
  unseen.set(ev.room_id, (unseen.get(ev.room_id) || 0) + 1);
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

// roomHead is the Lounge's title: which public room this is. It is also
// the way to the other rooms.
export function roomHead() {
  return h('h2', { id: 'room-head' },
    h('button', { class: 'room-switch', type: 'button', 'aria-haspopup': 'dialog', onclick: openRooms },
      h('span', { class: 'room-name' }, loungeName()), icon('down', 16)));
}

// leaveRoom stops the lines of one room. The main room is where everyone
// can always talk, so it cannot be left; leaving the room on screen goes
// back to the main room.
function leaveRoom(id) {
  if (id === MAIN_ROOM || !joined.has(id)) return;
  if (!send({ type: 'leave', room_id: id })) return;
  joined.delete(id);
  feeds.delete(id);
  unseen.delete(id);
  if (id === state.roomId) showRoom(MAIN_ROOM);
}

// openRooms is the Rooms sheet: the rooms you are in first, then the
// rooms you could join. Each row opens its room; Leave and Join sit apart
// at the end of the row.
function openRooms() {
  countTap('rooms_open');
  const draw = () => {
    // The main room first: it is the one everyone shares.
    const rooms = [...state.rooms.filter((r) => r.id === MAIN_ROOM), ...own, ...state.rooms.filter((r) => r.id !== MAIN_ROOM)];
    const mine = rooms.filter((r) => joined.has(r.id));
    const others = rooms.filter((r) => !joined.has(r.id));
    list.replaceChildren(
      h('h4', { class: 'rooms-title' }, t('roomsIn')),
      ...mine.map((r) => roomRow(r, true)),
      ...(others.length ? [h('h4', { class: 'rooms-title' }, t('roomsMore')), ...others.map((r) => roomRow(r, false))] : []));
  };
  const roomRow = (room, isIn) => {
    const n = unseen.get(room.id) || 0;
    const here = room.id === state.roomId;
    return h('div', { class: `room-row${here ? ' here' : ''}`, 'data-room': room.id },
      h('button', {
        class: 'room-open', type: 'button', 'aria-current': here ? 'true' : null,
        onclick: () => { d.close(); showRoom(room.id); },
      },
      h('span', { class: 'room-label' }, roomLabel(room)),
      here ? h('small', {}, t('roomHere')) : n ? h('small', { class: 'room-new' }, t('roomNew', { n })) : null),
      room.id === MAIN_ROOM ? null : h('button', {
        class: 'btn sm', type: 'button', 'data-key': `${isIn ? 'leave' : 'join'}-room-${room.id}`,
        onclick: () => {
          if (isIn) leaveRoom(room.id);
          else join(room.id);
          draw();
          redrawRoomHead();
        },
      }, isIn ? t('leaveRoom') : t('joinRoom')));
  };
  const list = h('div', { class: 'rooms-list' });
  const d = sheet(h('div', { class: 'dlg rooms-sheet' }, h('h3', {}, t('rooms')), h('p', { class: 'fine' }, t('roomsHelp')), list));
  draw();
}

// roomLabel is a room's name as the sheet shows it: the main room by its
// Lounge name, places as "London lounge", tags and admin rooms as named.
const roomLabel = (room) => (room.id === MAIN_ROOM ? t('lounge')
  : state.places.some((p) => p.id === room.id) ? t('placeLounge', { place: room.name }) : room.name);

// loungeName names the room the Lounge shows: "London lounge" for a place,
// plain "Lounge" for the main room.
export const loungeName = () => (state.roomId === MAIN_ROOM || !nameOf(state.roomId)
  ? t('lounge') : t('placeLounge', { place: nameOf(state.roomId) }));

// redrawRoomHead swaps in the title after the room changed.
function redrawRoomHead() {
  const head = $('#room-head');
  if (!head) return;
  head.querySelector('.room-name')?.replaceChildren(loungeName());
}
