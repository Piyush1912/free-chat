// Drift: the chats pane: the list of chats (knocks first, then by last
// message, then past chats) beside the open one. A burst of messages
// costs one redraw a frame, and a plain new message adds one bubble and
// one list row instead of a redraw.

import { $, h, icon, isNearBottom } from '../core/dom.js';
import { fillText } from '../ui/controls.js';
import { avatar, whoName } from '../ui/person.js';
import { renderSide } from '../core/redraw.js';
import { state } from '../core/state.js';
import { t } from '../core/words.js';
import { glowOf, heartFor } from './closeness.js';
import { isEnded, isMessage, isStarted, lastTs, pastConvo, pastConvos } from './convos.js';
import { GROUP_SECONDS } from './feed.js';
import { renderKnockTray } from './knocks.js';
import { openChat, renderMobileTabs, showChat, sideTabs } from './layout.js';
import { openLetters } from './letters.js';
import { bubbleRow, convoView, markerText } from './thread.js';

function convoPreview(c) {
  if (c.phase === 'gone') return t('gone', { name: c.peer.name });
  if (c.phase === 'declined') return t('declined', { name: c.peer.name });
  if (c.phase === 'incoming') return `${t('knocked')}: ${c.msgs[0]?.content || ''}`;
  const last = c.msgs[c.msgs.length - 1];
  return !last ? '' : isMessage(last) ? last.content || 'Photo' : markerText(last, c.peer);
}

function convoItem(id, c, glow) {
  return h('button', {
    class: `convo-item${isEnded(c) ? ' gone' : ''}${c.phase === 'incoming' ? ' knock-in' : ''}`, type: 'button',
    'aria-current': String(state.active === id), 'data-peer': id,
    onclick: () => (c.phase === 'past' ? showChat(id) : openChat(id)),
  }, avatar(c.peer, 40),
  h('span', { class: 't' }, h('b', {}, whoName(c.peer), heartFor(glow)), h('small', {}, convoPreview(c))),
  c.unread ? h('span', { class: 'badge' }, c.unread) : null);
}

export function chatsPane() {
  // Knocks wait at the top: they ask for a decision, messages do not.
  const items = [...[...state.convos.entries()].filter(([id, c]) => isStarted(c) || id === state.active), ...pastConvos()]
    .sort((a, b) => (b[1].phase === 'incoming') - (a[1].phase === 'incoming') || lastTs(b[1]) - lastTs(a[1]));
  if (!items.length) return h('div', { class: 'people' }, h('div', { class: 'empty' }, t('noChats')));
  // Closeness scans every message, so it is worked out once per chat per draw.
  const glows = new Map(items.map(([id, c]) => [id, glowOf(id, c)]));

  const unreadLetters = state.letters.filter((l) => !l.read).length;
  const list = h('div', { class: 'convo-list' },
    state.letters.length ? h('button', { class: 'convo-item letters-item', type: 'button', onclick: openLetters },
      h('span', { class: 'letters-icon' }, icon('letter', 20)), h('span', { class: 't' }, h('b', {}, t('letters')), h('small', {}, state.letters[0].name)),
      unreadLetters ? h('span', { class: 'badge' }, unreadLetters) : null) : null,
    items.map(([id, c]) => convoItem(id, c, glows.get(id))));
  const shown = state.active == null ? null : state.convos.get(state.active) ?? pastConvo(state.active);
  const glow = shown ? glows.get(state.active) : null;
  return h('div', { class: 'chats', 'data-open': String(Boolean(shown)), 'data-glow': glow },
    list, shown ? convoView(state.active, shown, glow) : h('div', { class: 'convo' }, h('div', { class: 'empty', style: { margin: 'auto' } }, t('pickChat'))));
}

// redrawChatsSoon redraws the chats pane at most once a frame, so a burst
// of messages costs one redraw, not one per message.
let chatsFrame = 0;
export function redrawChatsSoon() {
  if (!chatsFrame) chatsFrame = requestAnimationFrame(() => { chatsFrame = 0; redrawChats(); });
}

// showNewMessage puts a message that did not change the chat's phase on
// screen without redrawing the chat: pictures and banners already showing
// stay as they are. Anything it cannot place exactly falls back to a redraw.
export function showNewMessage(peerId, c, m) {
  const list = $('#side .convo-list');
  const glow = glowOf(peerId, c);
  const view = $(`#side .convo[data-peer="${peerId}"]`);
  if (chatsFrame || state.side !== 'chats' || !list || (view && (view.dataset.glow ?? null) !== glow)) {
    redrawChatsSoon();
    return;
  }
  const bubbles = view?.querySelector('.bubbles');
  const atBottom = bubbles ? isNearBottom(bubbles) : false; // read layout before any write
  renderMobileTabs();
  $('#side .tabs')?.replaceWith(sideTabs());
  const row = list.querySelector(`.convo-item[data-peer="${peerId}"]`);
  row?.remove();
  const newest = list.querySelector('.convo-item:not(.knock-in):not(.letters-item)');
  list.insertBefore(convoItem(peerId, c, glow), newest);
  if (!bubbles) return;
  const mine = m.from === state.me.id;
  const prev = c.msgs[c.msgs.length - 2];
  // The new message may continue the last run: its tail and time move down.
  const prevRow = isMessage(prev) && bubbles.querySelector(`.msg[data-id="${prev.id}"]`);
  if (prevRow && (prev.from === state.me.id) === mine && m.ts - prev.ts <= GROUP_SECONDS) {
    prevRow.classList.remove('last');
    prevRow.querySelector('.stamp')?.remove();
  }
  bubbles.append(bubbleRow(m, prev, undefined, mine));
  if (atBottom || mine) bubbles.scrollTop = bubbles.scrollHeight;
}

// redrawChats brings everything that counts chats up to date, and the
// pane itself when it is the one showing, keeping the half-typed message.
function redrawChats() {
  renderMobileTabs();
  renderKnockTray();
  if (state.side !== 'chats') {
    $('#side .tabs')?.replaceWith(sideTabs()); // only the unread badge changed
    return;
  }
  const focused = document.activeElement?.id === 'dm-input';
  const draft = $('#dm-input')?.value || '';
  renderSide();
  const input = $('#dm-input');
  if (input && !input.disabled) {
    fillText(input, draft);
    if (focused) input.focus();
  }
}
