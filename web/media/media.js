// Drift: sending images. The photo and GIF buttons of a composer, the send
// sheet with its blur and view-once switches, the GIF picker, and the
// recents kept on this device. Showing images in chat is shots.js.

import { IMAGE_TYPES, api, uploadPhoto } from '../core/api.js';
import { BlurUnavailable, blurInBrowser } from './blur.js';
import { closeButton, closeIconButton, labelledSwitch, sheet, tabButton } from '../ui/controls.js';
import { append, debounce, h, icon, toast } from '../core/dom.js';
import { RECENTS_KEY, SEND_PREFS_KEY } from '../core/keys.js';
import { blockSaving, fetchImage, wipe } from './private-image.js';
import { paintImage } from './shots.js';
import { state } from '../core/state.js';
import { readJSON, writeJSON } from '../core/store.js';
import { t } from '../core/words.js';
import { voiceButton } from './voice.js';

const RECENTS_KEEP = 30;
const PREVIEW_MAX_SIDE = 1280;
const RECENT_MAX_SIDE = 240;
const GIF_SEARCH_DELAY_MS = 350;

// Recents are images this browser sent, newest first, so a favourite GIF is
// one tap away next time. They stay on this device only.
const readRecents = () => readJSON(RECENTS_KEY) || [];
const writeRecents = (list) => writeJSON(RECENTS_KEY, list.length ? list.slice(0, RECENTS_KEEP) : null);

// rememberRecent records an image as sent by me: a fresh upload (a media
// View, with thumb_url) or a recent sent again (which stores thumb).
function rememberRecent(m) {
  const entry = { id: m.id, owner: state.me.id, url: m.url, thumb: m.thumb_url ?? m.thumb };
  writeRecents([entry, ...readRecents().filter((r) => r.url !== m.url)]);
}

function forgetRecent(url) {
  writeRecents(readRecents().filter((r) => r.url !== url));
}

// sendableImage turns a recent into an image I may share now. An image
// belongs to the profile that uploaded it, so after a new visit it is
// uploaded again from its own URL; one removed since then is dropped from
// recents.
async function sendableImage(r) {
  if (r.owner === state.me.id) return r;
  let blob;
  try {
    blob = await fetchImage(r.url, state.token);
  } catch {
    forgetRecent(r.url);
    throw new Error('That one is no longer available.');
  }
  const up = await uploadPhoto(new File([blob], r.url.split('/').pop(), { type: blob.type }));
  forgetRecent(r.url);
  return up;
}

// mediaButtons is the photo and GIF buttons of a composer; onSend gets an
// uploaded image ({ id, url, thumb_url }) to post and the send options
// ({ once }). A new photo goes through the send sheet first, so the sender
// sees exactly what the other side will get.
export function mediaButtons(where, onSend, title) {
  const deliver = (m, opts) => { rememberRecent(m); onSend(m, opts); };
  const fileId = `${where}-photo`;
  return [
    h('label', { class: 'icon-btn', for: fileId, title: t('sendPhoto'), style: { cursor: 'pointer' } }, icon('photo'), h('span', { class: 'sr' }, t('sendPhoto'))),
    filePicker(fileId, (m) => openSendSheet(m, title, deliver)),
    h('button', { class: 'icon-btn gif-btn', type: 'button', title: t('gifTitle'), 'aria-label': t('gifTitle'), onclick: () => openGifPicker(deliver) }, t('gif')),
    voiceButton(onSend, title),
  ];
}

// blurredCopy blurs in the browser (blur.js), and asks the server's face
// service only when the browser's detector cannot run here.
async function blurredCopy(upload, whole) {
  try {
    return await blurInBrowser(upload, whole);
  } catch (ex) {
    if (!(ex instanceof BlurUnavailable)) throw ex;
    return api('POST', `/media/${upload.id}/blur`, { whole });
  }
}

