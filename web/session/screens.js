// Drift: moving between the screens of a signed-in session: into the room
// (or the desk, for staff at #desk), and aside when another tab takes the
// connection. The enter screen is enter.js; ending a session is session.js.

import { $, h } from '../core/dom.js';
import { renderDesk } from '../desk/desk.js';
import { handleFrame } from './frames.js';
import { blockedKey, lettersKey, notesKey, promisesKey } from '../core/keys.js';
import { endSession, tabChannel } from './session.js';
import { closeSocket, connect } from '../core/socket.js';
import { isStaff, screen, state } from '../core/state.js';
import { readJSON } from '../core/store.js';
import { brand } from '../ui/topbar.js';
import { t } from '../core/words.js';
import { livePromises } from '../room/closeness.js';
import { isMessage, storedArchive } from '../room/convos.js';
import { renderRoom } from '../room/shell.js';

// startRoom loads what this device kept for the account, takes the
// connection from any other tab, and joins.
export function startRoom() {
  state.archive = storedArchive(state.me.id);
  state.metBefore = new Map([...state.archive].map(([id, chat]) => [id, { ts: chat.ts, count: chat.msgs.filter(isMessage).length }]));
  state.promises = livePromises(readJSON(promisesKey(state.me.id)) || [], Date.now());
  state.letters = readJSON(lettersKey(state.me.id)) || [];
  state.notes = readJSON(notesKey(state.me.id)) || {};
  state.blocked = readJSON(blockedKey(state.me.id)) || [];
  state.greeted = new Set();
  tabChannel?.postMessage('connected');
  renderSignedIn();
  connect(handleFrame, endSession);
}

// renderSignedIn shows the room, or the desk when staff asked for #desk.
export function renderSignedIn() {
  if (location.hash === '#desk' && isStaff()) {
    renderDesk();
    return;
  }
  renderRoom();
}

// stepAside hands the connection to the tab that just took it.
export function stepAside() {
  closeSocket();
  renderElsewhere();
}

function renderElsewhere() {
  if (!screen.send('elsewhere')) return;
  $('#app').replaceChildren(h('div', { class: 'enter' },
    h('header', { class: 'topbar' }, brand()),
    h('main', { class: 'enter-main' },
      h('section', { class: 'hero' },
        h('p', {}, t('elsewhere')),
        h('button', { class: 'btn primary', type: 'button', onclick: startRoom }, t('useHere'))))));
}
