// Drift: Tonight, the home tab: who can knock on you, then the people in
// your city as big mask cards with one button each, and the country below
// when the city is quiet (room/tonight.js has the rules). The pane is
// built once and then kept: a presence event changes one card
// (refreshPerson), not all of them. Blocking lives here too: it starts
// from a person and removes them from every pane.

import { sendBlock, sendUnblock } from '../ui/blocks.js';
import { dialog } from '../ui/controls.js';
import { $, h, toast, whenIdle } from '../core/dom.js';
import { forgetMentionNames } from '../ui/mentions.js';
import { banUser, kickUser, muteUser } from '../desk/moderation.js';
import { pictureStyle, staffBadge, staffRole, whoName } from '../ui/person.js';
import { reachBar } from '../ui/reach.js';
import { renderSide } from '../core/redraw.js';
import { openReport } from '../ui/report.js';
import { isStaff, state } from '../core/state.js';
import { STAFF_ROLES, genderAge, genderLabel, t } from '../core/words.js';
import { isStarted, saveArchive } from './convos.js';
import { isPeopleShowing, openChat, refreshCounts } from './layout.js';
import { QUIET, busyHours, hereCount, tonightList, whereIAm } from './tonight.js';
import { countTap } from '../core/events.js';

// peopleCards maps id -> card element in the pane on screen; peopleStale
// marks changes made while the pane was hidden.
const peopleCards = new Map();
let peopleStale = false;

// A big city has thousands of cards, and building them all at once froze
// a phone for most of a second. The pane builds the first screenful at
// once and the rest in slices while the browser is idle. A slice works
// for about one frame (SLICE_MS). Smaller slices cost more in total:
// after every slice the browser lays out the whole grid again.
// peopleQueue maps the ids still to build to their section, in the order
// they are listed; a card is built from state when its turn comes, so it
// is never stale.
const FIRST_CARDS = 60;
const SLICE_MS = 16;
const FILL_SLICE = 200;
const peopleQueue = new Map();
let queueTask = false;

// layout is the pane on screen: where I am, whether cards carry a city,
// which sections it shows (empty ones too), whether the city is quiet,
// and each non-empty section's strip by key.
let layout = { where: whereIAm([], ''), hasCities: false, keys: [], quiet: true, strips: new Map() };

const isRefused = (card) => knockRefusal(card, state.convos.get(card.id)) !== '';

// currentList is what Tonight lists right now, from state.
const currentList = () => tonightList([...state.online.values()], whereIAm(state.places, state.me?.country),
  { isRefused, showHidden: isStaff() });

// hereNowCount counts me too: "3 here now" with two others in the place.
const hereNowCount = () => hereCount([...state.online.values()], whereIAm(state.places, state.me?.country), isStaff());

// refreshHereCount puts the count on Tonight up to date. Presence comes in
// bursts and the count reads everyone, so it runs at most once a frame.
let countFrame = 0;
export function refreshHereCount() {
  if (countFrame) return;
  countFrame = requestAnimationFrame(() => {
    countFrame = 0;
    const here = $('#here-count');
    if (here) here.textContent = t('hereNowN', { n: hereNowCount() });
  });
}

// sectionTitle heads a section below the first.
function sectionTitle(key, where) {
  if (key === 'country') return t('alsoUp', { place: where.countryName });
  return t('everyoneOnline');
}

// busyLine says when the place is busiest, only from real counts: the
// server sends busy once it has a week of them.
function busyLine() {
  const busy = busyHours(state.busy, state.places, Date.now());
  return busy ? h('p', { class: 'busy-line' }, t('busiest', busy)) : null;
}

export function peoplePane() {
  peopleCards.clear();
  peopleQueue.clear();
  peopleStale = false;
  const where = whereIAm(state.places, state.me?.country);
  const { place, sections } = currentList();
  layout = {
    where, hasCities: Boolean(where.city) && place === where.city, keys: sections.map((x) => x.key),
    quiet: sections[0].people.length < QUIET, strips: new Map(),
  };
  const count = hereNowCount();
  const wrap = h('div', { class: 'people tonight', onclick: onTonightClick },
    reachBar(() => renderSide()),
    h('div', { class: 'tonight-head' },
      h('h2', {}, place ? t('tonightIn', { place }) : t('tonight')),
      h('span', { class: 'live-dot', id: 'here-count' }, t('hereNowN', { n: count }))),
    busyLine());
  sections.forEach((section, i) => {
    if (i > 0) wrap.append(h('h3', { class: 'section-title' }, sectionTitle(section.key, where)));
    if (!section.people.length) {
      wrap.append(h('p', { class: 'empty' }, place && i === 0 && sections.length > 1 ? t('quietIn', { place }) : t('nobodyTonight')));
      return;
    }
    const strip = h('div', { class: 'strip', 'data-section': section.key });
    layout.strips.set(section.key, strip);
    for (const card of section.people) peopleQueue.set(card.id, section.key);
    wrap.append(strip);
  });
  appendQueuedCards((built) => built === FIRST_CARDS);
  return wrap;
}

