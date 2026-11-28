// Drift: which part of the room is on screen. Phones show one of room,
// people or chats at a time, larger screens show the room beside one side
// pane; this module moves between them and answers "is X showing?". It
// asks for the side pane through redraw.js, since the panes import it.

import { tabButton } from '../ui/controls.js';
import { $, h } from '../core/dom.js';
import { renderSide } from '../core/redraw.js';
import { screen, state } from '../core/state.js';
import { refreshHereCount } from '../ui/topbar.js';
import { t } from '../core/words.js';
import { convo } from './convos.js';

const BASE_TITLE = document.title;

// One query list, read on every message: matchMedia builds a new one per call.
const PHONE_QUERY = matchMedia('(max-width: 960px)');
const isPhone = () => PHONE_QUERY.matches;

// isRoomVisible: the room feed is on screen (on phones, its tab is showing).
export function isRoomVisible() {
  return screen.is('room') && document.visibilityState === 'visible' && (state.view === 'room' || !isPhone());
}

// isSideShowing: pane ('people' or 'chats') is the side pane, and on phones
// its tab is the one showing.
export const isSideShowing = (pane) => state.side === pane && (state.view === pane || !isPhone());

// isPeopleShowing: the people pane is on screen right now.
export function isPeopleShowing() {
  return screen.is('room') && isSideShowing('people') && !document.hidden;
}

// isViewing: peerId's chat is on screen right now.
export function isViewing(peerId) {
  return state.active === peerId && isSideShowing('chats') && document.visibilityState === 'visible';
}

function unreadTotal() {
  let n = 0;
  for (const c of state.convos.values()) n += c.unread;
  return n;
}

// updateTitle puts what is waiting in the tab title, like "(3) Drift".
function updateTitle() {
  const n = unreadTotal() + state.mentions;
  document.title = n ? `(${n}) ${BASE_TITLE}` : BASE_TITLE;
}

export function renderMobileTabs() {
  updateTitle();
  const nav = $('#mobile-tabs');
  if (!nav) return;
  const tab = (view, label, badge) => tabButton(label, state.view === view, () => showView(view), badge);
  nav.replaceChildren(tab('room', t('room'), state.mentions ? `@${state.mentions}` : null), tab('people', t('people'), null), tab('chats', t('chats'), unreadTotal() || null));
}

// sideTabs switches the side pane between people and chats.
export function sideTabs() {
  const tab = (key, label, badge) => tabButton(label, state.side === key, () => { state.side = key; renderSide(); }, badge);
  return h('div', { class: 'tabs', role: 'tablist' }, tab('people', t('people')), tab('chats', t('chats'), unreadTotal() || null));
}

// showView switches the phone layout to room, people or chats.
export function showView(view) {
  state.view = view;
  if (view !== 'room') state.side = view;
  const shown = view === 'chats' ? state.convos.get(state.active) : null;
  if (shown) shown.unread = 0;
  if (view === 'room') state.mentions = 0;
  const stage = $('#stage');
  if (stage) stage.dataset.view = view;
  renderSide();
  renderMobileTabs();
}

export function refreshCounts() {
  refreshHereCount();
  renderMobileTabs();
}

export function showChat(peerId) {
  state.active = peerId;
  const c = state.convos.get(peerId);
  if (c) c.knockSeen = true;
  showView('chats');
}

// openChat goes to a live chat with peerId. Someone online gets a live one
// even if a past chat with them is kept, so knocking again is possible.
export function openChat(peerId) {
  if (state.online.has(peerId)) convo(peerId);
  showChat(peerId);
  setTimeout(() => $('#dm-input')?.focus());
}

// mentionInRoom starts a room message addressed to name.
export function mentionInRoom(name) {
  if (isPhone() && state.view !== 'room') showView('room');
  const input = $('#room-input');
  if (!input) return;
  const lead = input.value && !input.value.endsWith(' ') ? ' ' : '';
  input.value += `${lead}@${name} `;
  input.focus();
}
