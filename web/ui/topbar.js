// Drift: the bar across the top of the room and the desk: the brand, how
// many are here, the sounds sheet, your card and Leave.

import { closeButton, sheet, switchRow } from './controls.js';
import { $, h, icon } from '../core/dom.js';
import { mePill } from './me.js';
import { endSession } from '../session/session.js';
import { play, setSoundSettings, soundSettings } from './sounds.js';
import { state } from '../core/state.js';
import { t } from '../core/words.js';

export const brand = () => h('span', { class: 'brand' }, 'Drift', h('b', {}, '.'));

const soundIcon = () => icon(soundSettings().on ? 'bell' : 'bellOff');

// hereCount counts me too: "3 here now" with two others online.
const hereCount = () => `${state.online.size + 1} ${t('hereNow')}`;

export function topbar(extra) {
  return h('header', { class: 'topbar' },
    brand(),
    h('div', { class: 'right' },
      h('span', { class: 'live-dot hide-sm', id: 'here-count' }, hereCount()),
      extra,
      state.me && h('button', { class: 'icon-btn bare', type: 'button', id: 'sound-btn', onclick: openSounds, title: t('sounds'), 'aria-label': t('sounds') },
        soundIcon()),
      state.me && mePill(),
      h('button', { class: 'btn sm', type: 'button', onclick: () => endSession(t('leftRoom'), { forget: true }) }, t('leave'))));
}

export function refreshHereCount() {
  const here = $('#here-count');
  if (here) here.textContent = hereCount();
}

function openSounds() {
  const s = soundSettings();
  const toggle = (key, label, help) => switchRow(label, help, s[key], (on) => {
    setSoundSettings({ [key]: on });
    $('#sound-btn')?.replaceChildren(soundIcon());
  });
  const sample = (kind, label) => h('button', { class: 'sample', type: 'button', onclick: () => play(kind) }, icon('play', 14), label);
  sheet(h('div', { class: 'dlg' },
    h('h3', {}, t('sounds')),
    toggle('on', t('soundsOn')),
    toggle('knock', t('knockSounds'), t('knockSoundsHelp')),
    toggle('room', t('roomSounds'), t('roomSoundsHelp')),
    'vibrate' in navigator ? toggle('vibrate', t('vibrate')) : null,
    h('p', { class: 'fine' }, 'Every event has its own sound. Tap to hear them.'),
    h('div', { class: 'samples' },
      sample('knock', 'Knock'), sample('mention', 'Mention'), sample('door', 'Door opens'),
      sample('dm', 'Message'), sample('tick', 'In chat'), sample('room', 'Room')),
    h('div', { class: 'actions' }, closeButton('btn primary'))));
}
