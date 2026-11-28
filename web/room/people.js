// Drift: the people pane and a person's card sheet. The pane is built once
// and then kept: a presence event changes one card (refreshPerson), not
// all of them. Blocking lives here too: it starts from a person and
// removes them from every pane.

import { sendBlock } from '../ui/blocks.js';
import { dialog } from '../ui/controls.js';
import { $, h, icon, toast, whenIdle } from '../core/dom.js';
import { forgetMentionNames } from '../ui/mentions.js';
import { banUser, kickUser, muteUser } from '../desk/moderation.js';
import { flag, pictureStyle, staffBadge, staffRole, whoName } from '../ui/person.js';
import { renderSide } from '../core/redraw.js';
import { openReport } from '../ui/report.js';
import { isStaff, onlineByArrival, state } from '../core/state.js';
import { hereFor } from '../core/time.js';
import { STAFF_ROLES, genderLabel, t } from '../core/words.js';
import { isPromised } from './closeness.js';
import { isStarted, saveArchive } from './convos.js';
import { isPeopleShowing, mentionInRoom, openChat, refreshCounts } from './layout.js';

const MINUTE_MS = 60000;

// peopleCards maps id -> card element in the pane on screen; peopleStale
// marks changes made while the pane was hidden.
const peopleCards = new Map();
let peopleStale = false;

// A big room has thousands of cards, and building them all at once froze
// a phone for most of a second. The pane builds the first screenful at
// once and the rest in slices while the browser is idle. A slice works
// for about one frame (SLICE_MS). Smaller slices cost more in total:
// after every slice the browser lays out the whole grid again.
// peopleQueue holds the ids still to build, in the order they are listed;
// a card is built from state when its turn comes, so it is never stale.
const FIRST_CARDS = 60;
const SLICE_MS = 16;
const FILL_SLICE = 200;
const peopleQueue = new Set();
let peopleStrip = null;
let queueTask = false;

export function peoplePane() {
  const wrap = h('div', { class: 'people' });
  const people = onlineByArrival();
  peopleCards.clear();
  peopleQueue.clear();
  peopleStale = false;
  if (!people.length) {
    peopleStrip = null;
    wrap.append(h('div', { class: 'empty' }, t('nobody')));
    return wrap;
  }
  for (const card of people) peopleQueue.add(card.id);
  peopleStrip = h('div', { class: 'strip' });
  appendQueuedCards((built) => built === FIRST_CARDS);
  wrap.append(peopleStrip,
    // The DB-IP Lite licence (CC BY 4.0) asks for this link wherever its
    // countries are shown, which is the flags on these cards.
    h('p', { class: 'fine credit' }, h('a', { href: 'https://db-ip.com', rel: 'noopener' }, 'IP Geolocation by DB-IP')));
  return wrap;
}

// appendQueuedCards builds queued cards until isEnough(count built) says
// stop, adds them in one DOM write, and leaves the rest for idle time.
function appendQueuedCards(isEnough) {
  const built = [];
  for (const id of peopleQueue) {
    if (isEnough(built.length)) break;
    peopleQueue.delete(id);
    const card = state.online.get(id);
    if (!card) continue;
    const el = personCard(card);
    peopleCards.set(id, el);
    built.push(el);
  }
  peopleStrip.append(...built);
  if (peopleQueue.size && !queueTask) {
    queueTask = true;
    whenIdle(appendQueuedSlice);
  }
}

// appendQueuedSlice is one idle step. A pane that was replaced in the
// meantime is dropped: the pane on screen has its own queue.
function appendQueuedSlice() {
  queueTask = false;
  if (!peopleStrip?.isConnected) {
    peopleQueue.clear();
    return;
  }
  const end = performance.now() + SLICE_MS;
  appendQueuedCards(() => performance.now() > end);
}

// fillPeopleTo builds queued cards until the pane is tall enough to show
// scrollTop, so a rebuilt pane can keep the reader where they were.
export function fillPeopleTo(pane, scrollTop) {
  while (peopleQueue.size && pane.scrollHeight < scrollTop + pane.clientHeight) {
    appendQueuedCards((built) => built === FILL_SLICE);
  }
}

