// Drift: the signed-in screen's frame: the top bar, the three tabs
// (Tonight, Lounge, Chats), the Lounge feed and its composer, and the pane
// for Tonight or Chats. It sits above every pane, so it is the one module
// that draws the side pane; lower modules ask for that through redraw.js.

import { submitText, trackTyping } from '../ui/controls.js';
import { $, focusedKey, h, icon, refocus } from '../core/dom.js';
import { mentionBox } from '../ui/mentions.js';
import { keepPictures } from '../ui/person.js';
import { send } from '../core/socket.js';
import { screen, state } from '../core/state.js';
import { topbar } from '../ui/topbar.js';
import { t } from '../core/words.js';
import { chatsPane } from './chats.js';
import { noteFeedScroll, redrawFeed, scrollFeedToEnd } from './feed.js';
import { renderTabs } from './layout.js';
import { fillPeopleTo, peoplePane } from './people.js';
import { roomHead } from './rooms.js';
import { guarded } from './sendguard.js';

export function renderRoom() {
  if (!screen.send('room')) return;
  // A reconnect's hello redraws the room: keep the half-typed line.
  const draft = $('#room-input')?.value || '';
  const typing = document.activeElement?.id === 'room-input';

  const feed = h('div', {
    class: 'feed', id: 'feed', role: 'log', 'aria-live': 'polite',
    onscroll: () => noteFeedScroll(feed),
  });
  const input = h('input', { class: 'input', id: 'room-input', maxlength: 1000, value: draft, placeholder: t('sayRoom'), autocomplete: 'off', 'aria-label': t('sayRoom') });
  // The Lounge is text only: unwanted pictures in public are the fear
  // women name first (docs/design/tonight/README.md).
  const composer = h('form', { class: 'composer', onsubmit: submitText(input, guarded(`room${state.roomId}`, (content) => send({ type: 'chat', room_id: state.roomId, content }))) },
    h('div', { class: 'input-wrap' }, input, mentionBox(input)),
    h('button', { class: 'icon-btn send', type: 'submit', 'aria-label': t('send') }, icon('send')));
  trackTyping(composer, input);

  const jump = h('button', {
    class: 'jump', id: 'feed-jump', type: 'button', hidden: true,
    onclick: () => scrollFeedToEnd(feed),
  });
  const main = h('section', { class: 'pane main' },
    h('div', { class: 'pane-head' }, roomHead(), h('small', {}, t('loungeHelp'))),
    feed, jump, composer);

  const side = h('section', { class: 'pane side', id: 'side' });
  const stage = h('div', { class: 'stage', id: 'stage', 'data-view': state.view }, main, side);

  const phoneTabs = h('nav', { class: 'main-tabs phone-tabs', 'aria-label': t('tabs') });
  $('#app').replaceChildren(h('div', { class: 'shell' }, topbar({ tabs: true }), stage, phoneTabs));
  redrawFeed();
  renderSide();
  renderTabs();
  if (typing) input.focus();
}

// renderSide draws the side pane (people or chats) again from state.
export function renderSide() {
  const side = $('#side');
  if (!side) return;
  // Presence and messages re-render this pane often: keep where the reader
  // was scrolled to and which control had focus.
  const scrolls = ['.people', '.convo-list'].map((sel) => [sel, side.querySelector(sel)?.scrollTop]);
  const focusKey = focusedKey(side);
  const pane = state.side === 'chats' ? chatsPane() : peoplePane();
  keepPictures(side, pane);
  side.replaceChildren(pane);
  for (const [sel, top] of scrolls) {
    const el = side.querySelector(sel);
    if (!el || top == null) continue;
    if (sel === '.people') fillPeopleTo(el, top); // a fresh pane holds only its first cards
    el.scrollTop = top;
  }
  refocus(side, focusKey);
}
