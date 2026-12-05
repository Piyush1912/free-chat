// Drift: the second look before a message with flagged words goes out. The
// server answers such a frame with RECONSIDER; this sheet offers to edit
// it or send it anyway, the way a friend would.

import { fillText, sheet } from '../ui/controls.js';
import { $, h, toast } from '../core/dom.js';
import { send } from '../core/socket.js';
import { state } from '../core/state.js';
import { t } from '../core/words.js';
import { composeLetter } from './letters.js';

export function openReconsider(error) {
  const frame = state.lastText;
  if (!frame) { toast(error, true); return; }
  const d = sheet(h('div', { class: 'dlg' },
    h('h3', {}, t('reconsiderTitle')),
    h('p', { class: 'fine' }, t('reconsiderHelp')),
    h('div', { class: 'knock-quote' }, frame.content),
    h('div', { class: 'actions' },
      h('button', { class: 'btn ghost', type: 'button', onclick: () => { d.close(); restoreDraft(frame); } }, t('edit')),
      h('button', { class: 'btn primary', type: 'button', onclick: () => { d.close(); send({ ...frame, confirm: true }); } }, t('sendAnyway')))));
}

// restoreDraft puts the words back where they were written.
function restoreDraft(frame) {
  if (frame.type === 'letter') { composeLetter(frame.to, frame.content); return; }
  const input = $(frame.type === 'chat' ? '#room-input' : '#dm-input');
  if (!input) return;
  fillText(input, frame.content);
  input.focus();
}
