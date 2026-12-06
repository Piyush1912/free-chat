// Drift: sharing in a close private chat. One word button, Share, opens
// Photo and Voice note (docs/design/tonight/README.md: plain words, no
// icon-only buttons). A photo goes through the send sheet with the blur
// switch; it is always view once. Showing images in chat is shots.js.

import { IMAGE_TYPES, api, uploadPhoto } from '../core/api.js';
import { BlurUnavailable, blurInBrowser } from './blur.js';
import { closeButton, closeIconButton, labelledSwitch, sheet } from '../ui/controls.js';
import { h, toast } from '../core/dom.js';
import { SEND_PREFS_KEY } from '../core/keys.js';
import { blockSaving, wipe } from './private-image.js';
import { paintImage } from './shots.js';
import { readJSON, writeJSON } from '../core/store.js';
import { t } from '../core/words.js';
import { canRecord, recordVoice } from './voice.js';
import { countTap } from '../core/events.js';

const PREVIEW_MAX_SIDE = 1280;

// shareButton is the word button beside a close chat's message box.
// onSend gets an uploaded image ({ id, url }) or a voice note to post, and
// the send options ({ once }).
export function shareButton(onSend, title) {
  return h('button', { class: 'btn sm share-btn', type: 'button', onclick: () => openShare(onSend, title) }, t('share'));
}

// openShare is the Share sheet: Photo, Voice note (where the browser can
// record), Cancel.
function openShare(onSend, title) {
  countTap('share_open');
  const fileId = 'share-photo';
  const item = (label, run) => h('button', { class: 'sheet-item', type: 'button', onclick: () => { d.close(); run(); } }, label);
  const d = sheet(h('div', { class: 'sheet-list' },
    h('div', { class: 'sheet-head' }, h('b', {}, title)),
    h('label', { class: 'sheet-item', for: fileId }, t('sharePhoto')),
    filePicker(fileId, (m) => { d.close(); openSendSheet(m, title, onSend); }),
    canRecord() ? item(t('shareVoice'), () => recordVoice(onSend, title)) : null,
    item(t('cancel'), () => {})));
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

// openSendSheet previews a new photo with the blur switch before it is
// sent. Photos in private chats are always view once, so there is no
// switch to forget. The blurred copy is made in the browser (or by the server's
// face service) and stored next to the original, which only the sender
// and staff can open; the preview always shows exactly what will be sent.
// Blur fails closed: if it cannot run, the switch turns off and says so.
function openSendSheet(upload, title, deliver) {
  const prefs = { blur: false, ...readJSON(SEND_PREFS_KEY) };
  let current = upload;
  let seq = 0; // a newer blur request wins over a slower older one
  const canvas = h('canvas', { class: 'send-preview', role: 'img', 'aria-label': t('sendPhotoBtn') });
  blockSaving(canvas);
  const status = h('p', { class: 'send-status', role: 'status' });
  const wholeBtn = h('button', { class: 'btn sm', type: 'button', hidden: true, onclick: () => blur(true) }, t('blurWhole'));
  const sendBtn = h('button', { class: 'btn primary', type: 'button', onclick: () => { d.close(); deliver(current, { once: true }); } }, t('sendPhotoBtn'));
  const savePrefs = () => writeJSON(SEND_PREFS_KEY, { blur: blurBox.checked });
  const blurBox = h('input', {
    type: 'checkbox', role: 'switch', class: 'switch', checked: prefs.blur && !upload.animated, disabled: upload.animated,
    onchange: () => { savePrefs(); if (blurBox.checked) blur(false); else show(upload, ''); },
  });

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
    h('p', { class: 'fine' }, t('onceHelp')),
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
      countTap('photo_pick');
      try { onUploaded(await uploadPhoto(file)); } catch (ex) { onError(ex.message); }
    },
  });
}
