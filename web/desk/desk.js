// Drift: the moderators' desk (#desk), a separate screen for staff:
// reports, people online, banned words, staff accounts, the attack
// switches and the audit log.
// The overview page is desk-overview.js.

import { api } from '../core/api.js';
import { registerDrawers } from '../core/redraw.js';
import { chipGroup, closeButton, confirmDialog, dialog, errorState, formSheet, withBusyButton, withBusyForm } from '../ui/controls.js';
import { $, debounce, focusedKey, h, icon, refocus, toast } from '../core/dom.js';
import { deskOverview } from './overview.js';
import { isOverdue, oldest, queueOrder } from './queue.js';
import { banUser, dismissReports, kickUser, muteUser, removeMedia, removeMessage, unbanUser, unmuteUser } from './moderation.js';
import { avatar, flag, keepPictures, staffBadge, staffRole } from '../ui/person.js';
import { fetchImage } from '../media/private-image.js';
import { MAIN_ROOM, conn, isAdmin, onlineByArrival, screen, state } from '../core/state.js';
import { clock, hereFor } from '../core/time.js';
import { topbar } from '../ui/topbar.js';
import { AUDIT_ACTIONS, GENDERS, KINDS, REASONS, STAFF_ROLES, SWITCHES, asSentence, genderLabel, t } from '../core/words.js';
import { countTap } from '../core/events.js';

const DESK_PAGES = { overview: deskOverview, reports: deskReports, people: deskPeople, words: deskWords, rooms: deskRooms, staff: deskStaff, switches: deskSwitches, audit: deskAudit };
let deskTab = 'overview';

// A big room has thousands of people; the list shows this many and the
// search finds the rest.
const PEOPLE_SHOWN = 200;
const PEOPLE_REDRAW_MS = 250;
let peopleQuery = '';
// mutedUntil maps the id of everyone muted now to when the mute ends (ms).
// Mutes are staff-only, so they come from /admin/mutes, not from the cards.
let mutedUntil = new Map();
// evasion maps an account to the banned account it may be (GET
// /admin/evasion): a hint for a moderator to look at, never a ban.
let evasion = new Map();
// karmaScores maps an account to its trust score (GET /admin/karma).
let karmaScores = new Map();

// deskTabs lists the pages this staff member may open: Rooms and Staff are
// admin only.
const deskTabs = () => [['overview', 'Overview'], ['reports', t('reports')], ['people', 'People online'], ['words', t('words')],
  isAdmin() && ['rooms', 'Rooms'], isAdmin() && ['staff', 'Staff'], ['switches', 'Switches'], ['audit', t('audit')]].filter(Boolean);

export function renderDesk() {
  if (!screen.send('desk')) return;
  countTap('desk_open');
  if (!deskTabs().some(([key]) => key === deskTab)) deskTab = 'overview';
  const back = h('button', { class: 'btn sm', type: 'button', onclick: () => { location.hash = ''; } }, t('backToChat'));
  const nav = h('nav', { 'aria-label': t('desk') }, deskTabs().map(([key, label]) => h('button', {
    type: 'button', 'data-tab': key, 'aria-current': deskTab === key ? 'page' : null, onclick: () => openDeskTab(key),
  }, label)));
  $('#app').replaceChildren(h('div', { class: 'shell' }, topbar({ extra: back }), h('div', { class: 'desk' }, nav, h('main', { id: 'desk-main' }))));
  showDeskPage();
}

// openDeskTab switches pages without rebuilding the nav, so keyboard focus
// stays on the tab that was pressed.
function openDeskTab(key) {
  deskTab = key;
  for (const b of document.querySelectorAll('.desk nav button')) {
    if (b.dataset.tab === key) b.setAttribute('aria-current', 'page');
    else b.removeAttribute('aria-current');
  }
  showDeskPage();
}

// showDeskPage draws the current page. A fresh page shows at once with its
// loading line; a reload after an action keeps the old page on screen
// until the new one is ready, then swaps it in at the same scroll place.
async function showDeskPage({ keepPlace = false } = {}) {
  const main = $('#desk-main');
  if (!main) return;
  const tab = deskTab;
  const top = main.scrollTop;
  const page = h('div', { class: 'desk-page' });
  if (!keepPlace) {
    main.replaceChildren(page);
    main.scrollTop = 0;
  }
  await DESK_PAGES[tab](page);
  if (!keepPlace || tab !== deskTab || !main.isConnected) return;
  const focus = focusedKey(main);
  keepPictures(main, page);
  main.replaceChildren(page);
  main.scrollTop = top;
  refocus(main, focus);
}

const reloadDeskPage = () => showDeskPage({ keepPlace: true });

