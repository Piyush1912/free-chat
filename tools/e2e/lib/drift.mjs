// Drift helpers for tests: making people through the real API, putting
// them in the room, and the moves a test repeats (knock, reply, open a
// chat). Selectors live here, so a markup change is fixed in one place.

import { createHash, randomBytes, randomInt } from 'node:crypto';
import { assert, seen, until } from './check.mjs';
import { photoFile } from './images.mjs';

// solveProof finds the sign-up proof of work the way web/pow-worker.js
// does: SHA-256(challenge + ":" + nonce) starting with difficulty zero bits.
export function solveProof({ challenge, difficulty }) {
  if (!challenge) return null;
  const fullBytes = difficulty >> 3;
  const mask = 0xff << (8 - (difficulty & 7)) & 0xff;
  for (let nonce = 0; ; nonce++) {
    const sum = createHash('sha256').update(`${challenge}:${nonce}`).digest();
    let ok = true;
    for (let i = 0; i < fullBytes && ok; i++) ok = sum[i] === 0;
    if (ok && mask) ok = (sum[fullBytes] & mask) === 0;
    if (ok) return { challenge, nonce: String(nonce) };
  }
}

// apiFor calls the server as someone at ip, with their token once they
// have one. It never throws on a refusal: it returns { status, data }.
export function apiFor(base, ip, token = null) {
  return async (method, path, body) => {
    const headers = { 'X-Forwarded-For': ip };
    if (token) headers.Authorization = `Bearer ${token}`;
    if (body !== undefined) headers['Content-Type'] = 'application/json';
    const res = await fetch(base + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
    const text = await res.text();
    let data = null;
    try { data = text ? JSON.parse(text) : null; } catch { data = text; }
    return { status: res.status, data };
  };
}

// RUN marks this run's room lines: the room keeps its last lines across
// server restarts, so a fixed text could match a line from an older run.
// Consonants only: a marker of hex digits once came out as "993719", and
// after a name ending in digits the server rightly hid both as a phone
// number. Without vowels it cannot spell an app name or a number word.
export const RUN = Array.from(randomBytes(6), (b) => 'bcdfghjkmnpqrstvwxz'[b % 19]).join('');
export const said = (text) => `${text} ${RUN}`;

// uniqueName is a name nobody else in the shared database has: member
// names are kept for good. The random part is digits only: hex letters
// once spelled "fb", which the name filter rightly refuses as an app name.
// Eight digits, not nine: nine or more read as a phone number, also refused.
export const uniqueName = (prefix) => `${prefix}_${randomInt(1e8).toString().padStart(8, '0')}`;

const card = (over) => ({ gender: 'female', age: 25, tags: [], about: '', location: '', ...over });

async function entryProof(api) {
  const { data } = await api('GET', '/auth/challenge');
  return solveProof(data) || {};
}

// signUpGuest makes a guest card through POST /auth/guest.
export async function signUpGuest(base, ip, over) {
  const api = apiFor(base, ip);
  const body = { ...card(over), accept_terms: true, website: '', proof: await entryProof(api) };
  const res = await api('POST', '/auth/guest', body);
  assert(res.status === 201, `guest sign-up for ${body.name} got ${res.status} ${JSON.stringify(res.data)}`);
  return res.data;
}

// signUpMember registers a member and signs them in.
export async function signUpMember(base, ip, over) {
  const api = apiFor(base, ip);
  const email = `${over.name}@e2e.example.test`;
  const password = `pw-${randomBytes(6).toString('hex')}`;
  const reg = await api('POST', '/auth/register', { ...card(over), accept_terms: true, website: '', proof: await entryProof(api), email, password });
  assert(reg.status === 201, `register ${over.name} got ${reg.status} ${JSON.stringify(reg.data)}`);
  const login = await api('POST', '/auth/login', { email, password, accept_terms: true });
  assert(login.status === 200, `login ${over.name} got ${login.status} ${JSON.stringify(login.data)}`);
  return { ...login.data, email, password };
}

// helloCount is how many hello frames this page got; the room is live
// after each one.
export const helloCount = (page) => page.evaluate(() => window.__e2e?.hellos || 0);

export async function waitLive(page, after = 0) {
  await until(async () => (await helloCount(page)) > after, 'the server\'s hello');
  await seen(page, '#stage');
}

// enterWithToken resumes a saved login, the way a returning visitor does:
// the token is in localStorage when the page boots.
export async function enterWithToken(page, token) {
  await page.goto('/robots.txt');
  await page.evaluate((tok) => localStorage.setItem('drift.token', tok), token);
  await page.goto('/');
  await waitLive(page);
}

// deliverFrame hands the page a server frame on its live socket, for
// frames only a staff action sends (kick, ban, report actioned).
export const deliverFrame = (page, frame) => page.evaluate((f) => {
  const ws = window.__e2e.sockets.at(-1);
  ws.onmessage(new MessageEvent('message', { data: JSON.stringify(f) }));
}, frame);

// sendRaw sends a frame on the page's socket, for commands no screen sends.
export const sendRaw = (page, frame) => page.evaluate((f) => window.__e2e.sockets.at(-1).send(JSON.stringify(f)), frame);

// dropSocket closes the page's socket from the page side, as a network
// drop would.
export const dropSocket = (page) => page.evaluate(() => window.__e2e.sockets.at(-1).close());

// fakeSocketDown makes the page's socket look like it is closing, so the
// next send meets a connection that is down, without the reconnect a real
// drop starts.
export const fakeSocketDown = (page) => page.evaluate(() => {
  const ws = window.__e2e.sockets.at(-1);
  Object.defineProperty(ws, 'readyState', { get: () => WebSocket.CLOSING });
});

// sayInRoom sends a room line from the Lounge and waits for the server to
// echo it.
export async function sayInRoom(page, text) {
  await showSide(page, 'Lounge');
  await page.fill('#room-input', text);
  await page.press('#room-input', 'Enter');
  return seen(page, '#feed .line .text', { text });
}

// lineId is the server id of the room line with this text.
export const lineId = (page, text) => page.locator('#feed .line', { hasText: text }).last().getAttribute('data-id');

// showSide shows the Tonight, Lounge or Chats tab: in the top bar on a
// wide screen, along the bottom on a phone.
export async function showSide(page, label) {
  await page.locator('.main-tabs .tab:visible', { hasText: label }).click();
}

// cardOf is someone's card on Tonight.
export async function cardOf(page, userId) {
  await showSide(page, 'Tonight');
  return seen(page, `.pcard:has([data-key="knock-${userId}"])`);
}

// openChatWith opens the chat with someone from their card.
export async function openChatWith(page, userId) {
  await cardOf(page, userId);
  await page.click(`[data-key="knock-${userId}"]`);
  return seen(page, `.convo[data-peer="${userId}"]`);
}

// writeInChat sends text in the open chat.
export async function writeInChat(page, text) {
  await page.fill('#dm-input', text);
  await page.press('#dm-input', 'Enter');
}

// phaseOf is the chat's phase as drawn (the CHAT machine's state).
export const phaseOf = (page, userId) => page.locator(`.convo[data-peer="${userId}"]`).getAttribute('data-phase');

export const waitPhase = (page, userId, phase) => seen(page, `.convo[data-peer="${userId}"][data-phase="${phase}"]`);

// knock opens a chat with them from a's card and sends the knock.
export async function knock(page, userId, text) {
  await openChatWith(page, userId);
  await writeInChat(page, text);
  await waitPhase(page, userId, 'outgoing');
}

// openChatFromList opens a chat from the Chats list.
export async function openChatFromList(page, userId) {
  await showSide(page, 'Chats');
  await page.click(`.convo-item[data-peer="${userId}"]`);
  return seen(page, `.convo[data-peer="${userId}"]`);
}

// openDoor has a knock on b and b reply, so both sides end with an open chat.
export async function openDoor(a, b, aUser, bUser) {
  await knock(a.page, bUser.id, `hello from ${aUser.name}`);
  await seen(b.page, '#toasts .toast', { text: `${aUser.name} knocked` });
  await b.page.locator('#toasts .toast', { hasText: aUser.name }).locator('.toast-act', { hasText: 'See' }).click();
  await waitPhase(b.page, aUser.id, 'incoming');
  await writeInChat(b.page, `hi ${aUser.name}`);
  await waitPhase(b.page, aUser.id, 'open');
  await waitPhase(a.page, bUser.id, 'open');
}

// getCloser presses Get closer on both sides of an open chat.
export async function getCloser(a, b, aUser, bUser) {
  await a.page.locator(`.convo[data-peer="${bUser.id}"] .closer-bar button`, { hasText: 'Get closer' }).click();
  await seen(a.page, '.closer-bar', { text: `Waiting for ${bUser.name}` });
  await b.page.locator(`.convo[data-peer="${aUser.id}"] .closer-bar button`, { hasText: 'Get closer' }).click();
  for (const page of [a.page, b.page]) await seen(page, '.closer-bar', { text: 'You are close' });
}

// dialogOpen is the open dialog (sheets are dialogs too).
export const dialogOpen = (page, text) => seen(page, 'dialog[open]', text == null ? {} : { text });

// createBot is a guest with a socket and no browser: a cheap other person
// for a test that needs someone to knock, or to be knocked on. It keeps
// every frame it gets.
export async function createBot(base, ip, name) {
  const made = await signUpGuest(base, ip, { name, gender: 'male', age: 30 });
  const ws = new WebSocket(`${base.replace(/^http/, 'ws')}/ws?token=${encodeURIComponent(made.token)}`);
  const frames = [];
  ws.addEventListener('message', (e) => {
    for (const line of String(e.data).split('\n')) {
      try { frames.push(JSON.parse(line)); } catch { /* not a frame */ }
    }
  });
  await until(() => frames.some((f) => f.type === 'hello'), `${name}'s hello`);
  return {
    user: made.user,
    token: made.token,
    name,
    frames,
    send: (frame) => ws.send(JSON.stringify(frame)),
    // waitFrame resolves with the first frame of type that matches.
    waitFrame: (type, match = () => true) => until(() => frames.find((f) => f.type === type && match(f)), `a ${type} frame for ${name}`),
    close: () => ws.close(),
  };
}

// viewerPoint finds where to click in the open photo viewer. 'beside' is a
// spot inside the viewer that is not the photo or a button (the gap below
// or beside it); 'backdrop' is the dark screen around it; 'photo' is the
// middle of the photo.
export function viewerPoint(page, where) {
  return page.evaluate((spot) => {
    const d = document.querySelector('dialog.lightbox[open]');
    const photo = d.querySelector('.viewer-stage') || d.querySelector('.viewer-photo');
    const r = d.getBoundingClientRect();
    if (spot === 'photo') {
      const p = photo.getBoundingClientRect();
      return { x: p.x + p.width / 2, y: p.y + p.height / 2 };
    }
    if (spot === 'backdrop') {
      const x = r.x > 20 ? 6 : innerWidth - 6;
      return { x, y: 6 };
    }
    const empty = new Set([d, d.querySelector('.viewer'), d.querySelector('.viewer-foot')]);
    for (let y = r.y + 2; y < r.bottom; y += 4) {
      for (let x = r.x + 2; x < r.right; x += 4) {
        if (empty.has(document.elementFromPoint(x, y)) && !photo.contains(document.elementFromPoint(x, y))) return { x, y };
      }
    }
    return null;
  }, where);
}

// clickBesidePhoto clicks an empty spot beside the open photo, which
// closes the viewer.
export async function clickBesidePhoto(page) {
  const beside = await viewerPoint(page, 'beside');
  assert(beside, 'no empty spot beside the photo to click');
  await page.mouse.click(beside.x, beside.y);
}

// pressOnPhoto puts the mouse down in the middle of the open photo. Held
// down, the photo shows; let go, it hides again.
export async function pressOnPhoto(page) {
  const mid = await viewerPoint(page, 'photo');
  await page.mouse.move(mid.x, mid.y);
  await page.mouse.down();
}

// pressScreenshotKeys presses Command and Shift, how the macOS screenshot
// shortcuts start, which the photo viewer treats as a capture.
export async function pressScreenshotKeys(page) {
  await page.keyboard.down('Meta');
  await page.keyboard.down('Shift');
  await page.keyboard.up('Shift');
  await page.keyboard.up('Meta');
}

// givePhoto sets a member's profile photo through the API and returns the
// photo's media id.
export async function givePhoto(base, p, seed) {
  const up = await uploadAs(base, p, photoFile(seed));
  const res = await p.api('PATCH', '/me', { photo_id: up.id });
  assert(res.status === 200 && res.data.has_photo, `setting a photo got ${res.status}`);
  return up.id;
}

// uploadAs uploads a picture through the API as person p.
export async function uploadAs(base, p, file) {
  const form = new FormData();
  form.append('image', new Blob([file.buffer], { type: file.mimeType }), file.name);
  const res = await fetch(`${base}/media/upload`, { method: 'POST', headers: { Authorization: `Bearer ${p.token}`, 'X-Forwarded-For': p.ip }, body: form });
  assert(res.status === 201, `upload got ${res.status}`);
  return res.json();
}

// openMe opens Me and, when row is given, that row's panel.
export async function openMe(page, row) {
  await page.click('.me-pill');
  const list = await seen(page, 'dialog[open] .sheet-list');
  // Whole text: "My card" is also inside "Save my card".
  if (row) await list.locator('.sheet-item', { hasText: new RegExp(`^${row}$`) }).click();
}

// leaveDrift leaves through Me, confirming once.
export async function leaveDrift(page) {
  await openMe(page, 'Leave Drift');
  await page.locator('dialog[open] button.danger', { hasText: 'Leave Drift' }).click();
}

// meName is the name on the open Me list, read without opening anything else.
export async function meName(page) {
  await page.click('.me-pill');
  const name = await (await seen(page, 'dialog[open] .sheet-head b')).innerText();
  await page.keyboard.press('Escape');
  return name;
}

// openShare opens the Share sheet of the open, close chat.
export async function openShare(page) {
  await page.locator('.convo .composer .share-btn').click();
  return seen(page, 'dialog[open] .sheet-list', { text: 'Photo' });
}

// pickSharePhoto chooses a photo through the chat's Share sheet. After a
// failed upload the sheet stays open, so its file input is used again.
export async function pickSharePhoto(page, file) {
  if (!(await page.locator('#share-photo').count())) await openShare(page);
  await page.setInputFiles('#share-photo', file);
}

// sendPlainPhoto sends a private photo that is not view once. The app
// always sends view once now, so only a raw frame does this.
export async function sendPlainPhoto(base, p, to, file) {
  const up = await uploadAs(base, p, file);
  await sendRaw(p.page, { type: 'dm', to, media_id: up.id });
  return up;
}
