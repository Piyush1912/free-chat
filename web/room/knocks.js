// Drift: the knock tray. A knock asks for a decision, so it waits in a
// card under the top bar until it is answered, declined or put off, rather
// than in a toast that disappears (docs/chat-states.md).

import { $, h, icon } from '../core/dom.js';
import { avatar, whoName } from '../ui/person.js';
import { send } from '../core/socket.js';
import { state } from '../core/state.js';
import { t } from '../core/words.js';
import { isSideShowing, isViewing, openChat, showView } from './layout.js';

// The tray stacks at most this many faces, however many knocks wait.
const TRAY_FACES = 3;

// knockOrder is a knock's place in time. Knock times are whole seconds, so
// two knocks in one second tie; message ids grow with time and never tie.
const knockOrder = (c) => c.msgs[0]?.id ?? 0;

// declineKnock turns down a knock. The server confirms with door_closed,
// which moves the chat; the knocker cannot knock again this visit.
export function declineKnock(peerId) {
  send({ type: 'decline', user_id: peerId });
}

// renderKnockTray shows knocks waiting for an answer under the top bar, on
// the side of the Chats tab, clear of both composers. However many arrive,
// it is one card: a burst of knocks must not bury the screen. It stays
// until the knocks are answered, declined or put off with Later, and hides
// while the Chats list is showing, where knocks already head the list.
export function renderKnockTray() {
  const tray = $('#knocks');
  if (!tray) return;
  const waiting = [...state.convos].filter(([id, c]) => c.phase === 'incoming' && !c.knockSeen && !isViewing(id))
    .sort((a, b) => knockOrder(b[1]) - knockOrder(a[1]));
  tray.replaceChildren(...(waiting.length && !isSideShowing('chats') ? [knockCard(waiting)] : []));
}

// knockCard sums up the waiting knocks, newest first. Later puts away all
// of them; only a new knock brings the card back.
function knockCard(waiting) {
  const [newestId, newest] = waiting[0];
  const later = () => {
    for (const [, c] of waiting) c.knockSeen = true;
    renderKnockTray();
  };
  const many = waiting.length > 1;
  const quote = newest.msgs[0]?.content || '';
  return h('div', { class: 'knock-card', role: 'status' },
    h('span', { class: 'face-stack' }, waiting.slice(0, TRAY_FACES).map(([, c]) => avatar(c.peer, 40))),
    h('div', { class: 't' },
      h('b', {}, many ? t('knocksWaiting', { n: waiting.length }) : [whoName(newest.peer), ' ', t('knockedAfterName')]),
      h('small', {}, many ? `${newest.peer.name}: ${quote}` : quote)),
    h('div', { class: 'acts' },
      h('button', { class: 'icon-btn bare', type: 'button', 'aria-label': t('later'), title: t('later'), onclick: later }, icon('x', 16)),
      many
        ? h('button', { class: 'btn sm', type: 'button', onclick: () => showView('chats') }, t('seeAll'))
        : h('button', { class: 'btn sm', type: 'button', onclick: () => declineKnock(newestId) }, t('decline')),
      h('button', { class: 'btn sm primary', type: 'button', onclick: () => openChat(newestId) }, many ? t('answerNewest') : t('answer'))));
}