// withDeskReload wraps a moderation action so the page reloads once it has
// landed; a failed or cancelled action leaves the page as it is.
const withDeskReload = (action) => withBusyButton(async () => { if (await action()) await reloadDeskPage(); });

// deskData fetches what a page lists, with a loading line while it waits.
// On failure the page says why, with a way to try again, and this
// returns null.
async function deskData(page, what, path) {
  const loading = h('p', { class: 'muted', role: 'status' }, t('loading', { what }));
  page.append(loading);
  try {
    return await api('GET', path);
  } catch (ex) {
    page.append(errorState(t('loadFailed', { what, why: asSentence(ex.message) }), () => showDeskPage()));
    return null;
  } finally {
    loading.remove();
  }
}

const deskHead = (title, aside) => h('div', { class: 'desk-head' }, h('h1', {}, title), aside);

// ---------------------------------------------------------------------------
// People online
// ---------------------------------------------------------------------------

function deskPeople(page) {
  const search = h('input', {
    class: 'input', type: 'search', placeholder: 'Search by name', 'aria-label': 'Search people online by name', value: peopleQuery,
    oninput: debounce((e) => { peopleQuery = e.target.value; drawPeopleList(); }, PEOPLE_REDRAW_MS),
  });
  page.append(deskHead('People online', h('span', { class: 'muted', id: 'desk-people-count' })),
    h('div', { id: 'desk-evasion' }),
    h('div', { class: 'desk-search' }, search),
    h('div', { id: 'desk-people' }));
  drawPeopleList(page);
  refreshMutes();
  refreshEvasion(page);
}

// KARMA_BATCH is how many scores one request asks for (the server's cap).
const KARMA_BATCH = 200;

// karmaAsked holds who has been asked for, so each person shown is asked
// once, as they first appear in the list.
const karmaAsked = new Set();

// loadKarma fetches the trust scores of shown people not asked for yet.
// The list works without them, so a failure only says they are missing.
async function loadKarma(shown) {
  const ids = shown.map((p) => p.id).filter((id) => !karmaAsked.has(id));
  if (!ids.length) return;
  for (const id of ids) karmaAsked.add(id);
  try {
    for (let i = 0; i < ids.length; i += KARMA_BATCH) {
      const scores = await api('GET', `/admin/karma?ids=${ids.slice(i, i + KARMA_BATCH).join(',')}`);
      for (const sc of scores) karmaScores.set(sc.user_id, sc);
    }
  } catch (ex) {
    for (const id of ids) karmaAsked.delete(id); // try again on the next draw
    toast(t('loadFailed', { what: 'karma', why: asSentence(ex.message) }), true, 'karma');
    return;
  }
  refreshDeskPeople();
}

// karmaTag shows a score and its band; its title says why, largest first.
function karmaTag(sc) {
  const why = sc.reasons.map((r) => `${r.points > 0 ? '+' : ''}${r.points} ${r.why} (${r.count})`).join('\n') || 'Nothing yet';
  return h('span', { class: `tag karma-tag ${sc.band}`, title: why }, `Karma ${sc.points} · ${sc.band}`);
}

// evasionWords says which signal matched: the same stored browser id is
// strong; similar traits may be two people with the same phone model.
const evasionWords = (s) => (s.signal === 'id'
  ? `Same browser as banned ${s.banned_name}`
  : `Similar device to banned ${s.banned_name}`);

// refreshEvasion loads accounts that may be banned people back, marks
// them in the list, and lists them all (online or not) above it.
async function refreshEvasion(root = document) {
  let suspects;
  try {
    suspects = await api('GET', '/admin/evasion');
  } catch (ex) {
    toast(t('loadFailed', { what: 'possible ban evasion', why: asSentence(ex.message) }), true, 'evasion');
    return;
  }
  evasion = new Map(suspects.map((s) => [s.user_id, s]));
  const box = $('#desk-evasion', root);
  if (box) {
    box.replaceChildren(suspects.length ? h('div', { class: 'evasion' },
      h('b', {}, `Possible ban evasion (${suspects.length})`),
      h('small', { class: 'muted' }, ' A hint to look at, not proof: a similar device can be someone else.'),
      h('ul', {}, suspects.map((s) => h('li', {}, h('b', {}, s.name), ` · ${evasionWords(s)} · seen ${clock(Date.parse(s.last_seen) / 1000)}`)))) : '');
  }
  refreshDeskPeople();
}

// refreshMutes reloads who is muted and redraws the list. The list works
// without it, so a failure only says the mute times may be missing.
async function refreshMutes() {
  try {
    const mutes = await api('GET', '/admin/mutes');
    mutedUntil = new Map(mutes.map((m) => [m.user_id, Date.parse(m.until)]));
  } catch (ex) {
    toast(t('loadFailed', { what: 'who is muted', why: asSentence(ex.message) }), true, 'mutes');
    return;
  }
  refreshDeskPeople();
}

