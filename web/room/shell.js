// Drift: the room screen's frame: top bar, the room feed and its composer,
// the side pane, the phone tabs and the knock tray. It sits above every
// pane, so it is the one module that draws the side pane; lower modules
// ask for that through redraw.js.

import { submitText, trackTyping } from '../ui/controls.js';
import { $, focusedKey, h, icon, refocus } from '../core/dom.js';
import { mediaButtons } from '../media/media.js';
import { mentionBox } from '../ui/mentions.js';
import { keepPictures } from '../ui/person.js';
import { send } from '../core/socket.js';
import { isStaff, screen, state } from '../core/state.js';
import { topbar } from '../ui/topbar.js';
import { t } from '../core/words.js';
import { chatsPane } from './chats.js';
import { noteFeedScroll, redrawFeed, scrollFeedToEnd } from './feed.js';
import { renderKnockTray } from './knocks.js';
import { renderMobileTabs, sideTabs } from './layout.js';
import { fillPeopleTo, peoplePane } from './people.js';
import { roomHead } from './rooms.js';
import { guarded } from './sendguard.js';

export function renderRoom() {
  if (!screen.send('room')) return;
  // A reconnect's hello redraws the room: keep the half-typed line.
  const draft = $('#room-input')?.value || '';
  const typing = document.activeElement?.id === 'room-input';
  const deskLink = isStaff() && h('button', { class: 'btn sm outline', type: 'button', onclick: () => { location.hash = '#desk'; } }, icon('shield', 16), h('span', { class: 'desk-label' }, t('desk')));

  const feed = h('div', {
    class: 'feed', id: 'feed', role: 'log', 'aria-live': 'polite',
    onscroll: () => noteFeedScroll(feed),
  });
  const input = h('input', { class: 'input', id: 'room-input', maxlength: 1000, value: draft, placeholder: t('sayRoom'), autocomplete: 'off', 'aria-label': t('sayRoom') });
  const sendMedia = (m, opts = {}) => send({ type: 'chat', room_id: state.roomId, media_id: m.id, view_once: !!opts.once });
  const composer = h('form', { class: 'composer', onsubmit: submitText(input, guarded(`room${state.roomId}`, (content) => send({ type: 'chat', room_id: state.roomId, content }))) },
    mediaButtons('room', sendMedia, t('sendToRoom')),
    h('div', { class: 'input-wrap' }, input, mentionBox(input)),
    h('button', { class: 'icon-btn send', type: 'submit', 'aria-label': t('send') }, icon('send')));
  trackTyping(composer, input);

  const jump = h('button', {
    class: 'jump', id: 'feed-jump', type: 'button', hidden: true,
    onclick: () => scrollFeedToEnd(feed),
  });
  const main = h('section', { class: 'pane main' },
    h('div', { class: 'pane-head' }, roomHead(), h('small', {}, t('lastLines'))),
    feed, jump, composer);

  const side = h('section', { class: 'pane side', id: 'side' });
  const stage = h('div', { class: 'stage', id: 'stage', 'data-view': state.view }, main, side);

  const mobileTabs = h('nav', { class: 'mobile-tabs', id: 'mobile-tabs' });

  const knocks = h('div', { class: 'knocks', id: 'knocks', 'aria-live': 'polite' });
  $('#app').replaceChildren(h('div', { class: 'shell' }, topbar(deskLink), stage, mobileTabs, knocks));
  redrawFeed();
  renderSide();
  renderMobileTabs();
  renderKnockTray();
  if (typing) input.focus();
}

// renderSide draws the side pane (people or chats) again from state.
export function renderSide() {
  const side = $('#side');
  if (!side) return;
  const tabs = sideTabs();
  // Presence and messages re-render this pane often: keep where the reader
  // was scrolled to and which control had focus.
  const scrolls = ['.people', '.convo-list'].map((sel) => [sel, side.querySelector(sel)?.scrollTop]);
  const focusKey = focusedKey(side);
  const pane = state.side === 'chats' ? chatsPane() : peoplePane();
  keepPictures(side, pane);
  side.replaceChildren(tabs, pane);
  for (const [sel, top] of scrolls) {
    const el = side.querySelector(sel);
    if (!el || top == null) continue;
    if (sel === '.people') fillPeopleTo(el, top); // a fresh pane holds only its first cards
    el.scrollTop = top;
  }
  refocus(side, focusKey);
  renderKnockTray();
}