// markPeopleStale asks for one rebuild of the pane the next time it shows,
// after a change too wide for refreshPerson (a reconnect's new room).
export function markPeopleStale() {
  peopleStale = true;
}

// hasStalePeople: the pane missed changes and is on screen again.
export const hasStalePeople = () => peopleStale && isPeopleShowing();

// refreshPerson brings one person's card in line with state: a join adds
// it (people are listed by arrival, so at the end), a leave removes it, any
// other change redraws just that card. While the pane is hidden it only
// marks the pane for one rebuild when it is shown again.
export function refreshPerson(id) {
  if (!isPeopleShowing()) {
    peopleStale = true;
    return;
  }
  const strip = $('#side .strip');
  const card = state.online.get(id);
  const old = peopleCards.get(id);
  const listed = !!old || peopleQueue.has(id);
  if (!strip || (!card && listed && peopleCards.size + peopleQueue.size === 1)) {
    renderSide(); // first person in, or last one out: the pane changes shape
    return;
  }
  if (!card) {
    old?.remove();
    peopleCards.delete(id);
    peopleQueue.delete(id);
    return;
  }
  if (!old && peopleQueue.size) {
    peopleQueue.add(id); // still queued, or a join that lines up behind the queue
    return;
  }
  const el = personCard(card);
  peopleCards.set(id, el);
  if (old) old.replaceWith(el);
  else strip.append(el);
}

// startHerePills ticks the "here 5m" pills once a minute, in place.
export function startHerePills() {
  setInterval(() => {
    if (!isPeopleShowing()) return;
    for (const [id, el] of peopleCards) {
      const pill = el.querySelector('.pill.here');
      const card = state.online.get(id);
      if (pill && card) pill.textContent = hereFor(card.online_since);
    }
  }, MINUTE_MS);
}

// tagRow always renders, empty or not, so cards in a row line up.
const tagRow = (tags) => h('span', { class: 'tag-row' }, (tags || []).map((tag) => h('span', { class: 'tag-chip small' }, tag)));

// cardPicture is how a card shows someone: presence never carries a photo,
// so the photo comes from the chat where both chose to get closer.
const cardPicture = (card, c) => pictureStyle({ ...card, photo_url: c?.peer.photo_url });

// knockLabel names the button that leads to a chat with someone.
const knockLabel = (c) => (c && isStarted(c) ? t('open') : t('knock'));

// knockRefusal is why their knock setting turns me away, or '' when I may
// knock. It mirrors the server's check, so nobody writes a knock that
// bounces. A chat already started needs no knock.
function knockRefusal(card, c) {
  if (c && isStarted(c)) return '';
  if (card.knocks_from === 'nobody') return t('noKnocks');
  if (card.knocks_from === 'members' && state.me?.kind !== 'member') return t('membersKnock');
  return '';
}

// knockButton leads to a chat with someone. When their setting turns me
// away it stays in place, off, and its label says why.
function knockButton(card, c, cls, onclick, key = null) {
  const refusal = knockRefusal(card, c);
  if (refusal) {
    return h('button', { class: `${cls} knock-off`, type: 'button', 'data-key': key, disabled: true, 'aria-disabled': 'true', title: refusal }, refusal);
  }
  return h('button', { class: cls, type: 'button', 'data-key': key, onclick }, knockLabel(c));
}