// isMutedNow reports whether a mute on person is still running.
const isMutedNow = (person) => (mutedUntil.get(person.id) ?? 0) > Date.now();

// withMutesReload runs a mute or unmute, then reloads who is muted, so the
// row shows the new state.
const withMutesReload = (action) => withBusyButton(async () => { if (await action()) await refreshMutes(); });

// refreshDeskPeople follows presence: the list is drawn from state.online,
// which the socket keeps current, so joins, leaves, kicks and bans show
// without a reload. Bursts of presence cost one redraw.
export const refreshDeskPeople = debounce(() => {
  if (screen.is('desk') && deskTab === 'people') drawPeopleList();
}, PEOPLE_REDRAW_MS);

// The desk is loaded with import() only when staff open it, so it tells
// the frames that keep the room current how to reach it.
registerDrawers({ refreshDeskPeople });

const namesMatch = (person, query) => person.name.toLowerCase().includes(query);

function drawPeopleList(root = document) {
  const list = $('#desk-people', root);
  if (!list) return;
  const everyone = onlineByArrival();
  const query = peopleQuery.trim().toLowerCase();
  const matches = query ? everyone.filter((p) => namesMatch(p, query)) : everyone;
  $('#desk-people-count', root).textContent = conn.is('live') ? `${everyone.length.toLocaleString()} besides you` : '';
  const fresh = h('div', { id: 'desk-people' }, peopleListBody(everyone, matches, query));
  const focus = focusedKey(list);
  keepPictures(list, fresh);
  list.replaceWith(fresh);
  refocus(fresh, focus);
}

function peopleListBody(everyone, matches, query) {
  if (!everyone.length) return h('div', { class: 'empty' }, conn.is('live') ? 'Nobody else is online right now.' : 'Connecting to the room...');
  if (!matches.length) return h('div', { class: 'empty' }, `Nobody online has a name with "${query}" in it.`);
  const shown = matches.slice(0, PEOPLE_SHOWN);
  loadKarma(shown);
  return [
    h('div', { class: 'table' }, shown.map(personRow)),
    matches.length > shown.length
      ? h('p', { class: 'fine' }, `Showing the first ${shown.length} of ${matches.length.toLocaleString()}. Search by name to find someone else.`)
      : null,
  ];
}

// personRow is one person online. Staff cannot be moderated from here, so
// their row says what they are instead of offering actions. A muted person
// shows until when, with Unmute in place of Mute.
function personRow(p) {
  const facts = [p.age, p.gender ? genderLabel(p.gender) : 'Gender hidden', KINDS[p.kind] || p.kind].filter(Boolean).join(' · ');
  const more = [hereFor(p.online_since), ...(p.tags || []), p.location].filter(Boolean).join(' · ');
  const button = (key, label, onclick, cls = 'btn sm') => h('button', { class: cls, type: 'button', 'data-key': `${key}-${p.id}`, 'aria-label': `${label}: ${p.name}`, onclick }, label);
  const role = staffRole(p);
  const muted = isMutedNow(p);
  return h('div', {},
    avatar(p, 36),
    h('span', { class: 'grow' },
      h('b', { class: 'who-name', 'data-gender': role ? null : p.gender || null, 'data-role': role }, p.name), ' ', flag(p.country),
      muted ? [' ', h('span', { class: 'tag muted-until' }, t('mutedUntil', { time: clock(mutedUntil.get(p.id) / 1000) }))] : null,
      evasion.has(p.id) ? [' ', h('span', { class: `tag evasion-tag ${evasion.get(p.id).signal}` }, evasionWords(evasion.get(p.id)))] : null,
      karmaScores.has(p.id) ? [' ', karmaTag(karmaScores.get(p.id))] : null,
      h('br'), h('span', { class: 'muted' }, facts),
      more ? [h('br'), h('small', { class: 'muted' }, more)] : null),
    role
      ? staffBadge(role)
      : h('span', { class: 'row-actions' },
        button('messages', 'See messages', withBusyButton(() => openUserMessages(p))),
        muted
          ? button('unmute', t('unmute'), withMutesReload(() => unmuteUser(p)))
          : button('mute', t('mute30'), withMutesReload(() => muteUser(p))),
        button('kick', t('kick'), withBusyButton(() => kickUser(p))),
        button('ban', t('ban24'), withBusyButton(() => banUser(p, { ip: false, reason: 'from control panel' })), 'btn sm danger')));
}

