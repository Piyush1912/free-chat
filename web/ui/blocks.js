// Drift: the people I blocked. The server keeps blocks but never lists
// them, and a blocked person vanishes from every pane, so this device
// keeps their names: it is the only way back to someone blocked by
// mistake. The list lives in the edit card, beside the other privacy
// settings, as in other messengers.

import { h } from '../core/dom.js';
import { blockedKey } from '../core/keys.js';
import { send } from '../core/socket.js';
import { state } from '../core/state.js';
import { writeJSON } from '../core/store.js';
import { t } from '../core/words.js';

// BLOCKED_KEEP caps the names kept, well under the storage quota.
const BLOCKED_KEEP = 200;

// sendBlock tells the server and remembers whom. It returns whether the
// block went out; a dropped socket leaves everything as it was.
export function sendBlock(person) {
  if (!send({ type: 'block', user_id: person.id })) return false;
  saveBlocked([{ id: person.id, name: person.name }, ...state.blocked.filter((p) => p.id !== person.id)].slice(0, BLOCKED_KEEP));
  return true;
}

export function sendUnblock(person) {
  if (!send({ type: 'unblock', user_id: person.id })) return false;
  saveBlocked(state.blocked.filter((p) => p.id !== person.id));
  return true;
}

function saveBlocked(list) {
  state.blocked = list;
  writeJSON(blockedKey(state.me.id), list);
}

// blockedList is the "Blocked people" field: each name with Unblock, or a
// line saying there is nobody. Unblocking is easy to reverse, so it asks
// nothing first: the row says it is done and offers Undo in place. A toast
// could not carry the Undo, since the sheet around the list blocks the
// rest of the page.
export function blockedList() {
  const rows = state.blocked.map(blockedRow);
  return h('div', { class: 'field' }, h('span', {}, t('blockedPeople')),
    h('div', { class: 'blocked-list' }, rows.length ? rows : h('small', { class: 'fine' }, t('noBlocked'))));
}

// blockedRow is one blocked person. It swaps between "name, Unblock" and
// "name is unblocked, Undo" as the server is told.
function blockedRow(person) {
  const row = h('div', { class: 'blocked-row', 'data-blocked': person.id });
  const showBlocked = () => row.replaceChildren(
    h('span', {}, person.name),
    h('button', { class: 'btn sm', type: 'button', onclick: () => { if (sendUnblock(person)) showUnblocked(); } }, t('unblock')));
  const showUnblocked = () => row.replaceChildren(
    h('span', { role: 'status' }, t('unblocked', { name: person.name })),
    h('button', { class: 'btn sm ghost', type: 'button', onclick: () => { if (sendBlock(person)) showBlocked(); } }, t('undo')));
  showBlocked();
  return row;
}
