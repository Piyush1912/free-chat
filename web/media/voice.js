// Drift: voice notes. The recorder asks the browser for clean, small
// speech (one channel, echo and noise cancelled, Opus at 24 kbit/s where
// it can), and the server re-encodes and measures every note anyway
// (internal/media/transcode.go). A note is fetched with the session token
// and played from memory, like a photo: there is no audio URL to share.

import { api } from '../core/api.js';
import { h, icon, toast } from '../core/dom.js';
import { state } from '../core/state.js';
import { t } from '../core/words.js';
import { closeButton, labelledSwitch, sheet } from '../ui/controls.js';
import { fetchImage } from './private-image.js';
import { markSpent } from './shots.js';

// MAX_MS is the longest note; the server keeps no more (MaxVoiceMS).
const MAX_MS = 60_000;
// MIN_MS: a tap on Record by mistake sends nothing.
const MIN_MS = 700;
// TYPES are the recordings the server takes, best first: Opus in WebM
// (Chrome, Firefox, Android), then MP4 (Safari).
const TYPES = ['audio/webm;codecs=opus', 'audio/webm', 'audio/mp4'];
// SPEECH asks the microphone for a voice, not music: one channel, with
// the browser's echo, noise and level processing on.
const SPEECH = { channelCount: 1, echoCancellation: true, noiseSuppression: true, autoGainControl: true };
// KEEP caps the notes kept in memory for replay.
const KEEP = 20;

const played = new Map(); // ticket URL -> blob URL, oldest first

// canRecord reports whether this browser can record a voice note.
export const canRecord = () => typeof MediaRecorder !== 'undefined' && !!navigator.mediaDevices?.getUserMedia
  && TYPES.some((type) => MediaRecorder.isTypeSupported(type));

// lengthLabel shows a length in milliseconds as 0:07.
export function lengthLabel(ms) {
  const s = Math.max(0, Math.round(ms / 1000));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

// uploadVoice sends a recording with its length; the length goes first,
// as the server reads the form in order.
function uploadVoice(blob, durationMS) {
  const fd = new FormData();
  fd.append('duration_ms', String(Math.round(durationMS)));
  fd.append('voice', blob, blob.type.includes('mp4') ? 'voice.m4a' : 'voice.webm');
  return api('POST', '/media/voice', fd);
}

// voiceButton is the composer's microphone button. onSend gets the
// uploaded note ({ id, duration_ms }) and the send options ({ once }).
export function voiceButton(onSend, title) {
  if (!canRecord()) return null;
  return h('button', {
    class: 'icon-btn voice-btn', type: 'button', title: t('recordVoice'), 'aria-label': t('recordVoice'),
    onclick: () => openRecorder(onSend, title),
  }, icon('mic'));
}

// openRecorder records one note in a sheet: Stop ends it (or the
// 60-second limit does), then the sender listens back, chooses play once
// or not, and sends. Closing the sheet at any point sends nothing and
// lets go of the microphone.
async function openRecorder(onSend, title) {
  let stream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({ audio: SPEECH });
  } catch {
    toast(t('micBlocked'), true);
    return;
  }
  const type = TYPES.find((ty) => MediaRecorder.isTypeSupported(ty));
  const recorder = new MediaRecorder(stream, { mimeType: type, audioBitsPerSecond: 24_000 });
  const chunks = [];
  let started = 0;
  let durationMS = 0;
  let blob = null;
  let tick = 0;

  const timer = h('b', { class: 'rec-timer', role: 'timer' }, '0:00');
  const status = h('p', { class: 'send-status', role: 'status' }, t('recording'));
  const stopBtn = h('button', { class: 'btn primary', type: 'button', onclick: () => recorder.stop() }, icon('stop', 16), t('stopRecording'));
  const onceBox = h('input', { type: 'checkbox', role: 'switch', class: 'switch' });
  const listen = h('div', { class: 'rec-listen', hidden: true });
  const onceRow = labelledSwitch(t('playOnce'), t('playOnceHelp'), onceBox);
  onceRow.hidden = true;
  const sendBtn = h('button', { class: 'btn primary', type: 'button', hidden: true, onclick: () => send() }, t('sendVoice'));
  const d = sheet(h('div', { class: 'send-sheet rec-sheet' },
    h('div', { class: 'sheet-head' }, h('b', {}, title)),
    h('div', { class: 'rec-row' }, h('span', { class: 'rec-dot', 'aria-hidden': 'true' }), timer),
    status, listen, onceRow,
    h('div', { class: 'actions' }, closeButton('btn ghost', t('cancel')), stopBtn, sendBtn)));

  const release = () => {
    clearInterval(tick);
    for (const track of stream.getTracks()) track.stop();
  };
  d.addEventListener('close', () => {
    if (recorder.state === 'recording') recorder.stop();
    release();
    if (listen.firstChild?.src) URL.revokeObjectURL(listen.firstChild.src);
  });

  recorder.ondataavailable = (e) => { if (e.data.size) chunks.push(e.data); };
  recorder.onstop = () => {
    release();
    durationMS = Math.min(MAX_MS, performance.now() - started);
    if (!d.open) return;
    if (durationMS < MIN_MS) {
      status.textContent = t('voiceTooShort');
      stopBtn.hidden = true;
      return;
    }
    blob = new Blob(chunks, { type: recorder.mimeType || type });
    status.textContent = t('listenBack');
    listen.replaceChildren(h('audio', { controls: true, src: URL.createObjectURL(blob) }));
    listen.hidden = false;
    onceRow.hidden = false;
    stopBtn.hidden = true;
    sendBtn.hidden = false;
  };
  const send = async () => {
    sendBtn.disabled = true;
    status.textContent = t('sendingVoice');
    try {
      const note = await uploadVoice(blob, durationMS);
      d.close();
      onSend(note, { once: onceBox.checked });
    } catch (ex) {
      status.textContent = ex.message;
      sendBtn.disabled = false;
    }
  };

  started = performance.now();
  recorder.start(1000);
  tick = setInterval(() => {
    const ms = performance.now() - started;
    timer.textContent = lengthLabel(ms);
    if (ms >= MAX_MS && recorder.state === 'recording') recorder.stop();
  }, 250);
}