// openUserMessages shows what someone wrote recently, room and private,
// newest first.
async function openUserMessages(p) {
  let msgs;
  try { msgs = await api('GET', `/admin/users/${p.id}/messages`); } catch (ex) { toast(asSentence(ex.message), true); return; }
  dialog(h('div', { class: 'dlg' },
    h('h3', {}, `Recent messages from ${p.name}`),
    msgs?.length
      ? h('ol', { class: 'evidence message-list' }, msgs.map((m) => h('li', {},
        h('span', { class: 'tag' }, m.recipient_id ? 'Private' : 'Room'), ' ',
        m.body || h('i', {}, 'Photo'))))
      : h('p', { class: 'fine' }, `${p.name} has not written anything we still keep.`),
    h('div', { class: 'actions' }, closeButton('btn'))));
}

// ---------------------------------------------------------------------------
// Staff (admin only)
// ---------------------------------------------------------------------------

// ROLE_CHANGES says what each role change does, for its confirm.
const ROLE_CHANGES = {
  admin: { label: 'Make admin', help: 'Admins can do everything moderators can, and also add, change and remove staff.' },
  moderator: { label: 'Make moderator', help: 'Moderators handle reports and people. They cannot change staff.' },
  user: { label: 'Remove from staff', help: 'They keep their account but lose the control panel at once.' },
};

async function deskStaff(page) {
  page.append(deskHead('Staff', h('span', { class: 'muted' }, 'Only admins can add or change staff.')));
  const staff = await deskData(page, 'staff', '/admin/staff');
  if (!staff) return;
  page.append(h('div', { class: 'table' }, staff.map(staffRow)), staffForm());
}

function staffRow(m) {
  const change = (role) => withDeskReload(() => setRole(m, role));
  const changes = m.role === 'admin' ? ['moderator', 'user'] : ['admin', 'user'];
  return h('div', {},
    avatar(m, 36),
    h('span', { class: 'grow' }, h('b', { class: 'who-name', 'data-role': staffRole(m) }, m.name), m.id === state.me.id ? ' (you)' : '', h('br'), h('small', { class: 'muted' }, m.email)),
    staffBadge(m.role),
    m.id !== state.me.id && h('span', { class: 'row-actions' }, changes.map((role) => h('button', {
      class: role === 'user' ? 'btn sm danger' : 'btn sm', type: 'button', 'data-key': `role-${role}-${m.id}`, onclick: change(role),
    }, ROLE_CHANGES[role].label)),
    h('button', { class: 'btn sm', type: 'button', 'data-key': `two-step-${m.id}`, onclick: withDeskReload(() => resetTwoStep(m)) }, 'Reset two-step')));
}

// resetTwoStep clears a staff member's authenticator code, for a lost
// phone. It signs them out; they set it up again at their next sign-in.
async function resetTwoStep(m) {
  if (!await confirmDialog({ title: `Reset two-step for ${m.name}?`, help: `${m.name} is signed out and must set up a new code before using staff tools again.`, confirmLabel: 'Reset two-step' })) return false;
  try {
    await api('POST', `/admin/users/${m.id}/two-step/reset`);
  } catch (ex) {
    toast(asSentence(ex.message), true);
    return false;
  }
  toast(`${m.name} sets up two-step again at their next sign-in.`);
  return true;
}

// ---------------------------------------------------------------------------
// Switches
// ---------------------------------------------------------------------------

// deskSwitches pauses a way in during an attack. Pausing is undone with
// one tap, so it asks no question; every change goes in the audit log.
async function deskSwitches(page) {
  page.append(deskHead('Switches', h('span', { class: 'muted' }, 'Pause a way in during a spam wave. Every change is in the audit log.')));
  const list = await deskData(page, 'switches', '/admin/switches');
  if (!list) return;
  page.append(h('div', { class: 'table', id: 'desk-switches' }, list.map(switchRow)));
}

function switchRow(s) {
  const words = SWITCHES[s.name] ?? { label: s.name, help: '' };
  const changed = s.changed_at ? `Changed by ${s.changed_by || 'staff'}, ${new Date(s.changed_at).toLocaleString()}` : '';
  return h('div', { 'data-switch': s.name, 'data-off': String(s.off) },
    h('span', { class: 'grow' }, h('b', {}, words.label), h('br'), h('small', { class: 'muted' }, words.help), changed && h('br'), changed && h('small', { class: 'muted' }, changed)),
    h('span', { class: s.off ? 'tag danger' : 'tag' }, icon(s.off ? 'pause' : 'check', 14), s.off ? 'Paused' : 'On'),
    h('button', { class: s.off ? 'btn sm primary' : 'btn sm danger', type: 'button', 'data-key': `switch-${s.name}`, onclick: withDeskReload(() => setSwitch(s.name, !s.off)) },
      s.off ? 'Turn back on' : 'Pause'));
}

