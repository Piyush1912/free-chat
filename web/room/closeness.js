// Drift: what makes a chat feel close. Remembering someone you met before
// (when, shared tags, your own note), promising to pick a chat up
// tomorrow, an opener for a quiet start, and the glow a chat earns.

import { formSheet } from '../ui/controls.js';
import { h, icon, toast } from '../core/dom.js';
import { notesKey, PLAIN_KEY, promisesKey } from '../core/keys.js';
import { redrawChatsSoon, refreshPerson } from '../core/redraw.js';
import { send } from '../core/socket.js';
import { state } from '../core/state.js';
import { writeJSON, writeStore } from '../core/store.js';
import { DAY_MS, dayLabel, isSameDay, isWithinDays } from '../core/time.js';
import { t } from '../core/words.js';
import { addMarker, isMessage } from './convos.js';

// Promises to pick a chat up tomorrow last a few days, then lapse quietly.
const PROMISE_DAYS = 3;

// Openers are friendly questions for a quiet start; the night question
// changes once a day.
const OPENERS = [
  'What kept you up tonight?', 'What is a small thing that made your day better?',
  'If you could be anywhere right now, where?', 'What song is stuck in your head?',
  'What is something you are looking forward to?', 'Tea, coffee or something stronger tonight?',
  'What is the best thing you have read or watched lately?', 'Are you a night owl by choice or by accident?',
  'What is one thing people get wrong about you?', 'What would you do with a free day tomorrow?',
];

// A chat warms after a quarter of an hour of real back-and-forth, grows
// close when it keeps going fast, and glows when the same two come back
// on another day. It reads only counts and times, never the words.
const WARM_SECONDS = 15 * 60;
const CLOSE_SECONDS = 45 * 60;
const WARM_REPLIES = 20;
const QUICK_GAP_SECONDS = 120;

// sharedTags are the "here to" tags two people have in common.
function sharedTags(peer) {
  const mine = new Set((state.me?.tags || []).map((tag) => tag.toLowerCase()));
  return (peer.tags || []).filter((tag) => mine.has(tag.toLowerCase()));
}

// Notes are read from the device once per visit (startRoom) and kept in
// state, since every draw of a chat shows the note.
function writeNote(peerId, text) {
  const notes = { ...state.notes };
  if (text) notes[peerId] = text; else delete notes[peerId];
  state.notes = notes;
  writeJSON(notesKey(state.me.id), notes);
}

export function openNote(peer) {
  const input = h('input', { class: 'input', maxlength: 140, value: state.notes[peer.id] || '', placeholder: t('selfNotePh') });
  formSheet({
    title: t('selfNote'), help: t('selfNoteHelp'), field: input, submitLabel: t('save'),
    onSubmit: () => {
      writeNote(peer.id, input.value.trim());
      toast(t('saved'));
      redrawChatsSoon();
      return true;
    },
  });
}

// memoryCard reminds you of someone you have met before: when you last
// talked, what you share, and your own note. Being remembered is what
// lonely people come back for.
export function memoryCard(peer) {
  const met = state.metBefore.get(peer.id);
  const shared = sharedTags(peer);
  const note = state.notes[peer.id];
  if (!met && !shared.length && !note) return null;
  return h('div', { class: 'memory' },
    met ? h('b', {}, t(met.count === 1 ? 'talkedBeforeOne' : 'talkedBefore', { when: dayLabel(met.ts), n: met.count })) : null,
    shared.length ? h('span', {}, t('sharedTags', { tags: shared.join(', ') })) : null,
    note ? h('span', { class: 'memory-note' }, note) : null);
}

export const livePromises = (promises, now) => promises.filter((p) => isWithinDays(p.ts, PROMISE_DAYS, now));
export const isPromised = (peerId) => state.promises.some((p) => p.id === peerId);

// promiseTomorrow keeps the promise on this device and tells the other side.
export function promiseTomorrow(peerId) {
  const c = state.convos.get(peerId);
  if (!c) return;
  send({ type: 'tomorrow', user_id: peerId });
  state.promises = [{ id: peerId, name: c.peer.name, ts: Math.floor(Date.now() / 1000) },
    ...livePromises(state.promises, Date.now()).filter((p) => p.id !== peerId)];
  writeJSON(promisesKey(state.me.id), state.promises);
  refreshPerson(peerId);
  addMarker(c, { tomorrow: 'me' });
  toast(t('tomorrowSaved', { name: c.peer.name }));
}

// greetPromised says once per visit that someone you promised is here.
export function greetPromised(card) {
  if (!isPromised(card.id) || state.greeted.has(card.id)) return;
  state.greeted.add(card.id);
  toast(t('promiseHere', { name: card.name }), false, `promise-${card.id}`);
}

// opener picks a question, from what the two of you share when you can.
export function opener(peer, now) {
  const shared = sharedTags(peer).flatMap((tag) => [`What got you into ${tag}?`, `What is the best part of ${tag} for you?`]);
  const tonight = OPENERS[Math.floor(now / DAY_MS) % OPENERS.length];
  const pool = shared.length ? [...shared, tonight] : [tonight, ...OPENERS];
  return pool[Math.floor(Math.random() * pool.length)];
}

function closeness(msgs, myId, metBeforeTs, now) {
  if (metBeforeTs && !isSameDay(metBeforeTs * 1000, now)) return 'glow';
  const said = msgs.filter(isMessage);
  const mine = said.filter((m) => m.from === myId).length;
  if (said.length < 2 || mine < WARM_REPLIES || said.length - mine < WARM_REPLIES) return null;
  const span = said[said.length - 1].ts - said[0].ts;
  if (span < WARM_SECONDS) return null;
  const recent = said.slice(-WARM_REPLIES);
  const gap = (recent[recent.length - 1].ts - recent[0].ts) / (recent.length - 1);
  return span >= CLOSE_SECONDS && gap < QUICK_GAP_SECONDS ? 'close' : 'warm';
}

// glowOf is the closeness to show for a chat: none for chats that are not
// open, or when the person chose to keep it plain.
export function glowOf(peerId, c) {
  if (state.plain || c.phase !== 'open') return null;
  return closeness(c.msgs, state.me.id, state.metBefore.get(peerId)?.ts, Date.now());
}

// heartFor is a small heart beside a close chat; it beats while the chat
// is in full flow.
export function heartFor(glow) {
  if (glow !== 'close' && glow !== 'glow') return null;
  return h('span', { class: `heart${glow === 'close' ? ' beat' : ''}`, 'aria-hidden': 'true' }, icon('heart', 14));
}

export function setPlain(plain) {
  state.plain = plain;
  writeStore(PLAIN_KEY, plain ? '1' : null);
  redrawChatsSoon();
}