// appendQueuedCards builds queued cards until isEnough(count built) says
// stop, adds them to their sections, and leaves the rest for idle time.
function appendQueuedCards(isEnough) {
  let built = 0;
  for (const [id, key] of peopleQueue) {
    if (isEnough(built)) break;
    peopleQueue.delete(id);
    const card = state.online.get(id);
    const strip = layout.strips.get(key);
    if (!card || !strip) continue;
    const el = personCard(card);
    peopleCards.set(id, el);
    strip.append(el);
    built++;
  }
  if (peopleQueue.size && !queueTask) {
    queueTask = true;
    whenIdle(appendQueuedSlice);
  }
}

// appendQueuedSlice is one idle step. A pane that was replaced in the
// meantime is dropped: the pane on screen has its own queue.
function appendQueuedSlice() {
  queueTask = false;
  const anyStrip = layout.strips.values().next().value;
  if (!anyStrip?.isConnected) {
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

// sectionFor is the section a card belongs in on the pane on screen, or
// null when it is not listed there. It mirrors tonightList for one card,
// so a presence event costs no pass over everyone. A section that was
// empty when the pane was built has no strip; refreshPerson rebuilds then.
function sectionFor(card) {
  if (!card || (card.knocks_from === 'nobody' && !isStaff())) return null;
  const { where, hasCities, keys, quiet } = layout;
  const shown = (key) => (keys.includes(key) ? key : null);
  if (keys.length === 1 && keys[0] === 'all') return 'all';
  if (hasCities && card.city === where.city) return 'city';
  if (hasCities && card.country === where.country) return quiet ? 'country' : null;
  if (!hasCities && card.country === where.country) return 'city';
  return shown('all');
}

// refreshPerson brings one person's card in line with state: a join adds
// it on top of its section (newest first; people who turn me away go to
// the end), a leave or a move out of the section removes it, any other
// change redraws just that card. A change the pane has no place for (the
// first card in an empty section) rebuilds the pane. While the pane is
// hidden it only marks the pane for one rebuild when it shows.
export function refreshPerson(id) {
  if (!isPeopleShowing()) {
    peopleStale = true;
    return;
  }
  const card = state.online.get(id);
  const key = sectionFor(card);
  const old = peopleCards.get(id);
  const oldKey = old?.parentElement?.dataset.section ?? peopleQueue.get(id);
  if (oldKey && oldKey === key) {
    if (old) {
      const el = personCard(card);
      peopleCards.set(id, el);
      old.replaceWith(el);
    }
    return;
  }
  const oldStrip = old?.parentElement;
  old?.remove();
  peopleCards.delete(id);
  peopleQueue.delete(id);
  // The last card out of a section changes the pane's shape: an empty
  // section says so in words, so the pane is built again.
  if (oldKey && !oldStrip?.children.length && ![...peopleQueue.values()].includes(oldKey)) {
    renderSide();
    return;
  }
  if (!key) return;
  const strip = layout.strips.get(key);
  if (!strip) {
    renderSide();
    return;
  }
  if (isRefused(card) && [...peopleQueue.values()].includes(key)) {
    peopleQueue.set(id, key); // built in its turn, at the end
    return;
  }
  const el = personCard(card);
  peopleCards.set(id, el);
  if (isRefused(card)) strip.append(el);
  else strip.prepend(el);
}

// cardPicture is how a card shows someone: presence never carries a photo,
// so the photo comes from the chat where both chose to get closer.
const cardPicture = (card, c) => pictureStyle({ ...card, photo_url: c?.peer.photo_url });

// knockLabel names the button that leads to a chat with someone.
const knockLabel = (c) => (c && isStarted(c) ? t('open') : t('knock'));

// knockRefusal is why their knock setting turns me away, or '' when I may
// knock. It mirrors the server's check, so nobody writes a knock that
// bounces. A chat already started needs no knock. "Only women" and "Only
// men" go by the gender I signed up with, which the server checks too.
function knockRefusal(card, c) {
  if (c && isStarted(c)) return '';
  const mine = state.me?.gender;
  switch (card.knocks_from) {
    case 'nobody': return t('noKnocks');
    case 'members': return state.me?.kind === 'member' ? '' : t('membersKnock');
    case 'women': return mine === 'female' ? '' : t('womenKnock');
    case 'men': return mine === 'male' ? '' : t('menKnock');
    default: return '';
  }
}

// knockButton leads to a chat with someone. When their setting turns me
// away it stays in place, off, and its label says why.
// onclick may be null when a listener further up handles the press (the
// Tonight list, see onTonightClick); data-act says what the press does.
function knockButton(card, c, cls, onclick, key = null) {
  const refusal = knockRefusal(card, c);
  if (refusal) {
    return h('button', { class: `${cls} knock-off`, type: 'button', 'data-key': key, disabled: true, 'aria-disabled': 'true', title: refusal }, refusal);
  }
  return h('button', { class: cls, type: 'button', 'data-key': key, 'data-act': 'knock', onclick }, knockLabel(c));
}

// onTonightClick is the one click listener for every card on Tonight. With
// thousands online, one listener on the list instead of two per card makes
// building the list cheaper; each button says what it does in data-act.
function onTonightClick(e) {
  const button = e.target.closest('button[data-act]');
  const id = Number(button?.closest('.pcard')?.dataset.person);
  if (!id || button.disabled) return;
  if (button.dataset.act === 'open') openPerson(id);
  else openChat(id);
}

// personCard is one person on Tonight: the mask, the name, "Woman, 29",
// their one line and one button. Nothing else: tags and the rest are on
// the card sheet.
function personCard(card) {
  const c = state.convos.get(card.id);
  const role = staffRole(card);
  return h('div', { class: 'pcard', 'data-person': card.id },
    h('button', {
      type: 'button', class: 'photo', 'aria-label': role ? `${card.name}, ${STAFF_ROLES[role]}` : card.name, 'data-key': `card-${card.id}`, 'data-act': 'open',
      style: cardPicture(card, c),
    }, role ? staffBadge(role, 'pill staff') : null),
    h('div', { class: 'info' },
      h('span', { class: 'name' }, whoName(card, 'span', {}, { badge: false })),
      h('span', { class: 'sub' }, genderAge(card)),
      card.about ? h('span', { class: 'about' }, card.about) : null,
      knockButton(card, c, 'btn sm', null, `knock-${card.id}`)));
}

// openPerson shows someone's card in a sheet: one white Knock, and Block
// and Report quiet below it, never beside it. Staff also get the
// moderation buttons.
export function openPerson(id, fallbackName) {
  countTap('card_open');
  const card = state.online.get(id);
  if (!card) { toast(`${fallbackName || 'They'} left.`); return; }
  const c = state.convos.get(id);
  const facts = [genderLabel(c?.peer.gender || card.gender) && genderAge({ ...card, gender: c?.peer.gender || card.gender }), card.city, card.kind === 'member' ? 'member' : ''].filter(Boolean);
  // closing runs an action once the sheet is out of the way.
  const closing = (run) => () => { d.close(); run(); };

  const modBox = isStaff() && card.role === 'user' && h('div', { class: 'mod-box' },
    h('b', {}, t('desk')),
    h('div', { class: 'actions', style: { justifyContent: 'flex-start' } },
      h('button', { class: 'btn sm', type: 'button', onclick: closing(() => kickUser(card)) }, t('kick')),
      h('button', { class: 'btn sm', type: 'button', onclick: closing(() => muteUser(card)) }, t('mute30')),
      h('button', { class: 'btn sm danger', type: 'button', onclick: closing(() => banUser(card, { ip: false, reason: 'from card' })) }, t('ban24')),
      h('button', { class: 'btn sm danger', type: 'button', onclick: closing(() => banUser(card, { ip: true, reason: 'from card' })) }, t('banIP'))));

  const d = dialog(h('div', { class: 'dlg person-sheet' },
    h('div', { class: 'sheet-photo', style: cardPicture(card, c) }),
    h('h3', {}, whoName(card)),
    h('p', { class: 'facts-line' }, facts.join(' · ')),
    card.about ? h('p', { class: 'about' }, card.about) : null,
    card.tags?.length ? h('p', { class: 'fine' }, card.tags.join(', ')) : null,
    knockButton(card, c, 'btn primary wide', closing(() => openChat(id))),
    h('div', { class: 'quiet-actions' },
      h('button', { class: 'btn ghost sm', type: 'button', onclick: closing(() => blockPerson(id)) }, t('blockName', { name: card.name })),
      h('button', { class: 'btn ghost sm', type: 'button', onclick: closing(() => openReport('user', id)) }, t('reportName', { name: card.name })),
      c?.peer.photo_url && c.peer.photo_id
        ? h('button', { class: 'btn ghost sm', type: 'button', 'data-key': `report-photo-${id}`, onclick: closing(() => openReport('media', c.peer.photo_id)) }, t('reportPhoto'))
        : null),
    modBox));
}

// blockPerson blocks from a menu or a card, where the choice was made
// on purpose.
export function blockPerson(peerId) {
  if (blockAndForget(peerId)) toast(t('blocked'));
}

// leaveAndBlock is the way out of a chat: Leave in the header, then one
// tap on "Leave and block". It is done at once, with Undo on the note for
// a slip; the chat stays gone either way.
export function leaveAndBlock(peerId) {
  const person = blockAndForget(peerId);
  if (person) toast(t('panicDone', { name: person.name }), false, 'panic', { label: t('undo'), run: () => sendUnblock(person) });
}

// blockAndForget tells the server and forgets them here: their chat, its
// kept copy, and their card. Their name stays in the blocked list, the
// way back if it was a mistake. It returns who, or null when the socket
// was down and nothing changed.
function blockAndForget(peerId) {
  const name = state.online.get(peerId)?.name ?? state.convos.get(peerId)?.peer.name ?? state.archive.get(peerId)?.peer.name ?? '?';
  const person = { id: peerId, name };
  if (!sendBlock(person)) return null;
  state.convos.delete(peerId);
  state.archive.delete(peerId);
  saveArchive();
  state.online.delete(peerId);
  if (state.active === peerId) state.active = null;
  forgetMentionNames();
  renderSide();
  refreshCounts();
  return person;
}
