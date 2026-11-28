// Drift: images inside chats. A shot is drawn on a canvas from bytes
// fetched with the session token, so there is no image URL to copy or
// save; private photos show only while held, view-once photos open once.
// The privacy mechanics themselves live in private-image.js.

import { closeButton, dialog } from '../ui/controls.js';
import { h, icon, toast } from '../core/dom.js';
import { spentKey } from '../core/keys.js';
import { refuse } from '../core/machine.js';
import {
  CAPTURE_SIGNS, ONCE_SECONDS, blockSaving, canAnimate, fetchImage, holdToView, onceNext, paintBlob, prefersStill,
  watchExposure, wipe,
} from './private-image.js';
import { state } from '../core/state.js';
import { writeJSON } from '../core/store.js';
import { t } from '../core/words.js';

// Thumbnails are small, so they are decoded at most this many pixels on a side.
const THUMB_MAX_SIDE = 480;
// SPENT_KEEP caps the opened view-once ids kept on the device.
const SPENT_KEEP = 500;

// paintImage fetches url with the session token and draws it on canvas. It
// resolves to the animation's controls for a GIF that can play, else null.
export const paintImage = (canvas, url, maxSide = 0, paused = false) => fetchImage(url, state.token)
  .then((b) => paintBlob(canvas, b, maxSide, paused));

// shot shows an image in chat. A room image from someone else arrives
// blurred (veil) until tapped, so nobody is shown a picture they did not
// choose to see. A photo received in a private chat (held) stays blurred
// in the chat and shows only while held down in the viewer. A view-once
// image is a sealed bubble instead (onceBubble).
export function shot(image, { id = null, mine = false, veil = false, held = false, onReport = null } = {}) {
  if (image.once) return onceBubble(image, id, mine, onReport);
  const gif = image.animated;
  const label = gif ? 'Open GIF' : 'Open photo';
  if (held) return heldShot(image, label, onReport);
  const veiled = veil && !state.unveiled.has(id);
  // A blurred GIF stays still: nobody chose to see it move yet.
  const { canvas, animation } = thumbCanvas(image, label, veiled);
  return h('button', {
    type: 'button', class: `shot-btn${gif ? ' gif' : ''}${veiled ? ' veiled' : ''}`, 'aria-label': veiled ? t('tapToView') : label,
    'data-picture': image.url,
    onclick: (e) => {
      if (!veil || state.unveiled.has(id)) { openViewer(image.url, { onReport }); return; }
      state.unveiled.add(id);
      e.currentTarget.classList.remove('veiled');
      e.currentTarget.setAttribute('aria-label', label);
      animation.then((a) => { if (a && !prefersStill()) a.play(); });
    },
  },
    canvas,
    gif ? h('span', { class: 'gif-tag' }, t('gif')) : null,
    veiled ? h('span', { class: 'veil-tag' }, t('tapToView')) : null);
}

// thumbCanvas draws an image's thumbnail in chat; a failed load leaves a
// placeholder. animation resolves to a GIF's controls, or null.
function thumbCanvas(image, label, paused = false) {
  const canvas = h('canvas', { class: 'shot', role: 'img', 'aria-label': label });
  blockSaving(canvas);
  const animation = paintImage(canvas, image.thumb_url, THUMB_MAX_SIDE, paused)
    .catch(() => { canvas.classList.add('broken'); return null; });
  return { canvas, animation };
}

// heldShot is a private photo in chat: blurred, with a tag saying how to
// see it. Its thumbnail is never shown sharp.
function heldShot(image, label, onReport) {
  const { canvas } = thumbCanvas(image, label, true);
  return h('button', {
    type: 'button', class: 'shot-btn veiled', 'aria-label': `${label}. ${t('holdTag')}`, 'data-picture': image.url,
    onclick: () => openViewer(image.url, { hold: true, onReport, onCapture: () => reportCapture(image.url) }),
  }, canvas, h('span', { class: 'veil-tag' }, t('holdTag')));
}