// openSendSheet previews a new photo with the two privacy switches before
// it is sent. The blurred copy is made in the browser (or by the server's
// face service) and stored next to the original, which only the sender
// and staff can open; the preview always shows exactly what will be sent.
// Blur fails closed: if it cannot run, the switch turns off and says so.
function openSendSheet(upload, title, deliver) {
  const prefs = { blur: false, once: false, ...readJSON(SEND_PREFS_KEY) };
  let current = upload;
  let seq = 0; // a newer blur request wins over a slower older one
  const canvas = h('canvas', { class: 'send-preview', role: 'img', 'aria-label': t('sendPhotoBtn') });
  blockSaving(canvas);
  const status = h('p', { class: 'send-status', role: 'status' });
  const wholeBtn = h('button', { class: 'btn sm', type: 'button', hidden: true, onclick: () => blur(true) }, t('blurWhole'));
  const sendBtn = h('button', { class: 'btn primary', type: 'button', onclick: () => { d.close(); deliver(current, { once: onceBox.checked }); } }, t('sendPhotoBtn'));
  const savePrefs = () => writeJSON(SEND_PREFS_KEY, { blur: blurBox.checked, once: onceBox.checked });
  const blurBox = h('input', {
    type: 'checkbox', role: 'switch', class: 'switch', checked: prefs.blur && !upload.animated, disabled: upload.animated,
    onchange: () => { savePrefs(); if (blurBox.checked) blur(false); else show(upload, ''); },
  });
  const onceBox = h('input', { type: 'checkbox', role: 'switch', class: 'switch', checked: prefs.once, onchange: savePrefs });

  const show = (v, words, offerWhole = false) => {
    current = v;
    status.textContent = words;
    wholeBtn.hidden = !offerWhole;
    sendBtn.disabled = false;
    paintImage(canvas, v.url, PREVIEW_MAX_SIDE).catch((ex) => { status.textContent = ex.message; });
  };
  const blur = async (whole) => {
    const mine = ++seq;
    sendBtn.disabled = true;
    wholeBtn.hidden = true;
    status.textContent = t('findingFaces');
    try {
      const v = await blurredCopy(upload, whole);
      if (mine !== seq || !blurBox.checked) return;
      const words = whole ? t('wholeBlurred') : v.faces === 1 ? t('faceBlurred') : v.faces ? t('facesBlurred', { n: v.faces }) : t('noFaces');
      // Detection can miss small or turned faces, so blurring everything
      // stays one tap away whenever only faces were blurred.
      show(v, words, !whole);
    } catch (ex) {
      if (mine !== seq) return;
      blurBox.checked = false;
      show(upload, ex.message);
    }
  };

  const d = sheet(h('div', { class: 'send-sheet' },
    h('div', { class: 'sheet-head' }, h('b', {}, title), closeIconButton()),
    canvas,
    h('div', { class: 'send-status-row' }, status, wholeBtn),
    labelledSwitch(t('blurFaces'), upload.animated ? 'GIFs can\'t be blurred' : '', blurBox),
    labelledSwitch(t('viewOnce'), t('onceHelp'), onceBox),
    h('div', { class: 'actions' }, closeButton('btn ghost', t('cancel')), sendBtn)));
  d.addEventListener('close', () => wipe(canvas));
  if (blurBox.checked) blur(false);
  else show(upload, '');
}

// filePicker is a hidden file input that uploads what is chosen.
export function filePicker(id, onUploaded, onError = (msg) => toast(msg, true)) {
  return h('input', {
    type: 'file', accept: IMAGE_TYPES, class: 'sr', id,
    onchange: async (e) => {
      const file = e.target.files[0];
      e.target.value = '';
      if (!file) return;
      try { onUploaded(await uploadPhoto(file)); } catch (ex) { onError(ex.message); }
    },
  });
}

// openGifPicker is the sheet with two tabs: images sent before, and the
// GIF library.
function openGifPicker(deliver) {
  let tab = readRecents().length || state.gifSearchOff ? 'recent' : 'gifs';
  const body = h('div', { class: 'picker-body' });
  const tabs = h('div', { class: 'enter-tabs', role: 'tablist' });
  const d = sheet(h('div', { class: 'picker' },
    h('div', { class: 'picker-top' }, tabs, closeIconButton()),
    body));
  d.classList.add('tall');

  // pick runs one send at a time and closes the picker when it lands.
  let busy = false;
  const pick = async (tile, getImage) => {
    if (busy) return;
    busy = true;
    tile.classList.add('loading');
    try {
      deliver(await getImage());
      d.close();
    } catch (ex) {
      toast(ex.message, true);
      tile.classList.remove('loading');
    } finally {
      busy = false;
    }
  };

  const drawTabs = () => tabs.replaceChildren(...[['recent', t('recent')], ['gifs', t('gifs')]].map(([key, label]) =>
    tabButton(label, tab === key, () => { tab = key; draw(); })));
  // Each draw of the GIF tab gets a fresh signal; switching tabs or closing
  // the picker aborts it.
  let drawn = new AbortController();
  d.addEventListener('close', () => drawn.abort());
  const draw = () => {
    drawn.abort();
    drawn = new AbortController();
    drawTabs();
    body.replaceChildren();
    append(body, [tab === 'recent' ? recentGrid(pick, deliver, d) : gifSearch(pick, drawn.signal)]);
  };
  draw();
}