// voiceClip is a voice note in chat: a play button and its length. The
// note is fetched on the first tap only, so a play-once note is used up
// only when someone chooses to hear it. After that it replays from
// memory; a play-once note does not, for anyone but its sender.
export function voiceClip(note, { id = null, mine = false, onReport = null } = {}) {
  const once = !!note.once && !mine;
  const spent = once && state.spent.has(id);
  const length = h('span', { class: 'voice-length' }, lengthLabel(note.duration_ms || 0));
  const bar = h('span', { class: 'voice-bar' }, h('span', { class: 'voice-fill' }));
  const btn = h('button', {
    type: 'button', class: 'voice-play', 'aria-label': spent ? t('voicePlayed') : t('playVoice'), disabled: spent,
  }, icon(spent ? 'check' : 'play', 18));
  const el = h('div', { class: `voice-clip${once ? ' once' : ''}${spent ? ' done' : ''}`, 'data-voice': id },
    btn, h('span', { class: 'voice-mid' }, bar, h('small', {}, once ? (spent ? t('voicePlayed') : t('voiceOnce')) : '')), length,
    onReport ? h('button', { class: 'icon-btn bare', type: 'button', 'aria-label': t('report'), title: t('report'), onclick: onReport }, icon('flag', 14)) : null);

  let audio = null;
  btn.onclick = async () => {
    if (audio) {
      if (audio.paused) audio.play(); else audio.pause();
      return;
    }
    btn.disabled = true;
    try {
      audio = new Audio(await noteURL(note.url, once));
    } catch (ex) {
      btn.disabled = false;
      toast(ex.message, true);
      if (ex.status === 410 && once) markSpent(id);
      return;
    }
    if (once) markSpent(id);
    btn.disabled = false;
    audio.ontimeupdate = () => {
      bar.firstChild.style.width = `${(audio.currentTime / (audio.duration || note.duration_ms / 1000 || 1)) * 100}%`;
      length.textContent = lengthLabel(audio.currentTime * 1000);
    };
    audio.onplay = () => btn.replaceChildren(icon('pause', 18));
    audio.onpause = () => btn.replaceChildren(icon('play', 18));
    audio.onended = () => {
      btn.replaceChildren(icon(once ? 'check' : 'play', 18));
      length.textContent = lengthLabel(note.duration_ms || 0);
      if (once) {
        URL.revokeObjectURL(audio.src);
        el.classList.add('done');
        el.querySelector('.voice-mid small').textContent = t('voicePlayed');
        btn.disabled = true;
      }
    };
    audio.play();
  };
  return el;
}

// noteURL is a blob URL of the note at url. A play-once note is never
// kept, so it cannot be replayed from memory.
async function noteURL(url, once) {
  if (!once && played.has(url)) return played.get(url);
  const src = URL.createObjectURL(await fetchImage(url, state.token));
  if (once) return src;
  played.set(url, src);
  if (played.size > KEEP) {
    const [oldUrl, oldSrc] = played.entries().next().value;
    URL.revokeObjectURL(oldSrc);
    played.delete(oldUrl);
  }
  return src;
}