async function setSwitch(name, off) {
  try {
    await api('PUT', `/admin/switches/${name}`, { off });
  } catch (ex) {
    toast(asSentence(ex.message), true);
    return false;
  }
  toast(`${SWITCHES[name]?.label ?? name}: ${off ? 'paused' : 'back on'}.`);
  return true;
}

// setRole changes a staff member's role after a confirm that says what
// the new role can do. It returns whether the change landed.
async function setRole(m, role) {
  const { label, help } = ROLE_CHANGES[role];
  if (!await confirmDialog({ title: `${label}: ${m.name}?`, help, confirmLabel: label })) return false;
  try {
    await api('PUT', `/admin/users/${m.id}/role`, { role });
  } catch (ex) {
    toast(asSentence(ex.message), true);
    return false;
  }
  toast(role === 'user' ? `${m.name} is no longer staff.` : `${m.name} is now ${role === 'admin' ? 'an admin' : 'a moderator'}.`);
  return true;
}

// staffForm creates a staff account; there is no self sign-up for staff.
function staffForm() {
  let role = 'moderator';
  let gender = 'other';
  const err = h('div', { class: 'error-text', role: 'alert' });
  const input = (name, attrs) => h('input', { class: 'input', name, ...attrs });
  const submit = h('button', { class: 'btn primary', type: 'submit' }, 'Create staff account');
  const form = h('form', {
    class: 'panel-card staff-form',
    onsubmit: withBusyForm(err, submit, async () => {
      const v = (k) => form.querySelector(`[name=${k}]`).value.trim();
      await api('POST', '/admin/staff', { name: v('name'), age: Number(v('age')), gender, email: v('email'), password: form.querySelector('[name=password]').value, role });
      toast(`Staff account for ${v('name')} created. Give them the email and password in private.`);
      await reloadDeskPage();
    }),
  },
    h('h2', {}, 'Add a staff member'),
    h('p', { class: 'fine' }, 'They sign in with this email and password. Give them the password in private and ask them to change it.'),
    h('div', { class: 'row' },
      h('label', { class: 'field' }, h('span', {}, t('name')), input('name', { maxlength: 32, required: true, autocomplete: 'off' })),
      h('label', { class: 'field' }, h('span', {}, t('age')), input('age', { type: 'number', min: 18, max: 99, required: true, value: '18' }))),
    h('div', { class: 'field' }, h('span', {}, 'Gender'), chipGroup('Gender', GENDERS, gender, (v) => { gender = v; })),
    h('label', { class: 'field' }, h('span', {}, t('email')), input('email', { type: 'email', required: true, autocomplete: 'off' })),
    h('label', { class: 'field' }, h('span', {}, 'Temporary password, 8 characters or more'), input('password', { type: 'password', minlength: 8, required: true, autocomplete: 'new-password' })),
    h('div', { class: 'field' }, h('span', {}, 'Role'), chipGroup('Role', STAFF_ROLES, role, (v) => { role = v; })),
    err,
    h('div', { class: 'actions' }, submit));
  return form;
}

// ---------------------------------------------------------------------------
// Rooms
// ---------------------------------------------------------------------------

const ROOM_NAME_ATTRS = { minlength: 2, maxlength: 32, required: true, autocomplete: 'off' };

async function deskRooms(page) {
  page.append(deskHead('Rooms', h('span', { class: 'muted' }, 'Changes show for everyone at once.')));
  const list = await deskData(page, 'rooms', '/admin/rooms');
  if (!list) return;
  page.append(h('div', { class: 'table', id: 'desk-rooms' }, list.map(roomRow)), roomForm());
}

function roomRow(room) {
  return h('div', { 'data-room': room.id },
    h('span', { class: 'grow' }, h('b', {}, room.name), h('br'),
      h('small', { class: 'muted' }, room.people === 1 ? '1 person in it now' : `${room.people} people in it now`)),
    h('span', { class: 'row-actions' },
      h('button', { class: 'btn sm', type: 'button', 'data-key': `rename-room-${room.id}`, onclick: () => renameRoom(room) }, 'Rename'),
      room.id !== MAIN_ROOM && // everyone's landing place: renamed, never closed
        h('button', {
        class: 'btn sm danger', type: 'button', 'data-key': `close-room-${room.id}`, onclick: withDeskReload(() => closeRoom(room)),
      }, 'Close')));
}

