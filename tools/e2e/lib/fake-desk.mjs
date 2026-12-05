// A fake staff session for the desk. There is no staff account to test
// with, and the suite may not make one, so /me and the socket's hello say
// the person is staff, and every /admin/* request is answered here, in the
// shapes the Go handlers send (user.Card, moderation.Report, moderation.Word,
// moderation.Action, admin.Overview). The page's files still come from the
// real server.

// onFakeDesk marks plan moves as walked against this fake, not the real
// server, so the coverage table says so.
export const onFakeDesk = (ids) => ids.map((id) => `${id} (fake server)`);

// deskMain is the desk's page area.
export const deskMain = '.desk main';

const NOW = Math.floor(Date.now() / 1000);
const iso = (s) => new Date(s * 1000).toISOString();

function card(id, name, gender, extra = {}) {
  return {
    id, kind: 'guest', role: 'user', name, gender, age: 20 + (id % 30), tags: ['just talk'],
    online_since: NOW - id * 60, ...extra,
  };
}

export function freshDesk(role) {
  const me = {
    id: 1, kind: 'member', role, name: 'staffer', gender: 'female', age: 30, tags: [], online_since: NOW - 7200,
    email: 'staff@example.test', knocks_from: 'anyone', hide_gender: false,
  };
  return {
    me,
    online: [card(10, 'maya', 'female'), card(11, 'rahul', 'male'), card(12, 'kit', 'non-binary')],
    reports: [
      { id: 1, reporter_id: 11, target_type: 'message', target_id: 77, target_user_id: 10, reason: 'spam', note: 'posts links', evidence: { message: { id: 77, room_id: 1, sender_id: 10, sender_name: 'maya', body: 'buy now' } }, status: 'open', created_at: iso(NOW - 3000) },
      { id: 3, reporter_id: 13, target_type: 'user', target_id: 12, target_user_id: 12, reason: 'harassment', note: '', evidence: { user: { id: 12, kind: 'guest', name: 'kit', age: 22, about: 'hey', location: 'Oslo', country: 'NO' } }, status: 'open', created_at: iso(NOW - 1500) },
    ],
    words: [{ id: 1, word: 'badword', action: 'mask', created_at: iso(NOW - 90000) }],
    staff: [{ ...me }, { id: 90, kind: 'member', role: 'moderator', name: 'mod_dana', gender: 'non-binary', age: 41, tags: [], email: 'dana@example.test' }],
    audit: [{ id: 3, actor_id: 1, action: 'ban', target_user_id: 30, target_name: 'troll', detail: 'until tomorrow; spam', created_at: iso(NOW - 4000) }],
    mutes: [], // { user_id, until }
    // GET /admin/evasion: kit is on troll's browser; a stranger offline
    // only has a similar device.
    // GET /admin/karma: one score per person online.
    karma: [
      { user_id: 10, points: 12, band: 'normal', reasons: [{ event: 'time_online', why: 'time in the room', count: 12, points: 12 }] },
      { user_id: 11, points: 60, band: 'trusted', reasons: [{ event: 'long_chat', why: 'a long conversation', count: 12, points: 60 }] },
      { user_id: 12, points: -35, band: 'low', reasons: [{ event: 'spam_muted', why: 'muted for spam', count: 2, points: -30 }, { event: 'blocked_by', why: 'someone blocked them', count: 2, points: -6 }, { event: 'time_online', why: 'time in the room', count: 1, points: 1 }] },
    ],
    evasion: [
      { user_id: 12, name: 'kit', last_seen: iso(NOW - 60), banned_user_id: 30, banned_name: 'troll', signal: 'id' },
      { user_id: 44, name: 'lookalike', last_seen: iso(NOW - 7200), banned_user_id: 30, banned_name: 'troll', signal: 'print' },
    ],
    rooms: [{ id: 1, slug: 'the-room', name: 'The Room', people: 3 }],
    nextId: 1000,
    fail: {}, // path prefix -> 500 | 'empty'
    requests: [],
  };
}

function overview(d) {
  return {
    now: { online: d.online.length + 1, guests: 3, members: 1, staff: 1, countries: { PT: 2, unknown: 2 }, tags: { 'just talk': 3 }, knocks_waiting: 1, open_chats: 2 },
    capacity: { online: d.online.length + 1, peak: 12, capacity: 2000, utilization: 0.002, failure_rate: 0, level: 'ok' },
    people: { members_total: 50, guests_24h: 30, members_24h: 2, guests_7d: 180, members_7d: 7 },
    messages: { room_24h: 400, private_24h: 120, per_hour: Array.from({ length: 24 }, (_, i) => ({ hour: (Math.floor(NOW / 3600) - 23 + i) * 3600, room: i * 3, private: i })) },
    safety: { open_reports: d.reports.length, report_reasons_7d: { spam: 3, harassment: 1 }, banned_users: 1, muted_users: 0, ip_bans: 0 },
    signup_countries_7d: [{ country: 'PT', signups: 3 }],
    generated_at: iso(NOW),
  };
}

