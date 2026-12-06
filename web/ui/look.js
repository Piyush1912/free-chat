// Drift: which UI version the app wears. v2 (web/v2.css, the black and
// white design in docs/design/README.md) is tried next to v1, so either can
// be shown without a second build: ?ui=v2 or ?ui=v1 picks one, and this
// device keeps the choice.

import { LOOK_KEY } from '../core/keys.js';
import { readStore, writeStore } from '../core/store.js';

// THEME_COLORS is each look's page colour, for the phone's browser bar.
const THEME_COLORS = Object.freeze({ v1: '#0E0F13', v2: '#000000' });

const isLook = (name) => Object.hasOwn(THEME_COLORS, name ?? '');

// chosenLook is the look asked for in the address, else the one this device
// kept, else v2 (the Tonight design is drawn in black and white).
export const chosenLook = (asked, kept) => (isLook(asked) ? asked : isLook(kept) ? kept : 'v2');

// wearLook switches the v2 stylesheet on or off before the first screen is
// drawn. Only a look asked for in the address is remembered, so a device
// that never asked follows the default when it changes.
export function wearLook() {
  const asked = new URLSearchParams(location.search).get('ui');
  const look = chosenLook(asked, readStore(LOOK_KEY));
  if (isLook(asked)) writeStore(LOOK_KEY, asked);
  const sheet = document.getElementById('ui-v2');
  if (sheet) sheet.disabled = look !== 'v2';
  document.documentElement.dataset.ui = look;
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', THEME_COLORS[look]);
}
