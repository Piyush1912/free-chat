// Drift: letters between members. A letter is written in a sheet, arrives
// hours later, and is kept on this device, newest first.

import { closeButton, formSheet, sheet } from '../ui/controls.js';
import { h } from '../core/dom.js';
import { lettersKey } from '../core/keys.js';
import { redrawChatsSoon } from '../core/redraw.js';
import { sendForReply } from '../core/socket.js';
import { state } from '../core/state.js';
import { writeJSON } from '../core/store.js';
import { dayLabel } from '../core/time.js';
import { asSentence, t } from '../core/words.js';
import { countTap } from '../core/events.js';

const LETTERS_KEEP = 30;

export function keepLetter(letter) {
  state.letters = [{ ...letter, read: false }, ...state.letters.filter((l) => l.id !== letter.id)].slice(0, LETTERS_KEEP);
  writeJSON(lettersKey(state.me.id), state.letters);
}

// composeLetter opens the sheet to write to peerId; draft refills it after
// a RECONSIDER asked the writer to look again.
export function composeLetter(peerId, draft = '') {
  const peer = state.convos.get(peerId)?.peer ?? state.letterTo.get(peerId) ?? state.archive.get(peerId)?.peer;
  if (!peer) return;
  const body = h('textarea', { class: 'input', rows: 8, maxlength: 1000, value: draft, placeholder: t('letterPh', { name: peer.name }) });
  formSheet({
    title: t('letter'), help: t('letterHelp'), field: body, submitLabel: t('letterSend'),
    onSubmit: () => {
      const content = body.value.trim();
      if (!content) return false;
      return sendLetter(peerId, content);
    },
  });
}

// canLetterAfter: I may still write one letter to peerId, whose chat with
// me ended within the last day (the server's hello.letter_to and
// door_closed.letter_until say until when).
export const canLetterAfter = (peerId) => state.me?.kind === 'member' && (state.letterTo.get(peerId)?.until || 0) * 1000 > Date.now();

const isLetterAnswer = (f) => f.type === 'letter_sent' || f.type === 'error';

// sendLetter resolves to how the letter sheet ends: true closes it, a
// message keeps it open with the words still there. The sheet waits for
// the server, because a refusal (one letter already on its way) that came
// after it closed lost the letter.
function sendLetter(peerId, content) {
  return new Promise((resolve) => {
    const sent = sendForReply({ type: 'letter', to: peerId, content }, isLetterAnswer, (f) => {
      resolve(letterOutcome(f));
      // The sheet shows a refusal itself. Sent and RECONSIDER go on to
      // their usual handlers: the "on its way" toast, the second look.
      return f?.type === 'error' && f.code !== 'RECONSIDER';
    });
    if (!sent) resolve(false);
  });
}

// letterOutcome turns the server's answer to a letter into how its sheet ends.
function letterOutcome(f) {
  if (!f) return t('noAnswer');
  if (f.type === 'letter_sent' || f.code === 'RECONSIDER') return true;
  return t('letterRefused', { why: asSentence(f.error) });
}

// openLetters shows every kept letter and marks them read.
export function openLetters() {
  countTap('letters_open');
  sheet(h('div', { class: 'dlg' },
    h('h3', {}, t('letters')),
    state.letters.length ? h('div', { class: 'letters' }, state.letters.map((l) => h('article', { class: `letter${l.read ? '' : ' unread'}` },
      h('b', {}, l.name), h('small', {}, dayLabel(l.sent_at)), h('p', {}, l.content)))) : h('p', { class: 'fine' }, t('noLetters')),
    h('div', { class: 'actions' }, closeButton('btn primary'))));
  state.letters = state.letters.map((l) => ({ ...l, read: true }));
  writeJSON(lettersKey(state.me.id), state.letters);
  redrawChatsSoon();
}
