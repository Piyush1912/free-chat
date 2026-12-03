// Drift: the device signals a socket carries (internal/device on the
// server). They let moderators see when a banned person comes back on the
// same browser; the server only ever stores keyed hashes of them, and
// they never ban anyone by themselves.
//
// id is random and kept in local storage: clearing site data or a private
// window gives a new one. print is a hash of a few coarse traits; two
// people with the same phone model may share it, so it counts only as
// "a similar device".

import { DEVICE_KEY } from './keys.js';
import { readStore, writeStore } from './store.js';

// deviceId is this browser's random id, made on first use, or '' where
// the browser cannot make one (randomUUID needs https or localhost).
function deviceId() {
  let id = readStore(DEVICE_KEY);
  if (!id && crypto.randomUUID) {
    id = crypto.randomUUID();
    writeStore(DEVICE_KEY, id);
  }
  return id || '';
}

// traits are coarse and stable: no canvas or audio tricks, nothing that
// reads more than the browser shows every site anyway. Screen sides are
// sorted, so turning a phone does not change them.
function traits() {
  const sides = [screen.width, screen.height].sort((a, b) => a - b);
  return [
    sides.join('x'), screen.colorDepth, devicePixelRatio,
    Intl.DateTimeFormat().resolvedOptions().timeZone,
    (navigator.languages || [navigator.language]).join(','),
    navigator.hardwareConcurrency || 0, navigator.deviceMemory || 0,
    navigator.userAgentData?.platform || navigator.platform || '',
    navigator.maxTouchPoints || 0,
  ].join('|');
}

const hex = (buf) => [...new Uint8Array(buf)].map((b) => b.toString(16).padStart(2, '0')).join('');

let print = '';
// The hash needs a promise; it starts at load and is ready long before
// the first socket (sign-up alone does a proof of work). A socket opened
// before it finishes simply goes without it.
crypto.subtle?.digest('SHA-256', new TextEncoder().encode(traits()))
  .then((d) => { print = hex(d); })
  .catch(() => {});

// deviceQuery is the socket URL's device part: "&device=...&print=...".
export function deviceQuery() {
  return `&device=${encodeURIComponent(deviceId())}&print=${print}`;
}
