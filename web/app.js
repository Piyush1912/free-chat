// Drift: browser client. Plain ES modules, no build step. The contract
// with the server is SPEC.md. Text from the network is only ever rendered
// with textContent, never as HTML.
//
// This module only boots: it registers the drawers lower modules reach
// through redraw.js, wires the page-wide listeners, and resumes a saved
// login.

import './core/errors.js';
import { api } from './core/api.js';
import { toast } from './core/dom.js';
import { renderEnter } from './session/enter.js';
import { FEATURES } from './core/features.js';
import { onRefusal } from './core/machine.js';
import { showConnection } from './session/offline.js';
import { watchAttention } from './media/private-image.js';
import { registerDrawers } from './core/redraw.js';
import { renderSignedIn, startRoom, stepAside } from './session/screens.js';
import { dropToken, endSession, tabChannel } from './session/session.js';
import { conn, screen, state } from './core/state.js';
import { t } from './core/words.js';
import { redrawChatsSoon } from './room/chats.js';
import { saveArchive } from './room/convos.js';
import { wearLook } from './ui/look.js';
import { isRoomVisible, isViewing, renderTabs } from './room/layout.js';
import { hasStalePeople, refreshHereCount, refreshPerson } from './room/people.js';
import { renderSide } from './room/shell.js';

wearLook();
registerDrawers({ renderEnter, renderSignedIn, renderSide, redrawChatsSoon, refreshPerson, refreshHereCount });

onRefusal((move) => toast(t('stateBug', { move }), true));
conn.watch(showConnection);

tabChannel?.addEventListener('message', (e) => {
  if (e.data === 'connected' && screen.is('room', 'desk') && !conn.is('closed')) stepAside();
  else if (e.data === 'left' && state.token) endSession(t('leftRoom'));
});

window.addEventListener('pagehide', saveArchive);

// Coming back to the tab clears the mentions you can now see.
document.addEventListener('visibilitychange', () => {
  if (isRoomVisible() && state.mentions) {
    state.mentions = 0;
    renderTabs();
  }
});

window.addEventListener('hashchange', () => { if (state.token && state.me) renderSignedIn(); });
if (FEATURES.privacyCurtain) watchAttention((here) => document.body.toggleAttribute('data-away', !here));

// A tab coming back catches up on what changed while it was hidden.
document.addEventListener('visibilitychange', () => {
  if (document.hidden) {
    saveArchive(); // phones may never fire pagehide for a background tab
    return;
  }
  if (hasStalePeople()) renderSide();
  const c = state.convos.get(state.active);
  if (c && isViewing(state.active)) {
    c.unread = 0;
    redrawChatsSoon();
  }
});

// boot resumes the saved login. Only a refusal (expired, revoked, banned)
// drops it, and its reason is shown; a network error keeps it, and the
// enter screen offers Try again to resume it, since the login is still good.
async function boot() {
  if (!state.token) { renderEnter(); return; }
  try {
    state.me = await api('GET', '/me');
    startRoom();
  } catch (ex) {
    if (ex.status === 401 || ex.status === 403) {
      dropToken();
      renderEnter(ex.message);
      return;
    }
    renderEnter(ex.message, boot);
  }
}

// A public page may prerender this one when someone hovers its link
// (internal/site, Speculation-Rules), so the modules are already loaded
// when they click. Booting waits until the page is really shown: a saved
// login must never connect, or show its owner online, on a hover.
if (document.prerendering) document.addEventListener('prerenderingchange', boot, { once: true });
else boot();
