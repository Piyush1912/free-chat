// Drift: building blocks for the DOM. Every node the app draws goes
// through h(), which turns strings into text nodes, so text from the
// network is never parsed as HTML.

// debounce runs fn once calls stop for ms, so a burst of messages or
// keystrokes costs one write or one request.
export function debounce(fn, ms) {
  let timer = 0;
  return (...args) => { clearTimeout(timer); timer = setTimeout(() => fn(...args), ms); };
}

// whenIdle runs fn once the browser has nothing more urgent to do, or
// after IDLE_WAIT_MS at the latest, so work put off for idle time still
// finishes in a busy room. Safari has no requestIdleCallback.
const IDLE_WAIT_MS = 500;
export function whenIdle(fn) {
  if (window.requestIdleCallback) requestIdleCallback(fn, { timeout: IDLE_WAIT_MS });
  else setTimeout(fn, 0);
}

// h builds DOM nodes. Strings become text nodes, so network text is inert.
export function h(tag, props = {}, ...children) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (v == null || v === false) continue;
    if (k === 'class') el.className = v;
    else if (k === 'style' && typeof v === 'object') Object.assign(el.style, v);
    else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'value') el.value = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  append(el, children);
  return el;
}

// append adds children the way h() does: nested arrays flatten, null and
// false are skipped, strings become text nodes.
export function append(el, children) {
  for (const c of children.flat(Infinity)) {
    if (c == null || c === false) continue;
    el.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return el;
}

export const $ = (sel, root = document) => root.querySelector(sel);

// A scroller within this many pixels of its end counts as at the end, so a
// new line keeps it pinned there.
const NEAR_BOTTOM_PX = 80;

export const isNearBottom = (el) => el.scrollHeight - el.scrollTop - el.clientHeight < NEAR_BOTTOM_PX;

// focusedKey is the data-key of the control focused inside root, so a
// pane rebuilt from state can give focus back to the same control.
export const focusedKey = (root) => (root.contains(document.activeElement) ? document.activeElement.dataset.key : null);

export function refocus(root, key) {
  if (key) root.querySelector(`[data-key="${CSS.escape(key)}"]`)?.focus({ preventScroll: true });
}

// Icons are inline SVG strings we wrote ourselves (no network content).
const ICONS = {
  photo: '<rect x="3" y="5" width="18" height="14" rx="2"/><circle cx="9" cy="10" r="1.6"/><path d="M21 16l-5-5-8 8"/>',
  send: '<path d="M5 12h14M13 6l6 6-6 6"/>',
  flag: '<path d="M5 21V4M5 4h11l-2 4 2 4H5"/>',
  x: '<path d="M6 6l12 12M18 6L6 18"/>',
  check: '<path d="M5 12l4 4 10-10"/>',
  eye: '<path d="M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
  back: '<path d="M15 6l-6 6 6 6"/>',
  shield: '<path d="M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z"/>',
  trash: '<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13"/>',
  more: '<circle cx="5" cy="12" r="1.3"/><circle cx="12" cy="12" r="1.3"/><circle cx="19" cy="12" r="1.3"/>',
  bell: '<path d="M6 16V11a6 6 0 0 1 12 0v5l2 2H4z"/><path d="M10 20a2 2 0 0 0 4 0"/>',
  bellOff: '<path d="M6 16V11a6 6 0 0 1 9.5-4.9M18 11v5l2 2H8"/><path d="M10 20a2 2 0 0 0 4 0M4 4l16 16"/>',
  play: '<path d="M8 5l11 7-11 7z"/>',
  pause: '<path d="M8 5v14M16 5v14"/>',
  stop: '<rect x="6" y="6" width="12" height="12" rx="2"/>',
  mic: '<rect x="9" y="3" width="6" height="11" rx="3"/><path d="M5 11a7 7 0 0 0 14 0M12 18v3"/>',
  down: '<path d="M6 9l6 6 6-6"/>',
  alert: '<circle cx="12" cy="12" r="9"/><path d="M12 7v6M12 16.5h.01"/>',
  door: '<path d="M6 21V4h10v17M4 21h16M13 12h.01"/>',
  at: '<circle cx="12" cy="12" r="4"/><path d="M16 12v1.5a2.5 2.5 0 0 0 5 0V12a9 9 0 1 0-3.5 7.1"/>',
  heart: '<path d="M12 20s-7-4.4-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 10c0 5.6-7 10-7 10z" fill="currentColor"/>',
  spark: '<path d="M12 3v4M12 17v4M3 12h4M17 12h4M6 6l2.5 2.5M15.5 15.5L18 18M6 18l2.5-2.5M15.5 8.5L18 6"/>',
  letter: '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M3 7l9 6 9-6"/>',
};

export function icon(name, size = 20) {
  const span = document.createElement('span');
  span.style.display = 'inline-flex';
  span.innerHTML = `<svg aria-hidden="true" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">${ICONS[name]}</svg>`;
  return span;
}

const TOAST_MS = 4200;

// toast shows a note for a few seconds. Notes with the same
// key replace each other, so a burst of knocks is one toast that keeps count.
// action ({ label, run }) adds one button, such as Undo, and keeps the note
// up longer so there is time to press it.
export function toast(text, bad = false, key = null, action = null) {
  let el = key && $(`#toasts [data-key="${CSS.escape(key)}"]`);
  const body = action
    ? [h('span', {}, text), h('button', { class: 'toast-act', type: 'button', onclick: () => { action.run(); el.remove(); } }, action.label)]
    : [text];
  if (el) {
    el.replaceChildren(...body);
    clearTimeout(el.timer);
  } else {
    el = h('div', { class: `toast${bad ? ' bad' : ''}`, role: bad ? 'alert' : 'status', 'data-key': key }, ...body);
    $('#toasts').append(el);
  }
  el.timer = setTimeout(() => el.remove(), action ? 2 * TOAST_MS : TOAST_MS);
}
