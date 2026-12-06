// Drift: the bar across the top of every signed-in screen: the brand, the
// three tabs on a wide screen (a phone has them along the bottom), and Me.
// Leaving, sounds and settings live in Me, one tap away and never one slip
// away.

import { h } from '../core/dom.js';
import { meButton } from './me.js';
import { state } from '../core/state.js';
import { t } from '../core/words.js';

export const brand = () => h('span', { class: 'brand' }, 'Drift', h('b', {}, '.'));

// topbar takes the tabs for the main screen, or extra (the desk's way
// back) in their place.
export function topbar({ tabs = false, extra = null } = {}) {
  return h('header', { class: 'topbar' },
    brand(),
    tabs ? h('nav', { class: 'main-tabs top-tabs', 'aria-label': t('tabs') }) : null,
    h('div', { class: 'right' }, extra, state.me && meButton()));
}