// reported holds the photos this page already said may have been
// captured, so one shaky hand does not send the owner a stream of notices.
const reported = new Set();

// reportCapture tells the server, and through it the sender, that a
// screenshot key or a print happened while their private photo was up.
function reportCapture(url) {
  if (reported.has(url)) return;
  reported.add(url);
  fetch(url.replace(/\/[^/]+$/, '/captured'), { method: 'POST', headers: { Authorization: `Bearer ${state.token}` }, credentials: 'omit' })
    .catch(() => reported.delete(url));
}

// onceState is where a view-once bubble starts when drawn: panes are
// redrawn on every message, so the state lives in state.spent and
// state.openedByThem, not the node.
function onceState(id, mine) {
  if (mine) return state.openedByThem.has(id) ? 'opened' : 'sent';
  return state.spent.has(id) ? 'spent' : 'sealed';
}

// onceBubble is a view-once photo in chat: an icon and words, never the
// picture. The recipient opens it once; the sender sees Sent, then Opened.
function onceBubble(image, id, mine, onReport) {
  const st = onceState(id, mine);
  const words = { sealed: t('onceTap'), spent: t('onceOpened'), sent: t('onceSent'), opened: t('onceOpened') }[st];
  const done = st === 'spent' || st === 'opened';
  const el = h('button', {
    type: 'button', class: `once-bubble${done ? ' done' : ''}`, 'data-once': id, 'data-state': st,
    'aria-label': `${t('onceSealed')}. ${words}`,
    disabled: st !== 'sealed',
    onclick: () => openOnce(image, id, el, onReport),
  },
    icon(done ? 'check' : 'eye', 18),
    h('span', { class: 'once-text' }, h('b', {}, t('onceSealed')), h('small', {}, words)));
  return el;
}

// markSpent records that a view-once photo can no longer open here.
export function markSpent(id) {
  state.spent.add(id);
  if (state.me) writeJSON(spentKey(state.me.id), [...state.spent].slice(-SPENT_KEEP));
  redrawOnce(id, false);
}

// redrawOnce replaces every bubble of a view-once message after its state
// changed elsewhere (opened here, in another tab, or by the recipient).
export function redrawOnce(id, mine) {
  for (const el of document.querySelectorAll(`[data-once="${CSS.escape(String(id))}"]`)) {
    el.replaceWith(onceBubble({ once: true }, id, mine, null));
  }
}

// openOnce runs the view-once machine: claim on the server, show for
// ONCE_SECONDS, and spend it the moment the window might be captured.
async function openOnce(image, id, bubble, onReport) {
  let st = 'sealed';
  const move = (event) => {
    const next = onceNext(st, event);
    if (next == null) { refuse(`once ${id}`, st, event); return false; }
    st = next;
    return true;
  };
  if (!move('open')) return;
  bubble.disabled = true;
  bubble.querySelector('small').textContent = t('onceOpening');
  let blob;
  try {
    blob = await fetchImage(image.url, state.token);
  } catch (ex) {
    if (ex.status === 410 || ex.status === 404 || ex.status === 403) {
      move('gone');
      markSpent(id);
      toast(ex.message, true);
      return;
    }
    // Nothing was claimed: the request never got an answer.
    move('failed');
    bubble.disabled = false;
    bubble.querySelector('small').textContent = t('onceTap');
    toast(ex.message, true);
    return;
  }
  move('shown');
  // From here the photo is spent, even if drawing it fails.
  markSpent(id);
  openViewer(null, { blob, seconds: ONCE_SECONDS, hold: true, onReport, onCapture: () => reportCapture(image.url), onDone: (why) => move(why) });
}

