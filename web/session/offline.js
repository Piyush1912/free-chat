// Drift: the offline bar. A first dropped socket is a blip and only gets a
// toast; when the reconnect after it fails too, the server or the network
// is down, and a toast at every try said nothing lasting. The bar stays
// from then until the socket is live again (or the session ends), and Try
// now skips the wait between tries.

import { $, h } from '../core/dom.js';
import { reconnectNow } from '../core/socket.js';
import { t } from '../core/words.js';

// showConnection follows the CONN machine: it draws the bar on offline,
// marks it busy while a reconnect runs, and removes it once live or closed.
export function showConnection(next) {
  const bar = $('#offline');
  if (next === 'offline') {
    $('#toasts [data-key="reconnecting"]')?.remove(); // the bar says it now
    if (bar) markTrying(bar, false);
    else document.body.append(offlineBar());
    return;
  }
  if (!bar) return;
  if (next === 'reconnecting') markTrying(bar, true);
  else if (next !== 'retrying') bar.remove();
}

function offlineBar() {
  return h('div', { class: 'offline-bar', id: 'offline', role: 'status' },
    h('span', { class: 'offline-dot', 'aria-hidden': 'true' }),
    h('span', {}, t('offline')),
    h('button', { class: 'btn sm', type: 'button', onclick: reconnectNow }, t('tryNow')));
}

// markTrying disables Try now while a reconnect is under way.
function markTrying(bar, trying) {
  const button = bar.querySelector('button');
  button.disabled = trying;
  button.setAttribute('aria-busy', String(trying));
}
