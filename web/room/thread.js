// Drift: one private chat on screen: its header with Leave, the knock
// panel or the thread of bubbles and markers, the closer bar (one
// sentence, at most one button), and the composer or the bar that
// replaces it once the chat has ended.

import { sheet, submitText, trackTyping } from '../ui/controls.js';
import { append, h, icon } from '../core/dom.js';
import { shareButton } from '../media/media.js';
import { richText } from '../ui/mentions.js';
import { avatar, messageHalo, whoName } from '../ui/person.js';
import { renderSide } from '../core/redraw.js';
import { openPhotoReport, openReport } from '../ui/report.js';
import { attachment } from '../media/attachment.js';
import { send } from '../core/socket.js';
import { state } from '../core/state.js';
import { clock } from '../core/time.js';
import { genderAge, t } from '../core/words.js';
import { isEnded, isMessage, pastConvo, takeFreshMarker } from './convos.js';
import { GROUP_SECONDS } from './feed.js';
import { declineKnock } from './knocks.js';
import { openChat } from './layout.js';
import { canLetterAfter, composeLetter } from './letters.js';
import { blockPerson, leaveAndBlock, openPerson } from './people.js';
import { guarded } from './sendguard.js';

// markerText is what a marker says, in the thread and in the chat list.
// Chats kept from before may hold "pick this up tomorrow" markers, which
// say nothing now.
export function markerText(m) {
  if (m.door) return t('doorOpen');
  if (m.ladder) return t('closeBanner');
  return '';
}

export function convoView(peerId, c) {
  const peer = c.peer;
  const meta = [genderAge(peer), t('here')].join(' · ');

  const gone = isEnded(c);
  // Leave is a word, always in the header: the way out is never hidden
  // behind an icon or a menu.
  const head = h('div', { class: `convo-head${gone ? ' gone' : ''}` },
    h('button', { class: 'icon-btn bare', type: 'button', 'aria-label': t('back'), onclick: () => { state.active = null; renderSide(); } }, icon('back')),
    h('button', { class: 'who-btn', type: 'button', onclick: () => openPerson(peerId, peer.name), 'aria-label': `${t('viewCard')}: ${peer.name}` },
      avatar(peer, 44),
      h('span', { class: 'who' }, h('b', {}, whoName(peer)), h('small', {}, c.phase === 'past' ? t('pastChat') : gone ? t('ended', { name: peer.name }) : meta))),
    h('button', { class: 'btn sm', type: 'button', 'data-key': `leave-${peerId}`, onclick: () => openLeave(peerId) }, t('leave')));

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
      h('p', {}, t('knockHelp'))));
  } else {
    c.msgs.forEach((m, i) => append(bubbles, [isMessage(m)
      ? bubbleRow(m, c.msgs[i - 1], c.msgs[i + 1], m.from === myId)
      : markerBanner(m, peer)]));
  }

  const footer = c.phase === 'past' ? pastBar(peerId)
    : c.phase === 'declined' ? endedBar(t('declined', { name: peer.name }))
      : gone ? endedBar(t('ended', { name: peer.name }), letterButton(peerId)) : dmComposer(peerId, c);
  const view = h('div', { class: 'convo', 'data-phase': c.phase, 'data-peer': peerId },
    head, c.phase === 'open' ? closerBar(peerId, c) : null,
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
        knock ? h('small', {}, clock(knock.ts)) : null)),
    knock ? h('div', { class: `knock-msg${incoming ? '' : ' mine'}` }, knock.content) : null,
    h('p', { class: 'knock-hint' }, incoming ? t('knockInHelp') : t('knockWait', { name: peer.name })),
    incoming ? h('div', { class: 'actions' },
      h('button', { class: 'btn sm', type: 'button', onclick: () => declineKnock(peerId) }, t('decline')),
      h('button', { class: 'btn sm ghost', type: 'button', onclick: () => blockPerson(peerId) }, t('blockName', { name: peer.name }))) : null);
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