// openViewer shows one photo full screen on a canvas. Either url is fetched,
// or blob is already in hand (view once). With seconds, a countdown closes
// it. With hold, the photo shows only while pressed, and the countdown runs
// only then. Anything that might capture the window clears the canvas and
// closes; a likely screenshot also calls onCapture.
// closeOnOutsideClick closes the viewer when a click lands beside the photo
// (on any of the empty areas listed), as in every lightbox. A press that
// began on the photo and slid off must not count: the browser reports that
// click on the dialog, and closing would end a hold-to-view or view-once
// photo by accident. It runs in the capture phase so it can also stop the
// dialog's own backdrop handler for such a press.
function closeOnOutsideClick(d, photo, empty) {
  let pressedPhoto = false;
  d.addEventListener('pointerdown', (e) => { pressedPhoto = photo.contains(e.target); });
  d.addEventListener('click', (e) => {
    const slidOff = pressedPhoto && e.detail > 0 && !photo.contains(e.target); // detail 0: a keyboard click
    pressedPhoto = false;
    if (slidOff) {
      e.stopImmediatePropagation();
      return;
    }
    if (empty.includes(e.target)) d.close();
  }, true);
}

function openViewer(url, { blob = null, seconds = 0, hold = false, onReport = null, onCapture = null, onDone = () => {} } = {}) {
  const canvas = h('canvas', { class: 'viewer-photo', role: 'img', 'aria-label': 'Photo' });
  blockSaving(canvas);
  const count = seconds ? h('span', { class: 'viewer-count', 'aria-hidden': 'true' }, String(seconds)) : null;
  const live = h('span', { class: 'sr', 'aria-live': 'polite' }, seconds ? t('secondsLeft', { n: seconds }) : '');
  let shown = !hold;
  const stage = hold
    ? h('button', { class: 'viewer-stage', type: 'button', 'aria-label': t('holdToView') },
      canvas, h('span', { class: 'hold-tag', 'aria-hidden': 'true' }, icon('eye', 18), t('holdToView')))
    : canvas;
  const stopHolding = hold
    ? holdToView(stage, (on) => { shown = on; stage.toggleAttribute('data-shown', on); })
    : () => {};
  const motion = h('span', { class: 'viewer-motion' });
  const foot = h('div', { class: 'viewer-foot' },
    h('small', {}, t('markedName')),
    motion,
    count,
    onReport ? h('button', { class: 'btn sm ghost', type: 'button', onclick: () => { d.close(); onReport(); } }, icon('flag', 14), t('reportPhoto')) : null,
    closeButton('btn sm'));
  const box = h('div', { class: 'viewer' }, stage, foot, live);
  const d = dialog(box);
  d.classList.add('lightbox');
  blockSaving(d);
  closeOnOutsideClick(d, stage, [d, box, foot]);

  let why = 'close';
  let timer = 0;
  const stopWatching = watchExposure((sign) => {
    if (CAPTURE_SIGNS.has(sign)) onCapture?.();
    why = 'expose';
    d.close();
  });
  d.addEventListener('close', () => {
    stopWatching();
    stopHolding();
    clearInterval(timer);
    wipe(canvas);
    onDone(why);
  });
  if (seconds) {
    let left = seconds;
    timer = setInterval(() => {
      if (!shown) return;
      left -= 1;
      count.textContent = String(left);
      if (left <= 0) { why = 'timeout'; d.close(); }
    }, 1000);
  }
  (blob ? Promise.resolve(blob) : fetchImage(url, state.token))
    .then(async (b) => {
      const animation = await paintBlob(canvas, b);
      if (animation) motion.replaceWith(playButton(animation));
      else if (b.type === 'image/gif' && !canAnimate()) motion.replaceWith(h('span', { class: 'gif-tag still' }, t('gif')));
    })
    .catch((ex) => { toast(ex.message, true); d.close(); });
}

// playButton pauses and resumes a GIF in the viewer. Moving pictures must
// be possible to stop, and with reduced motion one starts still, so this
// is the only way to see it move.
function playButton(animation) {
  const btn = h('button', { class: 'btn sm ghost', type: 'button', onclick: () => {
    if (animation.playing()) animation.pause(); else animation.play();
  } });
  const label = () => {
    const playing = animation.playing();
    btn.replaceChildren(...(playing ? [t('gifPause')] : [icon('play', 14), t('gifPlay')]));
  };
  animation.onChange = label;
  label();
  return btn;
}
