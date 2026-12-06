// Drift: moving between the screens of a signed-in session: into the room
// (or the desk, for staff at #desk), and aside when another tab takes the
// connection. The enter screen is enter.js; ending a session is session.js.

import { $, h, toast } from '../core/dom.js';
import { handleFrame } from './frames.js';
import { blockedKey, lettersKey } from '../core/keys.js';
import { endSession, tabChannel } from './session.js';
import { closeSocket, connect } from '../core/socket.js';
import { isStaff, screen, state } from '../core/state.js';
import { readJSON } from '../core/store.js';
import { brand } from '../ui/topbar.js';
import { t } from '../core/words.js';
import { storedArchive } from '../room/convos.js';
import { renderRoom } from '../room/shell.js';

// startRoom loads what this device kept for the account, takes the
// connection from any other tab, and joins.
export function startRoom() {
  state.archive = storedArchive(state.me.id);
  state.letters = readJSON(lettersKey(state.me.id)) || [];
  state.blocked = readJSON(blockedKey(state.me.id)) || [];
  tabChannel?.postMessage('connected');
  renderSignedIn();
  connect(handleFrame, endSession);
}

// renderSignedIn shows the room, or the desk when staff asked for #desk.
export function renderSignedIn() {
  if (location.hash === '#desk' && isStaff()) {
    openDesk();
    return;
  }
  renderRoom();
}

// openDesk loads the staff desk on first use: it is a separate file, so
// the people who are not staff (nearly everyone) never download it. If it
// cannot load, the room shows instead with the reason.
async function openDesk() {
  try {
    const { renderDesk } = await import('../desk/desk.js');
    if (location.hash === '#desk') renderDesk();
  } catch {
    toast(t('deskLoadFailed'), true);
    renderRoom();
  }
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