// renameRoom asks for the new name in a sheet and keeps it open with the
// server's reason when the name is refused.
function renameRoom(room) {
  const field = h('input', { class: 'input', name: 'room-name', value: room.name, 'aria-label': 'Room name', ...ROOM_NAME_ATTRS });
  formSheet({
    title: `Rename ${room.name}`,
    help: 'People in the room see the new name at once.',
    field,
    submitLabel: 'Rename',
    onSubmit: async () => {
      try {
        await api('PATCH', `/admin/rooms/${room.id}`, { name: field.value });
      } catch (ex) {
        return asSentence(ex.message);
      }
      toast(`Renamed to ${field.value.trim()}.`);
      reloadDeskPage();
      return true;
    },
  });
}

// closeRoom closes a room after a confirm, and returns whether it closed.
async function closeRoom(room) {
  const help = room.people
    ? `The ${room.people === 1 ? 'person' : `${room.people} people`} in it move to the main room. Its last lines go with it.`
    : 'Nobody is in it now.';
  if (!await confirmDialog({ title: `Close ${room.name}?`, help, confirmLabel: 'Close room' })) return false;
  try {
    await api('DELETE', `/admin/rooms/${room.id}`);
  } catch (ex) {
    toast(asSentence(ex.message), true);
    return false;
  }
  toast(`${room.name} is closed.`);
  return true;
}

// roomForm opens a room. Opening a name that was closed before brings
// that room back.
function roomForm() {
  const err = h('div', { class: 'error-text', role: 'alert' });
  const name = h('input', { class: 'input', name: 'room-name', placeholder: 'For example: Night owls', ...ROOM_NAME_ATTRS });
  const submit = h('button', { class: 'btn primary', type: 'submit' }, 'Open room');
  return h('form', {
    class: 'panel-card room-form',
    onsubmit: withBusyForm(err, submit, async () => {
      const room = await api('POST', '/admin/rooms', { name: name.value });
      toast(`${room.name} is open.`);
      await reloadDeskPage();
    }),
  },
    h('h2', {}, 'Open a room'),
    h('p', { class: 'fine' }, 'A room for a topic or a language. 2 to 32 letters, numbers, spaces or & \' -. Up to 30 rooms.'),
    h('label', { class: 'field' }, h('span', {}, 'Room name'), name),
    err,
    h('div', { class: 'actions' }, submit));
}


// ---------------------------------------------------------------------------
// Reports
// ---------------------------------------------------------------------------

async function deskReports(page) {
  const head = deskHead(t('reports'), null);
  page.append(head);
  const reports = await deskData(page, 'reports', '/admin/reports?status=open');
  if (!reports) return;
  if (!reports.length) { page.append(h('div', { class: 'empty' }, t('queueEmpty'))); return; }
  // One card per reported thing, the most urgent first (queue.js); acting
  // on it closes them all.
  const groups = queueOrder([...Map.groupBy(reports, (r) => `${r.target_type}:${r.target_id}`).values()]);
  head.append(h('span', { class: 'muted' }, `${groups.length} waiting, ${reports.length} ${reports.length === 1 ? 'report' : 'reports'}`));
  page.append(...groups.map(reportCard));
}

// parseEvidence reads what the server captured: JSON, or an old row that
// stored it as a string, or nothing.
function parseEvidence(raw) {
  if (typeof raw !== 'string') return raw || {};
  try { return JSON.parse(raw) || {}; } catch { return {}; }
}

// reportedPerson is who a report is about, named from its evidence.
function reportedPerson(r, ev) {
  if (!r.target_user_id) return null;
  return { id: r.target_user_id, name: ev.user?.name || ev.message?.sender_name || `person #${r.target_user_id}` };
}

const TARGET_NAMES = { message: 'Message', media: 'Photo', user: 'Person' };

// reportEvidence is what the server captured when the report was made:
// the message and the lines before it, the image, the reported card, and
// what the reporters wrote.
function reportEvidence(ev, notes) {
  const evidence = h('div', { class: 'evidence' }, h('span', { class: 'evidence-label' }, 'What was reported'));
  for (const m of (ev.context || []).toReversed()) evidence.append(h('span', {}, `${m.sender_name}: `, h('span', { class: 'said' }, m.body || 'Photo')));
  if (ev.message) {
    evidence.append(h('span', {}, `${ev.message.sender_name}${ev.message.recipient_id ? ', in a private chat' : ''}:`),
      h('span', { class: 'quoted' }, ev.message.body || 'A photo, with no text'));
  }
  if (ev.image) evidence.append(ev.image.voice ? reportedVoice(ev.image.url) : reportedImage(ev.image.url));
  if (ev.user) {
    evidence.append(h('span', { class: 'quoted' }, `${ev.user.name}, ${ev.user.age}`, ev.user.location ? ` · ${ev.user.location}` : '',
      ev.user.about ? ` · "${ev.user.about}"` : ''));
  }
  if (evidence.childElementCount === 1) evidence.append(h('span', {}, 'Nothing was saved with this report.'));
  for (const note of notes) evidence.append(h('span', {}, 'Reporter wrote: ', h('span', { class: 'said' }, note)));
  return evidence;
}

