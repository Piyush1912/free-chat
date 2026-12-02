// Drift: which public room this device is in. Admins open and close rooms
// on the desk; the server sends the new list to everyone at once, and a
// person whose room closes lands back in the main room.

import { $, h, toast } from '../core/dom.js';
import { ROOM_KEY } from '../core/keys.js';
import { send } from '../core/socket.js';
import { MAIN_ROOM, state } from '../core/state.js';
import { readStore, writeStore } from '../core/store.js';
import { t } from '../core/words.js';
import { redrawFeed } from './feed.js';

const isOpen = (id) => state.rooms.some((r) => r.id === id);
const nameOf = (id) => state.rooms.find((r) => r.id === id)?.name ?? '';

// joinRoom moves this device into room id: it leaves the old one so the
// server stops sending its lines, starts an empty feed and waits for the
// new room's history.
function joinRoom(id) {
  if (state.roomId !== id) send({ type: 'leave', room_id: state.roomId });
  state.roomId = id;
  state.feed = [];
  state.unseenFeed = 0;
  writeStore(ROOM_KEY, String(id));
  redrawFeed();
  redrawRoomHead();
  send({ type: 'join', room_id: id });
}

// joinSavedRoom runs after hello: back into the room this device was in,
// or the main room when that one has closed since.
export function joinSavedRoom(rooms) {
  state.rooms = rooms;
  const saved = Number(readStore(ROOM_KEY));
  state.roomId = isOpen(saved) ? saved : MAIN_ROOM;
  redrawRoomHead();
  send({ type: 'join', room_id: state.roomId });
}

// followRooms takes the server's new list. Someone in a room that closed
// is told and moved to the main room; the server has already dropped them
// from it.
export function followRooms(rooms) {
  const closed = !rooms.some((r) => r.id === state.roomId) && nameOf(state.roomId);
  state.rooms = rooms;
  if (closed) {
    state.roomId = MAIN_ROOM; // the server already took them out; no leave
    joinRoom(MAIN_ROOM);
    toast(t('roomClosed', { name: closed, main: nameOf(MAIN_ROOM) }), false, 'room-closed');
    return;
  }
  redrawRoomHead();
}

// roomHead is the room pane's title. With one room it reads as before;
// with more it is a picker, a native select so it works the same with a
// keyboard, a screen reader and a phone.
export function roomHead() {
  return h('h2', { id: 'room-head' }, roomTitle());
}

function roomTitle() {
  if (state.rooms.length < 2) return t('room');
  return h('select', {
    class: 'room-pick', 'aria-label': t('pickRoom'), 'data-key': 'room-pick',
    onchange: (e) => joinRoom(Number(e.target.value)),
  }, state.rooms.map((r) => h('option', { value: r.id, selected: r.id === state.roomId }, r.name)));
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