function personCard(card) {
  const c = state.convos.get(card.id);
  const promised = isPromised(card.id);
  const role = staffRole(card);
  return h('div', { class: 'pcard', 'data-aura': card.aura || null },
    h('button', {
      type: 'button', class: 'photo', 'aria-label': role ? `${card.name}, ${STAFF_ROLES[role]}` : card.name, 'data-key': `card-${card.id}`, onclick: () => openPerson(card.id),
      style: { ...cardPicture(card, c), border: 'none', width: '100%', cursor: 'pointer' },
    },
      h('span', { class: 'pill here' }, hereFor(card.online_since)),
      role ? staffBadge(role, 'pill staff') : null,
      card.has_photo && !c?.peer.photo_url ? h('span', { class: 'pill', title: 'Has a photo you will see once you both get closer' }, icon('photo', 14)) : null,
      promised ? h('span', { class: 'pill promise', title: t('tomorrowMine') }, icon('heart', 12), t('pickUp')) : null),
    h('div', { class: 'info' },
      h('span', { class: 'name' }, h('span', {}, whoName(card, 'span', {}, { badge: false }), `, ${card.age}`), flag(card.country)),
      h('span', { class: 'sub' }, card.about || [genderLabel(card.gender), card.location].filter(Boolean).join(' · ')),
      tagRow(card.tags),
      knockButton(card, c, 'btn outline sm', () => openChat(card.id), `knock-${card.id}`)));
}

// openPerson shows someone's card in a sheet, with what you can do with
// them; staff also get the moderation buttons.
export function openPerson(id, fallbackName) {
  const card = state.online.get(id);
  if (!card) { toast(`${fallbackName || 'They'} left.`); return; }
  const c = state.convos.get(id);
  const facts = [genderLabel(c?.peer.gender || card.gender), card.age, ...(card.tags || []), card.location, hereFor(card.online_since)].filter(Boolean);
  // closing runs an action once the sheet is out of the way.
  const closing = (run) => () => { d.close(); run(); };

  const modBox = isStaff() && card.role === 'user' && h('div', { class: 'mod-box' },
    h('b', {}, t('desk')),
    h('div', { class: 'actions', style: { justifyContent: 'flex-start' } },
      h('button', { class: 'btn sm', type: 'button', onclick: closing(() => kickUser(card)) }, t('kick')),
      h('button', { class: 'btn sm', type: 'button', onclick: closing(() => muteUser(card)) }, t('mute30')),
      h('button', { class: 'btn sm danger', type: 'button', onclick: closing(() => banUser(card, { ip: false, reason: 'from card' })) }, t('ban24')),
      h('button', { class: 'btn sm danger', type: 'button', onclick: closing(() => banUser(card, { ip: true, reason: 'from card' })) }, t('banIP'))));

  const d = dialog(h('div', { class: 'dlg' },
    h('div', { class: 'sheet-photo', 'data-aura': card.aura || null, style: cardPicture(card, c) }),
    c?.peer.photo_url && c.peer.photo_id
      ? h('button', { class: 'btn sm ghost sheet-report', type: 'button', 'data-key': `report-photo-${id}`, onclick: closing(() => openReport('media', c.peer.photo_id)) }, icon('flag', 14), t('reportPhoto'))
      : null,
    h('h3', {}, whoName(card), ' ', flag(card.country)),
    card.about ? h('p', { style: { margin: 0, lineHeight: 1.5, color: 'var(--text-2)' } }, card.about) : null,
    h('div', { class: 'facts' }, facts.map((f) => h('span', { class: 'fact' }, f))),
    h('div', { class: 'actions' },
      h('button', { class: 'btn ghost', type: 'button', onclick: closing(() => openReport('user', id)) }, t('report')),
      h('button', { class: 'btn', type: 'button', onclick: closing(() => blockPerson(id)) }, t('block')),
      h('button', { class: 'btn', type: 'button', onclick: closing(() => mentionInRoom(card.name)) }, icon('at', 16), t('mention')),
      knockButton(card, c, 'btn primary', closing(() => openChat(id)))),
    modBox));
}

// blockPerson tells the server and forgets them here: their chat, its
// kept copy, and their card. Their name stays in the blocked list, the
// way back if it was a mistake.
export function blockPerson(peerId) {
  const name = state.online.get(peerId)?.name ?? state.convos.get(peerId)?.peer.name ?? state.archive.get(peerId)?.peer.name ?? '?';
  if (!sendBlock({ id: peerId, name })) return;
  state.convos.delete(peerId);
  state.archive.delete(peerId);
  saveArchive();
  state.online.delete(peerId);
  if (state.active === peerId) state.active = null;
  forgetMentionNames();
  toast(t('blocked'));
  renderSide();
  refreshCounts();
}
