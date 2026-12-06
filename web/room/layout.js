// Drift: which tab is on screen: Tonight (the people pane, the home tab),
// the Lounge (the public room) or Chats. One tab shows at a time on every
// screen size (docs/design/tonight/README.md); this module moves between
// them and answers "is X showing?". It asks for the side pane through
// redraw.js, since the panes import it.

import { pushLayer } from '../core/back.js';
import { tabButton } from '../ui/controls.js';
import { $ } from '../core/dom.js';
import { refreshHereCount, renderSide } from '../core/redraw.js';
import { screen, state } from '../core/state.js';
import { t } from '../core/words.js';
import { convo } from './convos.js';
import { countTap } from '../core/events.js';

const BASE_TITLE = document.title;

// isRoomVisible: the Lounge tab is on screen.
export function isRoomVisible() {
  return screen.is('room') && document.visibilityState === 'visible' && state.view === 'room';
}

// isSideShowing: pane ('people' or 'chats') is the tab showing.
export const isSideShowing = (pane) => state.side === pane && state.view === pane;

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

// unseenCount is the red count on the Chats tab: chats with unread
// messages or a knock not looked at yet.
function unseenCount() {
  return unreadTotal() || null;
}

// renderTabs draws the three tabs: in the top bar on a wide screen, along
// the bottom on a phone. Both are the same buttons; CSS shows one.
export function renderTabs() {
  updateTitle();
  for (const nav of document.querySelectorAll('.main-tabs')) nav.replaceChildren(...mainTabs());
}

function mainTabs() {
  const tab = (view, label, badge) => tabButton(label, state.view === view, () => showView(view), badge);
  return [tab('people', t('tonight')), tab('room', t('lounge'), state.mentions ? `@${state.mentions}` : null), tab('chats', t('chats'), unseenCount())];
}

// showView switches to the Tonight (people), Lounge (room) or Chats tab.
export function showView(view) {
  state.view = view;
  if (view !== 'room') state.side = view;
  const shown = view === 'chats' ? state.convos.get(state.active) : null;
  if (shown) shown.unread = 0;
  if (view === 'room') state.mentions = 0;
  const stage = $('#stage');
  if (stage) stage.dataset.view = view;
  renderSide();
  renderTabs();
}

export function refreshCounts() {
  refreshHereCount();
  renderTabs();
}

export function showChat(peerId) {
  // Back closes an open chat, back to the list, like any chat app.
  if (state.active == null) pushLayer(() => { state.active = null; renderSide(); }, () => state.active != null);
  state.active = peerId;
  const c = state.convos.get(peerId);
  if (c) c.knockSeen = true;
  showView('chats');
}

// openChat goes to a live chat with peerId. Someone online gets a live one
// even if a past chat with them is kept, so knocking again is possible.
export function openChat(peerId) {
  countTap('knock_open');
  if (state.online.has(peerId)) convo(peerId);
  showChat(peerId);
  setTimeout(() => $('#dm-input')?.focus());
}

// mentionInRoom starts a room message addressed to name.
export function mentionInRoom(name) {
  if (state.view !== 'room') showView('room');
  const input = $('#room-input');
  if (!input) return;
  const lead = input.value && !input.value.endsWith(' ') ? ' ' : '';
  input.value += `${lead}@${name} `;
  input.focus();
}
