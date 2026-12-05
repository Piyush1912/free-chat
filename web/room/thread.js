// Drift: one private chat on screen: its header, the knock panel or the
// thread of bubbles and markers, the reveal ladder, and the composer or
// the bar that replaces it once the chat has ended.

import { fillText, sheet, submitText, trackTyping } from '../ui/controls.js';
import { append, h, icon } from '../core/dom.js';
import { mediaButtons } from '../media/media.js';
import { richText } from '../ui/mentions.js';
import { avatar, flag, messageHalo, whoName } from '../ui/person.js';
import { renderSide } from '../core/redraw.js';
import { openPhotoReport, openReport } from '../ui/report.js';
import { attachment } from '../media/attachment.js';
import { send } from '../core/socket.js';
import { state } from '../core/state.js';
import { clock } from '../core/time.js';
import { genderLabel, t } from '../core/words.js';
import { heartFor, isPromised, memoryCard, openNote, opener, promiseTomorrow, setPlain } from './closeness.js';
import { isEnded, isMessage, pastConvo, takeFreshMarker } from './convos.js';
import { GROUP_SECONDS } from './feed.js';
import { declineKnock } from './knocks.js';
import { openChat } from './layout.js';
import { composeLetter } from './letters.js';
import { blockPerson, openPerson, panicBlock } from './people.js';
import { guarded } from './sendguard.js';

// markerText is what a marker says, in the thread and in the chat list.
export function markerText(m, peer) {
  if (m.door) return t('doorOpen');
  if (m.ladder) return t('closeBanner');
  return m.tomorrow === 'me' ? t('tomorrowMine') : t('tomorrowTheirs', { name: peer.name });
}

export function convoView(peerId, c, glow) {
  const peer = c.peer;
  const meta = [genderLabel(peer.gender), peer.age, peer.location].filter(Boolean).join(' · ');

  const gone = isEnded(c);
  // Report and block live in one menu, as in every messenger: two text
  // buttons in the header crowded the name off a phone screen.
  const head = h('div', { class: `convo-head${gone ? ' gone' : ''}` },
    h('button', { class: 'icon-btn bare', type: 'button', 'aria-label': t('back'), onclick: () => { state.active = null; renderSide(); } }, icon('back')),
    h('button', { class: 'who-btn', type: 'button', onclick: () => openPerson(peerId, peer.name), 'aria-label': `${t('viewCard')}: ${peer.name}` },
      avatar(peer, 44),
      h('span', { class: 'who' }, h('b', {}, whoName(peer), ' ', flag(peer.country), heartFor(glow)), h('small', {}, c.phase === 'past' ? t('pastChat') : gone ? t('ended', { name: peer.name }) : meta))),
    h('button', { class: 'icon-btn bare panic-btn', type: 'button', 'aria-label': t('panic'), title: t('panic'), onclick: () => panicBlock(peerId) }, icon('shield')),
    h('button', { class: 'icon-btn bare', type: 'button', 'aria-label': t('more'), title: t('more'), onclick: () => openChatMenu(peerId) }, icon('more')));

  const bubbles = h('div', { class: 'bubbles', id: 'bubbles' });
  const myId = state.me.id;

  if (c.phase === 'incoming' || c.phase === 'outgoing') {
    bubbles.append(knockPanel(peerId, peer, c));
  } else if (c.phase === 'declined') {
    bubbles.append(h('div', { class: 'knock-panel' },
      avatar(peer, 96),
      h('h3', {}, t('declined', { name: peer.name })),
      h('p', {}, t('declinedHelp'))));
  } else if (c.phase === 'none') {
    bubbles.append(h('div', { class: 'knock-panel' },
      avatar(peer, 96),
      h('h3', {}, t('knockTitle', { name: peer.name })),
      peer.about ? h('div', { class: 'knock-quote' }, peer.about) : null,
      memoryCard(peer),
      h('p', {}, t('knockHelp'))));
  } else {
    if (c.phase === 'open') append(bubbles, [memoryCard(peer)]);
    c.msgs.forEach((m, i) => bubbles.append(isMessage(m)
      ? bubbleRow(m, c.msgs[i - 1], c.msgs[i + 1], m.from === myId)
      : markerBanner(m, peerId, peer)));
  }

  const footer = c.phase === 'past' ? pastBar(peerId)
    : c.phase === 'declined' ? endedBar(t('declined', { name: peer.name }))
      : gone ? endedBar(t('ended', { name: peer.name })) : dmComposer(peerId, c);
  const view = h('div', { class: 'convo', 'data-phase': c.phase, 'data-glow': glow, 'data-peer': peerId },
    head, c.phase === 'open' ? ladderBar(peerId, c) : null,
    h('div', { class: 'bubbles-wrap', 'data-curtain': t('curtain') }, bubbles), footer);
  setTimeout(() => { bubbles.scrollTop = bubbles.scrollHeight; });
  return view;
}