// markerBanner draws a moment in the chat that is not a message, or
// nothing for a marker that says nothing now. The chat is redrawn on every
// message, so the reveal animation plays only the first time a marker from
// this visit is drawn.
function markerBanner(m, peer) {
  const text = markerText(m);
  if (!text) return null;
  const fresh = takeFreshMarker(m);
  return h('div', { class: `door-banner${fresh ? ' fresh' : ''}` }, m.door ? avatar(peer, 56) : icon('photo', 22), h('span', {}, text));
}

// closerBar is getting closer in an open chat: one sentence and at most
// one button. Close opens photos and voice notes for both, only when both
// say yes.
function closerBar(peerId, c) {
  const name = c.peer.name;
  const ask = (label) => h('button', { class: 'btn sm primary', type: 'button', onclick: () => send({ type: 'closer', user_id: peerId }) }, label);
  const bar = (sentence, button = null) => h('div', { class: `closer-bar closer-${c.ladder}`, role: 'group', 'aria-label': t('ladder') }, h('p', {}, sentence), button);
  switch (c.ladder) {
    case 'close': return bar(t('closeDone'));
    case 'asked': return bar(t('closerWaiting', { name }));
    case 'invited': return bar([h('b', {}, t('closerAsked', { name })), ' ', t('closerYes')], ask(t('closer')));
    default: return bar(t('closerFace'), ask(t('closer')));
  }
}

// endedBar replaces the composer once the chat can no longer reach anyone:
// the bar goes dark so nobody types into it.
function endedBar(text, action = null) {
  return h('div', { class: 'composer ended', role: 'status' }, icon('door', 18), h('span', {}, text), action);
}

// pastBar closes a kept chat the same way. If they are here again, a new
// knock starts a new chat: a door never reopens on its own. If not, a
// member may still have a letter to write.
function pastBar(peerId) {
  return endedBar(t('pastEnded'),
    state.online.has(peerId) ? h('button', { class: 'btn sm', type: 'button', onclick: () => openChat(peerId) }, t('knockAgain')) : letterButton(peerId));
}

// letterButton offers the one letter after a chat ended, while it may
// still be written.
function letterButton(peerId) {
  return canLetterAfter(peerId) ? h('button', { class: 'btn sm', type: 'button', onclick: () => composeLetter(peerId) }, t('letter')) : null;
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
    phase === 'open' && c.ladder === 'close' ? shareButton((m, opts = {}) => send({ type: 'dm', to: peerId, media_id: m.id, view_once: !!opts.once }), t('sendTo', { name: c.peer.name })) : null,
    input,
    h('button', { class: 'icon-btn send', type: 'submit', disabled: !canSend, 'aria-label': t('send') }, icon('send')));
  trackTyping(form, input);
  return form;
}

// openLeave is the sheet behind Leave: the way out spelled out. The white
// button blocks and ends the chat at once, with Undo for a slip; report
// sits apart below it.
function openLeave(peerId) {
  const peer = (state.convos.get(peerId) ?? pastConvo(peerId)).peer;
  const item = (label, onPick, cls = '') => h('button', { class: `sheet-item ${cls}`, type: 'button', onclick: () => { d.close(); onPick(); } }, label);
  const open = state.convos.get(peerId)?.phase === 'open';
  const letters = (open && state.me.kind === 'member' && state.online.get(peerId)?.kind === 'member') || canLetterAfter(peerId);
  const d = sheet(h('div', { class: 'dlg leave-sheet' },
    h('h3', {}, t('leaveChat')),
    h('p', { class: 'fine' }, t('leaveHelp')),
    h('button', { class: 'btn primary wide', type: 'button', onclick: () => { d.close(); leaveAndBlock(peerId); } }, t('leaveAndBlock', { name: peer.name })),
    h('div', { class: 'sheet-list' },
      letters ? item(t('letter'), () => composeLetter(peerId)) : null,
      item(t('reportName', { name: peer.name }), () => openReport('user', peerId), 'danger'),
      item(t('cancel'), () => {}, 'muted'))));
}