const json = (route, status, body) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) });
const done = (route) => route.fulfill({ status: 204, body: '' });

// answerAdmin is the fake /admin/* API.
function answerAdmin(d, route, method, path, body, deliver) {
  d.requests.push(`${method} ${path}`);
  for (const [prefix, how] of Object.entries(d.fail)) {
    if (!path.startsWith(prefix)) continue;
    if (how === 500) return json(route, 500, { error: 'internal server error' });
    if (how === 'empty' && method === 'GET') return json(route, 200, []);
  }
  const key = `${method} ${path}`;
  let m;
  if (key === 'GET /admin/overview') return json(route, 200, overview(d));
  if (key === 'GET /admin/reports') return json(route, 200, d.reports);
  if (key === 'GET /admin/words') return json(route, 200, d.words);
  if (key === 'GET /admin/audit') return json(route, 200, d.audit);
  if (key === 'GET /admin/mutes') return json(route, 200, d.mutes);
  if (key === 'GET /admin/evasion') return json(route, 200, d.evasion);
  if (key === 'GET /admin/karma') return json(route, 200, d.karma);
  if (key === 'GET /admin/staff') return d.me.role === 'admin' ? json(route, 200, d.staff) : json(route, 403, { error: 'you do not have permission to do that' });
  if (path === '/admin/rooms' || path.startsWith('/admin/rooms/')) return answerRooms(d, route, method, path, body, deliver);
  if (key === 'POST /admin/words') {
    if (d.words.some((w) => w.word === body.word.toLowerCase())) return json(route, 409, { error: 'that word is already on the list' });
    d.words.unshift({ id: d.nextId++, word: body.word.toLowerCase(), action: body.action, created_at: iso(NOW) });
    return done(route);
  }
  if ((m = /^\/admin\/words\/(\d+)$/.exec(path)) && method === 'DELETE') {
    d.words = d.words.filter((w) => w.id !== Number(m[1]));
    return done(route);
  }
  if ((m = /^\/admin\/users\/(\d+)\/(kick|mute|unmute|ban|unban|role)$/.exec(path))) {
    const id = Number(m[1]);
    if (m[2] === 'mute') d.mutes.push({ user_id: id, until: iso(NOW + body.minutes * 60) });
    if (m[2] === 'unmute') d.mutes = d.mutes.filter((x) => x.user_id !== id);
    if (m[2] === 'kick' || m[2] === 'ban') {
      d.online = d.online.filter((p) => p.id !== id);
      d.reports = d.reports.filter((r) => r.target_user_id !== id);
      deliver({ type: 'presence', event: 'leave', user_id: id });
    }
    if (m[2] === 'unban') d.audit.unshift({ id: d.nextId++, actor_id: 1, action: 'unban', target_user_id: id, target_name: 'troll', created_at: iso(NOW) });
    if (m[2] === 'role') {
      const s = d.staff.find((x) => x.id === id);
      if (s) s.role = body.role;
      if (body.role === 'user') d.staff = d.staff.filter((x) => x.id !== id);
    }
    return done(route);
  }
  if ((m = /^\/admin\/reports\/(\d+)\/dismiss$/.exec(path))) {
    d.reports = d.reports.filter((r) => r.id !== Number(m[1]));
    return done(route);
  }
  if ((m = /^\/admin\/(messages|media)\/(\d+)\/remove$/.exec(path))) {
    d.reports = d.reports.filter((r) => r.target_id !== Number(m[2]));
    return done(route);
  }
  return json(route, 404, { error: `no fake for ${key}` });
}