// bubbleRow is one private message. The report button sits beside the
// bubble, outside it, so it never covers the text; runs of messages from
// one side share a tail like Instagram and WhatsApp, and the last of a run
// carries the time.
// knockPanel shows a waiting knock. The message is the thing to answer,
// so it is drawn as a chat bubble and everything else stays small around
// it: who sent it and when above, one line of help and the way out below.
function knockPanel(peerId, peer, c) {
  const incoming = c.phase === 'incoming';
  const knock = c.msgs[0];
  return h('div', { class: 'knock-panel waiting' },
    h('div', { class: 'knock-from' },
      avatar(peer, 56),
      h('div', {},
        h('b', {}, incoming ? t('knockIn', { name: peer.name }) : t('knockSentTo', { name: peer.name })),
        knock ? h('small', {}, clock(knock.ts)) : null,
        memoryLine(peer))),
    knock ? h('div', { class: `knock-msg${incoming ? '' : ' mine'}` }, knock.content) : null,
    h('p', { class: 'knock-hint' }, incoming ? t('knockInHelp') : t('knockWait', { name: peer.name })),
    incoming ? h('div', { class: 'actions' },
      h('button', { class: 'btn sm', type: 'button', onclick: () => declineKnock(peerId) }, t('decline')),
      h('button', { class: 'btn sm ghost', type: 'button', onclick: () => blockPerson(peerId) }, t('blockName', { name: peer.name }))) : null);
}

// memoryLine is memoryCard reduced to one quiet line for the knock header.
function memoryLine(peer) {
  const card = memoryCard(peer);
  card?.classList.add('memory-line');
  return card;
}

export function bubbleRow(m, prev, next, mine) {
  const sameSide = (o) => isMessage(o) && (o.from === state.me?.id) === mine;
  const first = !sameSide(prev);
  const last = !sameSide(next) || next.ts - m.ts > GROUP_SECONDS;
  const sender = mine ? state.me : state.convos.get(m.from)?.peer ?? state.online.get(m.from);
  return h('div', { class: `msg${mine ? ' mine' : ''}${first ? ' first' : ''}${last ? ' last' : ''}`, 'data-id': m.id, 'data-halo': messageHalo(sender) },
    h('div', { class: `bubble${m.content ? '' : ' media-only'}` }, m.content ? richText(m.content) : null, m.image ? attachment(m.image, { id: m.id, mine, held: !mine, onReport: mine ? null : () => openPhotoReport(m.image, m.id) }) : null),
    mine ? null : h('button', { class: 'icon-btn bare msg-act', type: 'button', 'aria-label': t('report'), title: t('report'), onclick: () => openReport('message', m.id) }, icon('flag', 14)),
    last ? h('span', { class: 'stamp' }, clock(m.ts)) : null);
}

// markerBanner draws a moment in the chat that is not a message. The chat
// is redrawn on every message, so the reveal animation plays only the first
// time a marker from this visit is drawn.
function markerBanner(m, peerId, peer) {
  const theirPromise = m.tomorrow === 'them' && !isPromised(peerId) && state.convos.get(peerId)?.phase === 'open';
  const fresh = takeFreshMarker(m);
  return h('div', { class: `door-banner${fresh ? ' fresh' : ''}` }, m.door ? avatar(peer, 56) : icon(m.ladder ? 'photo' : 'heart', 22),
    h('span', {}, markerText(m, peer)),
    theirPromise ? h('button', { class: 'btn sm', type: 'button', onclick: () => promiseTomorrow(peerId) }, t('meToo')) : null);
}

