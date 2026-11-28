// Drift: the session in this tab: starting it after sign-in, ending it on
// Leave, a kick or an expired login, and telling the other tabs. It sits
// low in the import graph so the top bar and the frame handlers can end a
// session without importing the screens.

import { api } from '../core/api.js';
import { ACCOUNT_KEYS, TOKEN_KEY } from '../core/keys.js';
import { draftFromProfile, forgetProfile, rememberProfile } from './profile.js';
import { renderEnter } from '../core/redraw.js';
import { closeSocket } from '../core/socket.js';
import { enterDraft, photos, state } from '../core/state.js';
import { writeJSON, writeStore } from '../core/store.js';

// Tabs share one login, and the server keeps one socket per person, so two
// live tabs would keep replacing each other. The tab used last takes the
// connection; the others step aside until asked back.
export const tabChannel = 'BroadcastChannel' in window ? new BroadcastChannel('drift.tabs') : null;

export function setSession(token, me) {
  state.token = token;
  state.me = me;
  writeStore(TOKEN_KEY, token);
  rememberProfile(me);
}

// dropToken forgets the login, in this tab and on this device.
export function dropToken() {
  state.token = null;
  writeStore(TOKEN_KEY, null);
}

// endSession stops the session in this tab. A kick or an expired login
// keeps the card and past chats so coming back is one tap; pressing Leave
// (forget) wipes them from this device and from every other tab.
export function endSession(message, { forget = false } = {}) {
  if (forget && state.me) {
    signOut();
    forgetDevice(state.me.id);
    tabChannel?.postMessage('left');
  }
  closeSocket();
  dropToken();
  state.me = null;
  state.online.clear();
  state.convos.clear();
  state.archive = new Map();
  state.feed = [];
  state.active = null;
  state.mentions = 0;
  state.unseenFeed = 0;
  state.spent = new Set();
  state.openedByThem.clear();
  photos.clear();
  location.hash = '';
  renderEnter(message);
}

// signOut asks the server to cancel every token this account holds, so a
// token copied from this device stops working too. Leaving never waits for
// it: the device forgets the token either way, and a failure only means
// the old token runs out on its own within 24 hours. api() reads the token
// before its first await, so the call still carries it once it is dropped.
function signOut() {
  api('POST', '/auth/logout').catch(() => { /* offline or already ended: nothing to do */ });
}

// forgetDevice removes everything this device kept for the account, for
// people on a shared computer.
function forgetDevice(userId) {
  for (const key of ACCOUNT_KEYS) writeJSON(key(userId), null);
  forgetProfile();
  Object.assign(enterDraft, draftFromProfile(null, null));
}