// ROOM_NAME is the server's rule (rooms.ParseName), short enough to copy.
const ROOM_NAME = /^[\p{L}\p{M}\p{N} &'-]{2,32}$/u;
const roomsFrame = (d) => ({ type: 'rooms', rooms: d.rooms.map(({ id, name }) => ({ id, name })) });

// answerRooms is the fake /admin/rooms API. Like the hub, every change
// goes out to the open page as a rooms frame.
function answerRooms(d, route, method, path, body, deliver) {
  if (d.me.role !== 'admin') return json(route, 403, { error: 'you do not have permission to do that' });
  if (method === 'GET') return json(route, 200, d.rooms);
  const name = String(body.name ?? '').trim().replace(/\s+/g, ' ');
  if (method !== 'DELETE' && !ROOM_NAME.test(name)) return json(route, 400, { error: "a room name is 2 to 32 letters, numbers, spaces or & ' -" });
  const taken = (id) => d.rooms.some((r) => r.id !== id && r.name.toLowerCase() === name.toLowerCase());
  const id = Number(path.split('/')[3]);
  const room = d.rooms.find((r) => r.id === id);
  if (method === 'POST') {
    if (taken(0)) return json(route, 409, { error: 'a room with that name is already open' });
    const made = { id: d.nextId++, slug: name.toLowerCase(), name, people: 0 };
    d.rooms.push(made);
    deliver(roomsFrame(d));
    return json(route, 201, made);
  }
  if (!room) return json(route, 404, { error: 'that room is not open' });
  if (method === 'PATCH') {
    if (taken(id)) return json(route, 409, { error: 'a room with that name is already open' });
    room.name = name;
    deliver(roomsFrame(d));
    return json(route, 200, room);
  }
  if (method === 'DELETE') {
    if (id === 1) return json(route, 403, { error: 'the main room cannot be closed' });
    d.rooms = d.rooms.filter((r) => r.id !== id);
    deliver(roomsFrame(d));
    return done(route);
  }
  return json(route, 405, { error: 'method not allowed' });
}


// fakeSocket stands in for the hub: it says hello as staff, and lets the
// test hand the page frames (window.__desk.deliver).
// own, when given, is the hub's place and tag rooms for the page:
// { places, tag_rooms, first_room }.
function fakeSocket({ me, online, rooms, own }) {
  let live = null;
  const sent = [];
  const reply = (frame) => setTimeout(() => live?.readyState === 1 && live.onmessage?.(new MessageEvent('message', { data: JSON.stringify(frame) })), 0);
  const history = (roomId) => ({ type: 'history', room_id: roomId, messages: [{ id: 5000 + roomId, room_id: roomId, sender_id: 10, name: 'maya', content: `hello from room ${roomId}`, ts: Math.floor(Date.now() / 1000) }] });
  class FakeSocket {
    static OPEN = 1;
    constructor() {
      this.readyState = 0;
      live = this;
      setTimeout(() => {
        this.readyState = 1;
        this.onopen?.(new Event('open'));
        // Like a real socket, a closed one gets no more frames.
        // Like the hub, it puts the page in the main room right after
        // hello (internal/chat/places.go), sending that room's history.
        setTimeout(() => {
          if (this.readyState !== 1) return;
          this.onmessage?.(new MessageEvent('message', { data: JSON.stringify({
            type: 'hello', you: me, online: [me, ...online], rooms: rooms.map(({ id, name }) => ({ id, name })),
            rate_limit: { remaining: 20, reset_in_seconds: 10 }, doors: [], first_room: 1, ...own,
          }) }));
          reply(history(1));
          for (const r of [...(own?.places || []), ...(own?.tag_rooms || [])]) reply(history(r.id));
        }, 100);
      }, 0);
    }
    // send keeps what the page sent, and answers a join with that room's
    // history: one line naming the room, so a test can see which it is in.
    send(text) {
      const f = JSON.parse(text);
      sent.push(f);
      if (f.type === 'join') reply(history(f.room_id));
    }
    close() { this.readyState = 3; }
  }
  window.WebSocket = FakeSocket;
  window.__desk = { sent, deliver: (text) => live?.readyState === 1 && live.onmessage?.(new MessageEvent('message', { data: text })) };
}

// installFakeDesk makes person p staff (role 'admin' or 'moderator') for
// every tab of their context, and returns the fake's data to steer it.
// rooms replaces the open rooms the hello lists.
export async function installFakeDesk(p, role, { rooms, own } = {}) {
  const d = freshDesk(role);
  if (rooms) d.rooms = rooms;
  const deliver = (frame) => {
    for (const page of p.ctx.pages()) page.evaluate((f) => window.__desk?.deliver(f), JSON.stringify(frame)).catch(() => {});
  };
  await p.ctx.route('**/*', (route) => {
    const req = route.request();
    const url = new URL(req.url());
    if (url.pathname === '/me') return json(route, 200, d.me);
    if (url.pathname === '/auth/logout') return done(route); // the session is fake too
    if (!url.pathname.startsWith('/admin/')) return route.continue();
    let body = {};
    try { body = req.postData() ? JSON.parse(req.postData()) : {}; } catch { /* no body */ }
    return answerAdmin(d, route, req.method(), url.pathname, body, deliver);
  });
  await p.ctx.addInitScript(fakeSocket, { me: d.me, online: d.online, rooms: d.rooms, own });
  await p.ctx.addInitScript(() => {
    try { localStorage.setItem('drift.token', 'fake-staff-session'); } catch { /* about:blank has no storage */ }
  });
  return d;
}