// ladderBar is the reveal ladder of an open chat: face, then talk, then
// photos once both people choose to get closer.
function ladderBar(peerId, c) {
  const step = (label, done) => h('span', { class: `step${done ? ' done' : ''}` }, label);
  const action = c.ladder === 'close' ? h('span', { class: 'ladder-note' }, t('closeDone'))
    : c.ladder === 'asked' ? h('span', { class: 'ladder-note' }, t('closerWaiting', { name: c.peer.name }))
      : h('button', { class: 'btn sm primary', type: 'button', onclick: () => send({ type: 'closer', user_id: peerId }) },
        c.ladder === 'invited' ? t('closerAccept') : t('closer'));
  return h('div', { class: 'ladder', role: 'group', 'aria-label': t('ladder') },
    h('span', { class: 'steps' }, step(t('stepFace'), true), step(t('stepTalk'), true), step(t('stepPhotos'), c.ladder === 'close')),
    c.ladder === 'invited' ? h('span', { class: 'ladder-note' }, t('closerAsked', { name: c.peer.name })) : null,
    action);
}

// endedBar replaces the composer once the chat can no longer reach anyone:
// the bar goes dark so nobody types into it.
function endedBar(text, action = null) {
  return h('div', { class: 'composer ended', role: 'status' }, icon('door', 18), h('span', {}, text), action);
}

// pastBar closes a kept chat the same way. If they are here again, a new
// knock starts a new chat: a door never reopens on its own.
function pastBar(peerId) {
  return endedBar(t('pastEnded'),
    state.online.has(peerId) ? h('button', { class: 'btn sm', type: 'button', onclick: () => openChat(peerId) }, t('knockAgain')) : null);
}

function dmComposer(peerId, c) {
  const phase = c.phase;
  const canSend = phase !== 'outgoing';
  const input = h('input', {
    class: 'input', id: 'dm-input', maxlength: 1000, autocomplete: 'off', disabled: !canSend,
    placeholder: { none: t('knockPh'), incoming: t('replyPh'), outgoing: t('knockSent') }[phase] ?? t('msgPh'), 'aria-label': t('msgPh'),
  });
  const form = h('form', { class: 'composer', onsubmit: submitText(input, guarded(`dm${peerId}`, (content) => send({ type: 'dm', to: peerId, content }))) },
    // A knock must be words; photos and GIFs wait until both get closer.
    phase === 'open' && c.ladder === 'close' ? mediaButtons('dm', (m, opts = {}) => send({ type: 'dm', to: peerId, media_id: m.id, view_once: !!opts.once }), t('sendTo', { name: c.peer.name })) : null,
    canSend ? h('button', {
      class: 'icon-btn bare', type: 'button', title: t('opener'), 'aria-label': t('opener'),
      onclick: () => {
        fillText(input, opener(c.peer, Date.now()));
        input.focus();
      },
    }, icon('spark')) : null,
    input,
    h('button', { class: 'icon-btn send', type: 'submit', disabled: !canSend, 'aria-label': t('send') }, icon('send')));
  trackTyping(form, input);
  return form;
}

// openChatMenu is the sheet behind a chat's "more" button.
function openChatMenu(peerId) {
  const peer = (state.convos.get(peerId) ?? pastConvo(peerId)).peer;
  const item = (label, onPick, cls = '') => h('button', { class: `sheet-item ${cls}`, type: 'button', onclick: () => { d.close(); onPick(); } }, label);
  const open = state.convos.get(peerId)?.phase === 'open';
  const letters = open && state.me.kind === 'member' && state.online.get(peerId)?.kind === 'member';
  const d = sheet(h('div', { class: 'sheet-list' },
    h('div', { class: 'sheet-head' }, avatar(peer, 36), whoName(peer, 'b')),
    state.online.has(peerId) ? item(t('viewCard'), () => openPerson(peerId, peer.name)) : null,
    open && !isPromised(peerId) ? item(t('tomorrow'), () => promiseTomorrow(peerId)) : null,
    letters ? item(t('letter'), () => composeLetter(peerId)) : null,
    item(t('selfNote'), () => openNote(peer)),
    open ? item(state.plain ? t('glowOn') : t('plain'), () => setPlain(!state.plain)) : null,
    item(t('report'), () => openReport('user', peerId), 'danger'),
    item(t('block'), () => blockPerson(peerId), 'danger'),
    item(t('close'), () => {}, 'muted')));
}
