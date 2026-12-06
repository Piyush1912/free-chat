// Drift: the desk's overview page: live counts, capacity, messages per
// hour and the top countries, tags and report reasons. It refreshes
// itself while on screen and stops once its page is gone.

import { api } from '../core/api.js';
import { errorState } from '../ui/controls.js';
import { h } from '../core/dom.js';
import { flag } from '../ui/person.js';
import { REASONS, asSentence, t } from '../core/words.js';

const REFRESH_MS = 15000;
const RANKED_ROWS = 8;
// The hour bars label every third hour, and the last one.
const HOUR_LABEL_EVERY = 3;

// CAPACITY_WORDS says what each capacity level means for the people on duty.
const CAPACITY_WORDS = {
  ok: 'Within the tested limit',
  warning: 'Over 80% of the tested limit, or over 0.5% failing',
  critical: 'At the tested limit, or over 1% failing',
};

// TAP_WORDS names each counted tap (internal/uievents) for the people on duty.
const TAP_WORDS = {
  enter_tab_guest: 'Entry: Guest tab', enter_tab_signin: 'Entry: Sign in tab', enter_tab_join: 'Entry: Create account tab',
  enter_send_guest: 'Entry: guest card sent', enter_send_signin: 'Entry: sign-in sent', enter_send_join: 'Entry: new account sent',
  enter_done_guest: 'Entry: guest in', enter_done_signin: 'Entry: signed in', enter_done_join: 'Entry: account made',
  me_open: 'Opened Me', rooms_open: 'Opened Rooms', room_switch: 'Switched room', card_open: 'Opened a card',
  knock_open: 'Opened a chat', share_open: 'Opened Share', photo_pick: 'Picked a photo', voice_start: 'Started a voice note',
  report_open: 'Opened Report', letters_open: 'Opened letters', desk_open: 'Opened the control panel',
};

const count = (x) => (x ?? 0).toLocaleString();
const countOf = (x, one, many) => `${count(x)} ${x === 1 ? one : many}`;

function statTile(label, value, sub, alert) {
  return h('div', { class: `tile${alert ? ' alert' : ''}` },
    h('span', { class: 'tile-label' }, label), h('span', { class: 'tile-value' }, value), sub ? h('span', { class: 'tile-sub' }, sub) : null);
}

export async function deskOverview(page) {
  const stamp = h('span', { class: 'muted', role: 'status' });
  const body = h('div', { class: 'overview' }, h('p', { class: 'muted' }, 'Loading the overview...'));
  page.append(h('div', { class: 'desk-head' }, h('h1', {}, 'Overview'), stamp), body);
  let shown = null; // the time of the numbers on screen, once any loaded
  // This page's own timer: it stops itself once the page is gone, whatever
  // happened to the request, and never touches another page's timer.
  const timer = setInterval(() => load(), REFRESH_MS);
  const load = async () => {
    if (!body.isConnected) { clearInterval(timer); return; }
    let o;
    try { o = await api('GET', '/admin/overview'); } catch (ex) {
      // A failed refresh keeps the last numbers and says how old they are.
      if (shown) stamp.textContent = `Could not refresh. Showing numbers from ${shown.toLocaleTimeString()}.`;
      else body.replaceChildren(errorState(t('loadFailed', { what: 'the overview', why: asSentence(ex.message) }), retry));
      return;
    }
    shown = new Date(o.generated_at);
    stamp.textContent = `Live, updated ${shown.toLocaleTimeString()}`;
    body.replaceChildren(...overviewContent(o));
  };
  const retry = () => {
    body.replaceChildren(h('p', { class: 'muted' }, 'Loading the overview...'));
    load();
  };
  await load();
}

// capacityTile shows how close the room is to the soak-tested limit, with
// the level in words so colour is never the only cue.
function capacityTile(c) {
  if (!c) return null;
  const pct = (x) => `${(x * 100).toFixed(x < 0.1 ? 2 : 0)}%`;
  const value = c.capacity ? `${pct(c.utilization)} of ${count(c.capacity)}` : 'Not set';
  return statTile('Capacity', value,
    `${CAPACITY_WORDS[c.level] || c.level}. ${pct(c.failure_rate)} failing in the last minute, peak ${count(c.peak)}.`,
    c.level !== 'ok');
}