// reportedMedia shows a reported photo, or plays a voice note, only when
// the moderator asks: opening it is written to the audit log, and media
// have no public URL, so it is fetched with the session. show makes what
// is shown from the fetched file's address.
function reportedMedia(url, { label, iconName, note, show }) {
  const box = h('div', { class: 'reported-image' });
  const open = h('button', {
    class: 'btn sm', type: 'button',
    onclick: withBusyButton(async () => {
      try {
        box.replaceChildren(show(URL.createObjectURL(await fetchImage(url, state.token))));
      } catch (ex) {
        box.append(h('p', { class: 'error-text' }, asSentence(ex.message)));
      }
    }),
  }, icon(iconName, 16), label);
  box.append(open, h('small', { class: 'muted' }, note));
  return box;
}

const reportedImage = (url) => reportedMedia(url, {
  label: 'Show the photo', iconName: 'eye', note: 'Opening it is written to the audit log.',
  show: (src) => h('img', { src, alt: 'The reported photo', onload: () => URL.revokeObjectURL(src) }),
});

const reportedVoice = (url) => reportedMedia(url, {
  label: 'Play the voice note', iconName: 'play', note: 'Playing it is written to the audit log.',
  show: (src) => h('audio', { controls: true, src, autoplay: true }),
});

function reportCard(group) {
  const r = group[0];
  const count = group.length;
  const ev = parseEvidence(r.evidence);
  const notes = group.map((x) => x.note).filter(Boolean);
  const reasons = [...new Set(group.map((x) => x.reason))];
  const person = reportedPerson(r, ev);
  const button = (cls, label, action) => h('button', { class: `btn sm ${cls}`.trim(), type: 'button', onclick: withDeskReload(action) }, label);

  const actions = h('div', { class: 'report-actions' });
  if (r.target_type === 'message') actions.append(button('primary', 'Remove message', () => removeMessage(r.target_id)));
  if (r.target_type === 'media') actions.append(button('primary', ev.image?.voice ? 'Remove voice note' : 'Remove photo', () => removeMedia(r.target_id)));
  if (person) {
    actions.append(
      button('', t('mute30'), () => muteUser(person)),
      button('', t('kick'), () => kickUser(person)),
      button('danger', t('ban24'), () => banUser(person, { ip: false, reason: r.reason })),
      button('danger', t('banIP'), () => banUser(person, { ip: true, reason: r.reason })));
  }
  actions.append(button('ghost', count === 1 ? 'Dismiss report' : `Dismiss ${count} reports`, () => dismissReports(group.map((x) => x.id))));

  return h('article', { class: `report${count > 1 ? ' hot' : ''}` },
    h('div', { class: 'top' },
      h('span', { class: 'report-what' },
        reasons.map((x) => h('span', { class: 'reason' }, REASONS[x] || x)),
        h('span', { class: 'muted' }, `${TARGET_NAMES[r.target_type] || r.target_type} #${r.target_id} · ${count} ${count === 1 ? 'report' : 'reports'}`)),
      waitedLabel(group)),
    reportEvidence(ev, notes),
    person ? null : h('p', { class: 'fine' }, 'This account no longer exists, so only the report can be closed.'),
    actions);
}

// waitedLabel says how long a report has waited; past the one-hour target
// it is red, with words as well as colour.
function waitedLabel(group) {
  const now = Date.now();
  const mins = Math.round((now - oldest(group)) / 60000);
  const waited = mins < 60 ? `${mins} min` : `${Math.floor(mins / 60)} h ${mins % 60} min`;
  return isOverdue(group, now)
    ? h('span', { class: 'overdue' }, icon('alert', 14), `Waiting ${waited}, over the 1 hour target`)
    : h('span', { class: 'muted' }, `Waiting ${waited}`);
}

// ---------------------------------------------------------------------------
// Banned words
// ---------------------------------------------------------------------------

// wordProblem catches what the server would refuse, before asking it.
function wordProblem(word, action) {
  if (!word) return t('wordEmpty');
  if (/\s/.test(word) && action === 'mask') return t('phraseMask');
  return '';
}