// recentGrid is the Recent tab: an upload tile, then the images sent before.
function recentGrid(pick, deliver, d) {
  const recents = readRecents();
  const grid = h('div', { class: 'gif-grid' },
    h('label', { class: 'gif-tile upload', for: 'picker-photo' }, icon('photo', 22), h('span', {}, t('upload'))),
    filePicker('picker-photo', (m) => { deliver(m); d.close(); }),
    recents.map((r) => {
      const thumb = h('canvas', { class: 'recent-thumb', 'aria-hidden': 'true' });
      const tile = h('button', { class: 'gif-tile', type: 'button', onclick: () => pick(tile, () => sendableImage(r)) }, thumb);
      paintImage(thumb, r.thumb, RECENT_MAX_SIDE).catch(() => { forgetRecent(r.url); tile.remove(); });
      return tile;
    }));
  return [
    grid,
    recents.length
      ? h('button', { class: 'btn sm ghost', type: 'button', onclick: (e) => { writeRecents([]); const body = e.target.closest('.picker-body'); body.replaceChildren(); append(body, [recentGrid(pick, deliver, d)]); } }, t('clearRecents'))
      : h('p', { class: 'fine center' }, t('noRecents')),
  ];
}

// gifSearch is the library tab: trending first, then a search as you type.
// It stops watching for more pages when signal aborts.
function gifSearch(pick, signal) {
  const grid = h('div', { class: 'gif-grid' });
  const status = h('p', { class: 'fine center' });
  const credit = h('p', { class: 'credit' });
  const more = h('div', { class: 'sentinel' });
  const input = h('input', { class: 'input', type: 'search', placeholder: t('gifSearch'), 'aria-label': t('gifSearch'), autocomplete: 'off' });
  let query = '';
  let next = '';
  let loading = false;
  let seq = 0;

  const load = async (reset) => {
    if (loading && !reset) return;
    const mine = ++seq;
    loading = true;
    if (reset) { grid.replaceChildren(); next = ''; }
    try {
      const page = await api('GET', `/gifs?q=${encodeURIComponent(query)}&next=${encodeURIComponent(next)}`);
      if (mine !== seq) return;
      state.gifSearchOff = false;
      credit.textContent = page.provider === 'giphy' ? 'Powered by GIPHY' : 'Via Tenor';
      next = page.next || '';
      grid.append(...page.results.map((g) => {
        const tile = h('button', { class: 'gif-tile', type: 'button', title: g.title || '', style: { aspectRatio: `${g.width || 1} / ${g.height || 1}` },
          onclick: () => pick(tile, () => api('POST', '/gifs/import', { id: g.id })) },
        h('img', { src: g.preview_url, alt: g.title || '', loading: 'lazy', referrerpolicy: 'no-referrer' }));
        return tile;
      }));
      status.textContent = grid.children.length ? '' : t('gifNone');
    } catch (ex) {
      if (mine !== seq) return;
      if (ex.status === 404) state.gifSearchOff = true;
      status.textContent = ex.status === 404 ? t('gifOff') : ex.message;
    } finally {
      if (mine === seq) loading = false;
    }
  };

  input.addEventListener('input', debounce(() => { query = input.value.trim(); load(true); }, GIF_SEARCH_DELAY_MS));
  // Load the next page as the end of the grid scrolls into view.
  const watcher = new IntersectionObserver((entries) => {
    if (entries[0].isIntersecting && next) load(false);
  });
  watcher.observe(more);
  signal.addEventListener('abort', () => watcher.disconnect());
  if (state.gifSearchOff) status.textContent = t('gifOff');
  else load(true);
  setTimeout(() => input.focus());
  return [state.gifSearchOff ? null : input, status, grid, more, credit];
}