// hourChart is messages per hour: stacked room and private bars.
function hourChart(perHour) {
  const max = Math.max(1, ...perHour.map((b) => b.room + b.private));
  const bars = h('div', { class: 'bars', role: 'img', 'aria-label': 'Messages per hour, last 24 hours' },
    perHour.map((b, i) => {
      const at = new Date(b.hour * 1000);
      const label = at.toLocaleTimeString([], { hour: 'numeric' });
      return h('div', { class: 'bar', title: `${label}: ${b.room} room, ${b.private} private` },
        h('div', { class: 'stack' },
          h('span', { class: 'private', style: { height: `${(b.private / max) * 100}%` } }),
          h('span', { class: 'room', style: { height: `${(b.room / max) * 100}%` } })),
        h('span', { class: 'bar-label' }, i % HOUR_LABEL_EVERY === 0 || i === 23 ? label : ''));
    }));
  return h('section', { class: 'panel-card wide' },
    h('div', { class: 'card-head' }, h('h2', {}, 'Messages per hour'),
      h('span', { class: 'legend' }, h('i', { class: 'room' }), 'Room', h('i', { class: 'private' }), 'Private')),
    bars, h('p', { class: 'fine' }, `Busiest hour: ${max} messages. Last 24 hours, your local time.`));
}

// rankedList is a top-N card; each bar is scaled to the first entry.
function rankedList(title, entries, render, empty) {
  return h('section', { class: 'panel-card' }, h('h2', {}, title),
    entries.length ? h('ol', { class: 'ranked' }, entries.map(([k, v]) => {
      const top = entries[0][1] || 1;
      return h('li', {}, h('span', { class: 'rk-name' }, render(k)), h('span', { class: 'rk-bar' }, h('span', { style: { width: `${(v / top) * 100}%` } })), h('span', { class: 'rk-n' }, count(v)));
    })) : h('p', { class: 'fine' }, empty));
}

const byCount = (obj) => Object.entries(obj || {}).sort((a, b) => b[1] - a[1]);
const countryName = (cc) => (cc && cc !== 'unknown' ? [flag(cc), ' ', cc] : 'Unknown');

function overviewContent(o) {
  const tiles = h('div', { class: 'tiles' },
    statTile('Online now', count(o.now.online), `${countOf(o.now.guests, 'guest', 'guests')}, ${countOf(o.now.members, 'member', 'members')}, ${count(o.now.staff)} staff`),
    capacityTile(o.capacity),
    statTile('Private chats', count(o.now.open_chats), `${countOf(o.now.knocks_waiting, 'knock', 'knocks')} waiting`),
    statTile('New people, 24h', count(o.people.guests_24h + o.people.members_24h), `${countOf(o.people.guests_24h, 'guest', 'guests')}, ${countOf(o.people.members_24h, 'member', 'members')}`),
    statTile('Messages, 24h', count(o.messages.room_24h + o.messages.private_24h), `${count(o.messages.room_24h)} in the room, ${count(o.messages.private_24h)} private`),
    statTile('Open reports', count(o.safety.open_reports), 'waiting for a moderator', o.safety.open_reports > 0),
    statTile('Members', count(o.people.members_total), `${count(o.people.members_7d)} joined this week`),
    statTile('Sanctions', count(o.safety.banned_users + o.safety.muted_users), `${count(o.safety.banned_users)} banned, ${count(o.safety.muted_users)} muted, ${count(o.safety.ip_bans)} network bans`));

  return [tiles, h('div', { class: 'panels' },
    hourChart(o.messages.per_hour),
    rankedList('Online by country', byCount(o.now.countries).slice(0, RANKED_ROWS), countryName, 'Nobody online.'),
    rankedList('Top tags online', byCount(o.now.tags).slice(0, RANKED_ROWS), (k) => k, 'Nobody online has a tag.'),
    rankedList('New people by country, 7 days', o.signup_countries_7d.map((c) => [c.country, c.signups]), countryName, 'No sign-ups this week.'),
    rankedList('Report reasons, 7 days', byCount(o.safety.report_reasons_7d), (k) => REASONS[k] || k, 'No reports this week.'),
    rankedList('Taps, last 24 hours', byCount(o.taps_24h || {}).slice(0, 12), (k) => TAP_WORDS[k] || k, 'No taps counted yet.'),
    rankedList('Page errors since the server started', (o.page_errors || []).map((e) => [`${e.message}${e.source ? ` (${e.source})` : ''}`, e.count]), (k) => k, 'No page errors reported.'))];
}