async function deskWords(page) {
  const word = h('input', { class: 'input', placeholder: t('wordPh'), maxlength: 64, 'aria-label': t('wordPh') });
  const action = h('select', { class: 'input', 'aria-label': 'What happens to it' }, h('option', { value: 'mask' }, t('mask')), h('option', { value: 'block' }, t('blockWord')));
  const err = h('div', { class: 'error-text', role: 'alert' });
  const submit = h('button', { class: 'btn primary', type: 'submit' }, t('addWord'));
  page.append(
    h('h1', {}, t('words')),
    h('p', { class: 'fine measure' }, t('wordHelp')),
    h('form', {
      class: 'word-form',
      onsubmit: withBusyForm(err, submit, async () => {
        const text = word.value.trim();
        const problem = wordProblem(text, action.value);
        if (problem) return problem;
        await api('POST', '/admin/words', { word: text, action: action.value });
        toast(t('wordAdded', { word: text }));
        await reloadDeskPage();
        return '';
      }),
    }, word, action, submit),
    err);
  const words = await deskData(page, 'banned words', '/admin/words');
  if (!words) return;
  if (!words.length) { page.append(h('div', { class: 'empty' }, t('noWords'))); return; }
  page.append(h('div', { class: 'table' }, words.map(wordRow)));
}

// wordRow is one banned word. Removing one is quick to undo (add it
// again), so it happens at once and the toast says how to undo it.
function wordRow(w) {
  const remove = async () => {
    try {
      await api('DELETE', `/admin/words/${w.id}`);
    } catch (ex) {
      toast(asSentence(ex.message), true);
      return false;
    }
    toast(t('wordRemoved', { word: w.word }));
    return true;
  };
  return h('div', {},
    h('span', { class: 'grow' }, w.word),
    h('span', { class: `tag ${w.action}` }, w.action === 'block' ? t('blockWord') : t('mask')),
    h('button', { class: 'icon-btn bare', type: 'button', 'aria-label': `${t('remove')} "${w.word}"`, title: t('remove'), onclick: withDeskReload(remove) }, icon('x', 16)));
}

// ---------------------------------------------------------------------------
// Audit log
// ---------------------------------------------------------------------------

async function deskAudit(page) {
  page.append(deskHead(t('audit'), h('span', { class: 'muted' }, 'Newest first')));
  const rows = await deskData(page, 'the audit log', '/admin/audit');
  if (!rows) return;
  if (!rows.length) { page.append(h('div', { class: 'empty' }, 'Nothing has been done yet.')); return; }
  const banned = stillBanned(rows);
  page.append(h('div', { class: 'table' }, rows.map((a) => auditRow(a, banned))));
}

// stillBanned is the people whose latest ban or unban in the log is a ban,
// so only they get an Unban button. The log is newest first.
function stillBanned(rows) {
  const latest = new Map();
  for (const a of rows) {
    if ((a.action === 'ban' || a.action === 'unban') && a.target_user_id && !latest.has(a.target_user_id)) latest.set(a.target_user_id, a);
  }
  return new Set([...latest.values()].filter((a) => a.action === 'ban').map((a) => a.id));
}

// actorName says who did it. The server adds the staff member's name; an
// account deleted since keeps only its number.
function actorName(a) {
  if (a.actor_id === 0) return 'Drift, automatically';
  if (a.actor_id === state.me.id) return 'you';
  return a.actor_name || `staff member #${a.actor_id}`;
}

// auditDetail rewrites the details the server logs in code form: a mute's
// Go duration ("30m0s") and a role change's new role.
function auditDetail(a) {
  if (a.action === 'mute') return a.detail?.replace(/^(?:(\d+)h)?(?:(\d+)m)?0s$/, (_, hrs, mins) => [Number(hrs) && `${hrs} h`, Number(mins) && `${mins} min`].filter(Boolean).join(' '));
  if (a.action === 'set_role') return STAFF_ROLES[a.detail] ? `now ${STAFF_ROLES[a.detail].toLowerCase()}` : 'no longer staff';
  return a.detail;
}

// auditTarget is what an action was about, in words.
function auditTarget(a) {
  const detail = auditDetail(a);
  const target = a.target_name || (a.action === 'dismiss_report' && a.target_id ? `report #${a.target_id}` : a.target_id ? `#${a.target_id}` : '');
  return [target, detail].filter(Boolean).join(' · ');
}

function auditRow(a, banned) {
  const person = { id: a.target_user_id, name: a.target_name || `person #${a.target_user_id}` };
  return h('div', {},
    h('span', { class: 'tag' }, AUDIT_ACTIONS[a.action] || a.action.replace(/_/g, ' ')),
    h('span', { class: 'grow' }, auditTarget(a), h('br'), h('small', { class: 'muted' }, `By ${actorName(a)}, ${new Date(a.created_at).toLocaleString()}`)),
    banned.has(a.id) && h('button', { class: 'btn sm', type: 'button', 'aria-label': `${t('unban')} ${person.name}`, onclick: withDeskReload(() => unbanUser(person)) }, t('unban')));
}
