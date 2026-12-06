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
import { isEnded, isMessage, isStarted, lastTs, pastConvo, pastConvos } from './convos.js';
import { GROUP_SECONDS } from './feed.js';
import { openChat, renderTabs, showChat, showView } from './layout.js';
import { openLetters } from './letters.js';
import { bubbleRow, convoView, markerText } from './thread.js';

function convoPreview(c) {
  if (c.phase === 'gone') return t('gone', { name: c.peer.name });
  if (c.phase === 'declined') return t('declined', { name: c.peer.name });
  if (c.phase === 'incoming') return `${t('knocked')}: ${c.msgs[0]?.content || ''}`;
  const last = c.msgs[c.msgs.length - 1];
  return !last ? '' : isMessage(last) ? last.content || 'Photo' : markerText(last);
}

function convoItem(id, c) {
  return h('button', {
    class: `convo-item${isEnded(c) ? ' gone' : ''}${c.phase === 'incoming' ? ' knock-in' : ''}`, type: 'button',
    'aria-current': String(state.active === id), 'data-peer': id,
    onclick: () => (c.phase === 'past' ? showChat(id) : openChat(id)),
  }, avatar(c.peer, 40),
  h('span', { class: 't' }, h('b', {}, whoName(c.peer)), h('small', {}, convoPreview(c))),
  c.unread ? h('span', { class: 'badge' }, c.unread) : null);
}

export function chatsPane() {
  // Knocks wait at the top: they ask for a decision, messages do not.
  const items = [...[...state.convos.entries()].filter(([id, c]) => isStarted(c) || id === state.active), ...pastConvos()]
    .sort((a, b) => (b[1].phase === 'incoming') - (a[1].phase === 'incoming') || lastTs(b[1]) - lastTs(a[1]));
  if (!items.length && !state.letters.length) {
    return h('div', { class: 'people' }, h('div', { class: 'empty' }, h('p', {}, t('noChats')),
      h('button', { class: 'btn primary', type: 'button', onclick: () => showView('people') }, t('goTonight'))));
  }

  const unreadLetters = state.letters.filter((l) => !l.read).length;
  const list = h('div', { class: 'convo-list' },
    state.letters.length ? h('button', { class: 'convo-item letters-item', type: 'button', onclick: openLetters },
      h('span', { class: 'letters-icon' }, icon('letter', 20)), h('span', { class: 't' }, h('b', {}, t('letters')), h('small', {}, state.letters[0].name)),
      unreadLetters ? h('span', { class: 'badge' }, unreadLetters) : null) : null,
    items.map(([id, c]) => convoItem(id, c)));
  const shown = state.active == null ? null : state.convos.get(state.active) ?? pastConvo(state.active);
  return h('div', { class: 'chats', 'data-open': String(Boolean(shown)) },
    list, shown ? convoView(state.active, shown) : h('div', { class: 'convo' }, h('div', { class: 'empty', style: { margin: 'auto' } }, t('pickChat'))));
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
  const view = $(`#side .convo[data-peer="${peerId}"]`);
  if (chatsFrame || state.side !== 'chats' || !list) {
    redrawChatsSoon();
    return;
  }
  const bubbles = view?.querySelector('.bubbles');
  const atBottom = bubbles ? wasAtBottom(bubbles) : false;
  renderTabs();
  const row = list.querySelector(`.convo-item[data-peer="${peerId}"]`);
  row?.remove();
  const newest = list.querySelector('.convo-item:not(.knock-in):not(.letters-item)');
  list.insertBefore(convoItem(peerId, c), newest);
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
  if (atBottom || mine) scrollToEndSoon(bubbles);
}

// A burst of messages (a reconnect, a fast chat) arrives in one task.
// Reading the scroll position after each appended bubble forced a fresh
// layout per message: 200 messages spent 400 ms in layout on a phone. So
// the position is read once per frame, before the first write, and the
// scroll to the end happens once, in the next frame.
let bottomRead = null; // { bubbles, atBottom } for the current frame
let scrollFrame = 0;
let scrollTarget = null;

function wasAtBottom(bubbles) {
  if (bottomRead?.bubbles !== bubbles) {
    bottomRead = { bubbles, atBottom: scrollTarget === bubbles || isNearBottom(bubbles) };
    requestAnimationFrame(() => { bottomRead = null; });
  }
  return bottomRead.atBottom;
}

function scrollToEndSoon(bubbles) {
  scrollTarget = bubbles;
  if (scrollFrame) return;
  scrollFrame = requestAnimationFrame(() => {
    scrollFrame = 0;
    scrollTarget.scrollTop = scrollTarget.scrollHeight;
    scrollTarget = null;
  });
}

// redrawChats brings everything that counts chats up to date, and the
// pane itself when it is the one showing, keeping the half-typed message.
function redrawChats() {
  renderTabs();
  if (state.side !== 'chats') return; // only the count on the tab changed
  const focused = document.activeElement?.id === 'dm-input';
  const draft = $('#dm-input')?.value || '';
  renderSide();
  const input = $('#dm-input');
  if (input && !input.disabled) {
    fillText(input, draft);
    if (focused) input.focus();
  }
}
