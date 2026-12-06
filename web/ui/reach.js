// Drift: who can knock on you. One sentence on top of Tonight with Change,
// and the same five choices in Me. A choice saves the moment it is tapped;
// a failed save puts the old choice back and says why, so the screen never
// shows a setting the server does not have.

import { api } from '../core/api.js';
import { h, toast } from '../core/dom.js';
import { state } from '../core/state.js';
import { KNOCKS, REACH, asSentence, t } from '../core/words.js';

export const knocksFrom = () => state.me?.knocks_from || 'anyone';

// saveReach stores a new setting and calls done(ok) once the server answered.
async function saveReach(value, done) {
  try {
    state.me = await api('PATCH', '/me', { knocks_from: value });
    toast(t('reachSaved'), false, 'setting');
    done(true);
  } catch (ex) {
    toast(t('settingFailed', { why: asSentence(ex.message) }), true, 'setting');
    done(false);
  }
}

// reachChoices is the list of five settings, the current one checked.
// onSaved runs after a choice was saved (or put back).
export function reachChoices(onSaved) {
  const list = h('div', { class: 'choice-list', role: 'radiogroup', 'aria-label': t('whoCanKnock') });
  const mark = (value) => {
    for (const b of list.children) b.setAttribute('aria-checked', String(b.dataset.v === value));
  };
  for (const [value, label] of Object.entries(KNOCKS)) {
    list.append(h('button', {
      class: 'choice', type: 'button', role: 'radio', 'data-v': value, 'aria-checked': String(value === knocksFrom()),
      onclick: () => {
        const before = knocksFrom();
        mark(value);
        saveReach(value, (ok) => {
          if (!ok) mark(before);
          onSaved?.();
        });
      },
    }, label));
  }
  return list;
}

// reachBar is the top of Tonight: the setting as a sentence and Change,
// which opens the choices in place.
export function reachBar(onChanged) {
  const bar = h('div', { class: 'reach', id: 'reach' });
  const showClosed = () => bar.replaceChildren(
    h('p', {}, REACH[knocksFrom()] ?? REACH.anyone),
    h('button', { class: 'btn sm', type: 'button', onclick: showOpen }, t('change')));
  const showOpen = () => bar.replaceChildren(
    h('p', {}, h('b', {}, t('whoCanKnock'))),
    reachChoices(() => { showClosed(); onChanged?.(); }),
    h('button', { class: 'btn sm ghost', type: 'button', onclick: showClosed }, t('close')));
  showClosed();
  return bar;
}
