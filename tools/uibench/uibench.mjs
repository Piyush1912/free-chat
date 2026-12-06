// uibench measures the Drift web client on its own. Every request is
// answered from web/ or from stubs, and a fake WebSocket plays the server,
// so the numbers are the browser's cost alone, the same on every run.
//
// Usage: node tools/uibench/uibench.mjs [--web dir] [--runs 5] [--quick]
//            [--profile hello5000|churn|busy|dm] [--out file]
//
// Pages load whatever index.html asks for, so the same script measures the
// client however it is split into files.

import { chromium } from 'playwright-core';
import { existsSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { dirname, extname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';

const DEFAULT_WEB_DIR = resolve(dirname(fileURLToPath(import.meta.url)), '../../web');
const ORIGIN = 'http://drift.bench';
const VIEWPORT = { width: 1280, height: 900 }; // wide enough for the side pane
const PHONE_CPU = 4; // Emulation.setCPUThrottlingRate for a mid-range phone
const ONLINE_SIZES = [100, 1000, 5000];
const CHURN_BATCHES = 30;
const CHURN_LINES = 50;
const BUSY_RATE = 40; // room messages a second
const BUSY_SECONDS = 10;
const BUSY_WINDOW_MS = 40; // the server's write window up to 2,000 online
const DM_COUNT = 200;
const IMAGE_SIZES = [1000, 5000];
const IMAGES_SETTLE_MS = 3000; // long enough for idle time to build 5,000 cards

const TYPES = {
  '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css',
  '.svg': 'image/svg+xml', '.json': 'application/json', '.woff2': 'font/woff2',
};

// Every face costs the same small image, so runs differ only by client work.
const FACE_SVG = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><rect width="8" height="8" fill="#2a2d36"/><rect x="2" y="3" width="4" height="2" fill="#e8b04a"/></svg>';

const ME = {
  id: 1, kind: 'member', role: 'user', name: 'maya', gender: 'female', age: 27,
  tags: ['just talk'], about: 'night owl', location: 'Lisbon', country: 'PT',
  online_since: 1791490000, avatar_url: '/avatar/v3/female/maya', avatar_tier: 'common',
  knocks_from: 'anyone', hide_gender: false,
};

// ---------------------------------------------------------------------------
// Options
// ---------------------------------------------------------------------------

function parseArgs(argv) {
  const opts = { web: DEFAULT_WEB_DIR, runs: 5, quick: false, profile: '', out: '' };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--quick') opts.quick = true;
    else if (a === '--web') opts.web = resolve(argv[++i]);
    else if (a === '--runs') opts.runs = Number(argv[++i]);
    else if (a === '--profile') opts.profile = argv[++i];
    else if (a === '--out') opts.out = argv[++i];
    else throw new Error(`unknown argument ${a}`);
  }
  return opts;
}

// ---------------------------------------------------------------------------
// Static files, served from web/ with their sizes counted once
// ---------------------------------------------------------------------------

// createFileReader serves files under webDir, each read once. The gzip
// size is what a server with compression would send, so the bytes table
// shows both.
function createFileReader(webDir) {
  const cache = new Map();
  return (path) => {
    if (cache.has(path)) return cache.get(path);
    const full = join(webDir, path === '/' ? 'index.html' : path);
    let file = null;
    if (full.startsWith(webDir) && existsSync(full)) {
      const body = readFileSync(full);
      file = { body, type: TYPES[extname(full)] || 'application/octet-stream', gzip: gzipSync(body, { level: 9 }).length };
    }
    cache.set(path, file);
    return file;
  };
}

// apiStub answers the HTTP calls a returning user makes on boot.
function apiStub(method, path) {
  if (method === 'GET' && path === '/me') return ME;
  return null;
}

// routePage answers every request without a server. Anything unplanned is
// logged and refused, so a new boot request shows up in the output.
async function routePage(page, webFile, loaded, unexpected, faces) {
  await page.route('**/*', (route) => {
    const req = route.request();
    const url = new URL(req.url());
    if (url.origin !== ORIGIN) {
      // The page loads nothing from other sites; refuse anything that tries.
      unexpected.add(`${req.method()} ${url.href}`);
      return route.fulfill({ status: 404, body: '' });
    }
    if (url.pathname.startsWith('/avatar/')) {
      faces.add(url.pathname);
      return route.fulfill({ status: 200, contentType: 'image/svg+xml', body: FACE_SVG });
    }
    const stub = apiStub(req.method(), url.pathname);
    if (stub) return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(stub) });
    const file = req.method() === 'GET' ? webFile(url.pathname) : null;
    if (file) {
      loaded.add(url.pathname);
      return route.fulfill({ status: 200, contentType: file.type, body: file.body });
    }
    unexpected.add(`${req.method()} ${url.pathname}`);
    return route.fulfill({ status: 404, body: '' });
  });
}

// ---------------------------------------------------------------------------
// In-page fake server. This function runs in the browser before app.js.
// ---------------------------------------------------------------------------

function installFakeServer({ me, autoHello }) {
  localStorage.setItem('drift.token', 'bench-token');
  localStorage.setItem('drift.profile', JSON.stringify({ name: me.name, age: me.age, gender: me.gender, tags: me.tags }));

  const NAMES = ['maya', 'rahul', 'lena', 'omar', 'sofia', 'kai', 'zara', 'leo', 'nina', 'arjun', 'ivy', 'mateo',
    'yuki', 'sam', 'priya', 'jonas', 'amara', 'theo', 'lucia', 'ravi', 'elif', 'noah', 'mila', 'dev', 'aria', 'finn'];
  const GENDERS = ['female', 'male', 'non-binary', 'femboy', 'couple', 'other', ''];
  const TAGS = ['just talk', 'dom', 'sub', 'switch', 'roleplay', 'kink curious', 'night owl', 'music', 'gaming'];
  const AURAS = ['', '', '', 'ember', 'rose', 'lantern', 'peach', 'dusk', 'sea'];
  const PLACES = [['Delhi', 'IN'], ['Lisbon', 'PT'], ['Berlin', 'DE'], ['Austin', 'US'], ['Manila', 'PH'],
    ['Toronto', 'CA'], ['', 'GB'], ['Lagos', 'NG'], ['', ''], ['Osaka', 'JP']];
  const LINES = ['hey everyone', 'anyone up?', 'lol same', 'where is everyone from', 'good evening from here',
    'this room is busy tonight', 'what are you all listening to', 'cannot sleep again', 'hi', 'ok that made me laugh',
    'anyone into old films?', 'brb', 'back', 'nice to meet you all'];

  // A fixed seed gives every run the same people and the same words.
  let seed = 7;
  const rand = () => {
    seed = (seed + 0x6d2b79f5) | 0;
    let x = Math.imul(seed ^ (seed >>> 15), 1 | seed);
    x ^= x + Math.imul(x ^ (x >>> 7), 61 | x);
    return ((x ^ (x >>> 14)) >>> 0) / 4294967296;
  };
  const pick = (list) => list[Math.floor(rand() * list.length)];
  const now = () => Math.floor(Date.now() / 1000);

  const card = (id, since) => {
    const name = `${pick(NAMES)}${id % 7 ? id : ''}`;
    const gender = pick(GENDERS);
    const [location, country] = pick(PLACES);
    const tags = [];
    for (let n = Math.floor(rand() * 4); tags.length < n;) {
      const tag = pick(TAGS);
      if (!tags.includes(tag)) tags.push(tag);
    }
    const c = {
      id, kind: rand() < 0.3 ? 'member' : 'guest', role: 'user', name, age: 18 + Math.floor(rand() * 40), tags,
      online_since: since, avatar_url: `/avatar/v3/${gender || 'unset'}/${name}`, avatar_tier: 'common',
    };
    if (gender) c.gender = gender;
    if (rand() < 0.4) c.about = pick(LINES);
    if (location) c.location = location;
    if (country) c.country = country;
    if (c.kind === 'member' && rand() < 0.5) c.has_photo = true;
    const aura = pick(AURAS);
    if (aura) c.aura = aura;
    return c;
  };

  const online = new Map();
  let nextUserId = 2;
  let nextMsgId = 1;

  const helloFrame = (n, doors = []) => {
    online.clear();
    const start = now() - 3600;
    for (let i = 0; i < n; i++) {
      const c = card(nextUserId++, start + i);
      online.set(c.id, c);
    }
    return JSON.stringify({
      type: 'hello', you: me, online: [me, ...online.values()],
      rooms: [{ id: 1, name: 'The Room' }], rate_limit: { remaining: 20, reset_in_seconds: 10 }, doors,
    });
  };

  const chatFrame = (ts = now()) => {
    const ids = [...online.keys()];
    const sender = online.get(ids[Math.floor(rand() * Math.min(ids.length, 200))]);
    let content = pick(LINES);
    if (rand() < 0.1) content = `@${online.get(pick(ids)).name} ${content}`;
    return { type: 'chat', id: nextMsgId++, room_id: 1, sender_id: sender.id, name: sender.name, content, ts };
  };

  const historyFrame = () => {
    const msgs = [];
    for (let i = 0; i < 20; i++) msgs.push(chatFrame(now() - i * 30));
    return JSON.stringify({ type: 'history', room_id: 1, messages: msgs });
  };

  // churnBatch mixes joins, card edits and leaves in roughly equal parts,
  // as the once-a-second presence batch does, keeping the room size steady.
  const churnBatch = (size) => {
    const lines = [];
    for (let i = 0; i < size; i++) {
      const kind = i % 3;
      if (kind === 0) {
        const c = card(nextUserId++, now());
        online.set(c.id, c);
        lines.push(JSON.stringify({ type: 'presence', event: 'join', user_id: c.id, user: c }));
      } else if (kind === 1) {
        const ids = [...online.keys()];
        const c = { ...online.get(pick(ids)), about: pick(LINES) };
        online.set(c.id, c);
        lines.push(JSON.stringify({ type: 'presence', event: 'update', user_id: c.id, user: c }));
      } else {
        const id = online.keys().next().value;
        online.delete(id);
        lines.push(JSON.stringify({ type: 'presence', event: 'leave', user_id: id }));
      }
    }
    return lines.join('\n');
  };

  const dmLines = (peerId, count) => {
    const lines = [];
    const start = now() - count * 20;
    for (let i = 0; i < count; i++) {
      const mine = rand() < 0.4;
      lines.push(JSON.stringify({
        type: 'dm', id: nextMsgId++, from: mine ? me.id : peerId, to: mine ? peerId : me.id,
        content: pick(LINES), ts: start + i * 20,
      }));
    }
    return lines;
  };

  let socket = null;
  const replies = [];

  // FakeSocket keeps the parts of WebSocket that app.js uses. Replies to
  // commands wait in a queue until the bench delivers them, so a reply
  // never lands inside a measurement.
  class FakeSocket {
    static CONNECTING = 0;
    static OPEN = 1;
    static CLOSING = 2;
    static CLOSED = 3;

    constructor(url) {
      this.url = url;
      this.readyState = 0;
      socket = this;
      setTimeout(() => {
        this.readyState = 1;
        this.onopen?.(new Event('open'));
        if (autoHello) this.onmessage?.(new MessageEvent('message', { data: helloFrame(autoHello) }));
        if (autoHello) setTimeout(deliverReplies, 0);
      }, 0);
    }

    send(text) {
      const frame = JSON.parse(text);
      if (frame.type === 'join' && frame.room_id === 1) replies.push(historyFrame());
    }

    close() {
      this.readyState = 3;
    }
  }
  window.WebSocket = FakeSocket;

  const nextPaint = () => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));

  // deliver hands one socket message to the app and resolves on the frame
  // after it painted. script is the synchronous handler time alone.
  async function deliver(data) {
    const t0 = performance.now();
    socket.onmessage(new MessageEvent('message', { data }));
    const script = performance.now() - t0;
    await nextPaint();
    return { script, paint: performance.now() - t0 };
  }

  function deliverReplies() {
    for (const data of replies.splice(0)) socket.onmessage(new MessageEvent('message', { data }));
  }

  const longTasks = [];
  try {
    new PerformanceObserver((list) => { for (const e of list.getEntries()) longTasks.push(e.duration); })
      .observe({ type: 'longtask', buffered: true });
  } catch { /* longtask not supported */ }
  // Long animation frames (Chromium) cover the whole slow frame, rendering
  // included, and say how long scripts spent forcing style and layout.
  const loafs = [];
  try {
    new PerformanceObserver((list) => { for (const e of list.getEntries()) loafs.push(e); })
      .observe({ type: 'long-animation-frame', buffered: true });
  } catch { /* long-animation-frame not supported */ }
  const paints = {};
  new PerformanceObserver((list) => { for (const e of list.getEntries()) paints[e.name] = e.startTime; })
    .observe({ type: 'paint', buffered: true });
  new PerformanceObserver((list) => { for (const e of list.getEntries()) paints.lcp = e.startTime; })
    .observe({ type: 'largest-contentful-paint', buffered: true });

  // busyRoom sends room messages at rate a second for seconds, grouped by
  // the server's write window, and records frame gaps and long tasks.
  async function busyRoom(rate, seconds, windowMs) {
    const total = rate * seconds;
    const gapMs = 1000 / rate;
    const frames = [];
    let watching = true;
    let last = performance.now();
    const tick = (t) => {
      frames.push(t - last);
      last = t;
      if (watching) requestAnimationFrame(tick);
    };
    requestAnimationFrame(tick);
    longTasks.length = 0;
    const t0 = performance.now();
    let sent = 0;
    for (let w = 0; sent < total; w++) {
      const due = t0 + (w + 1) * windowMs;
      const wait = due - performance.now();
      if (wait > 0) await new Promise((r) => setTimeout(r, wait));
      const lines = [];
      while (sent < total && sent * gapMs < (w + 1) * windowMs) {
        lines.push(JSON.stringify(chatFrame()));
        sent++;
      }
      if (lines.length) socket.onmessage(new MessageEvent('message', { data: lines.join('\n') }));
    }
    await nextPaint();
    watching = false;
    const wall = performance.now() - t0;
    return {
      wall, longTasks: longTasks.length, longest: Math.max(0, ...longTasks),
      slowFrames: frames.slice(1).filter((d) => d > 20).length, frames: frames.length,
    };
  }

  window.__bench = {
    isReady: () => socket?.readyState === 1 && !!document.querySelector('#side'),
    hello: (n, doors) => deliver(helloFrame(n, doors)),
    cardOf: (id) => online.get(id),
    deliverReplies: async () => {
      deliverReplies();
      await nextPaint();
    },
    push: (lines) => deliver(lines.join('\n')),
    churn: (size) => deliver(churnBatch(size)),
    dm: (peerId, count, oneByOne) => (oneByOne ? dmLines(peerId, count) : [dmLines(peerId, count).join('\n')]),
    firstPeer: () => online.keys().next().value,
    busyRoom,
    nodes: () => document.getElementsByTagName('*').length,
    // MDN counts a task over 50 ms as long: it blocks taps and typing.
    resetLongTasks: () => { longTasks.length = 0; loafs.length = 0; },
    longestTask: () => Math.max(0, ...longTasks),
    // The worst blocking time of a slow frame, and the total time scripts
    // forced style and layout in slow frames (layout thrashing).
    loafStats: () => ({
      blocking: Math.max(0, ...loafs.map((e) => e.blockingDuration)),
      forced: loafs.reduce((sum, e) => sum + e.scripts.reduce((s2, x) => s2 + (x.forcedStyleAndLayoutDuration || 0), 0), 0),
    }),
    paints: () => ({ ...paints }),
    loadTimes: () => {
      const nav = performance.getEntriesByType('navigation')[0];
      return { dcl: nav.domContentLoadedEventEnd };
    },
  };
}

// ---------------------------------------------------------------------------
// Browser and page set-up
// ---------------------------------------------------------------------------

// launchBrowser finds Playwright's headless shell, falling back to the
// default channel when it is not in the usual cache folder.
async function launchBrowser() {
  const cache = join(homedir(), 'Library/Caches/ms-playwright');
  const shell = existsSync(cache) && readdirSync(cache).filter((d) => d.startsWith('chromium_headless_shell')).sort().pop();
  const exe = shell && join(cache, shell, 'chrome-headless-shell-mac-arm64/chrome-headless-shell');
  return chromium.launch(exe && existsSync(exe) ? { executablePath: exe } : {});
}

// openRoom loads a fresh page as a returning user and waits until the
// socket is open, so every test starts from the same place.
async function openRoom(env, { autoHello = 0, cpu = 1 } = {}) {
  const context = await env.browser.newContext({ viewport: VIEWPORT });
  const page = await context.newPage();
  const loaded = new Set();
  const unexpected = new Set();
  const faces = new Set();
  const errors = [];
  page.on('pageerror', (e) => errors.push(String(e)));
  page.on('console', (m) => { if (m.type() === 'error' && !m.text().includes('404')) errors.push(m.text()); });
  await routePage(page, env.webFile, loaded, unexpected, faces);
  await page.addInitScript(installFakeServer, { me: ME, autoHello });
  const cdp = await context.newCDPSession(page);
  await cdp.send('Performance.enable');
  await page.goto(`${ORIGIN}/`);
  await page.waitForFunction(() => window.__bench?.isReady());
  if (cpu > 1) await cdp.send('Emulation.setCPUThrottlingRate', { rate: cpu });
  return { context, page, cdp, loaded, unexpected, faces, errors };
}

async function metrics(cdp) {
  const { metrics: list } = await cdp.send('Performance.getMetrics');
  return Object.fromEntries(list.map((m) => [m.name, m.value]));
}

// settledHeap collects garbage first, so the heap shows what the page keeps.
async function settledHeap(page, cdp) {
  await page.waitForTimeout(300);
  await cdp.send('HeapProfiler.collectGarbage');
  return (await metrics(cdp)).JSHeapUsedSize;
}

// timedOnMain runs fn and returns the main thread's busy time meanwhile,
// in ms, from the renderer's own task accounting.
async function timedOnMain(cdp, fn) {
  const before = (await metrics(cdp)).TaskDuration;
  const result = await fn();
  const after = (await metrics(cdp)).TaskDuration;
  return { result, mainMs: (after - before) * 1000 };
}

// ---------------------------------------------------------------------------
// Tests. Each returns one sample: a map of metric name to number.
// ---------------------------------------------------------------------------

async function coldLoad(env) {
  const room = await openRoom(env, { autoHello: 100 });
  await room.page.waitForTimeout(1500); // let LCP settle
  const paints = await room.page.evaluate(() => window.__bench.paints());
  const { dcl } = await room.page.evaluate(() => window.__bench.loadTimes());
  const sizes = { jsRaw: 0, jsGzip: 0, cssRaw: 0, cssGzip: 0 };
  for (const path of room.loaded) {
    const f = env.webFile(path);
    const kind = f.type === 'text/javascript' ? 'js' : f.type === 'text/css' ? 'css' : null;
    if (!kind) continue;
    sizes[`${kind}Raw`] += f.body.length;
    sizes[`${kind}Gzip`] += f.gzip;
  }
  return { room, sample: { fcp: paints['first-contentful-paint'], lcp: paints.lcp, dcl, ...sizes } };
}

async function enterRoom(env, n, cpu) {
  const room = await openRoom(env, { cpu });
  await room.page.evaluate(() => window.__bench.resetLongTasks());
  const { result, mainMs } = await timedOnMain(room.cdp, () => room.page.evaluate((count) => window.__bench.hello(count), n));
  await room.page.evaluate(() => window.__bench.deliverReplies());
  const heap = await settledHeap(room.page, room.cdp);
  const nodes = await room.page.evaluate(() => window.__bench.nodes());
  const longest = await room.page.evaluate(() => window.__bench.longestTask());
  const loaf = await room.page.evaluate(() => window.__bench.loafStats());
  return { room, sample: { paint: result.paint, script: result.script, main: mainMs, longest, loafBlocking: loaf.blocking, forcedLayout: loaf.forced, nodes, heapMB: heap / 1e6 } };
}

async function churn(env, cpu) {
  const room = await openRoom(env, { cpu });
  await room.page.evaluate(() => window.__bench.hello(1000));
  await room.page.evaluate(() => window.__bench.deliverReplies());
  const per = [];
  const paints = [];
  for (let i = 0; i < CHURN_BATCHES; i++) {
    const { result, mainMs } = await timedOnMain(room.cdp, () => room.page.evaluate((size) => window.__bench.churn(size), CHURN_LINES));
    per.push(mainMs);
    paints.push(result.paint);
  }
  return { room, sample: { mainAvg: average(per), mainMax: Math.max(...per), paintAvg: average(paints), paintMax: Math.max(...paints) } };
}

async function busy(env, cpu) {
  const room = await openRoom(env, { cpu });
  await room.page.evaluate(() => window.__bench.hello(1000));
  await room.page.evaluate(() => window.__bench.deliverReplies());
  // The room is the Lounge tab; Tonight shows first.
  await room.page.evaluate(() => [...document.querySelectorAll('.main-tabs .tab')].find((b) => b.textContent.startsWith('Lounge'))?.click());
  const heapBefore = await settledHeap(room.page, room.cdp);
  const before = await metrics(room.cdp);
  const r = await room.page.evaluate((a) => window.__bench.busyRoom(...a), [BUSY_RATE, BUSY_SECONDS, BUSY_WINDOW_MS]);
  const after = await metrics(room.cdp);
  const heapAfter = await settledHeap(room.page, room.cdp);
  return {
    room,
    sample: {
      longTasks: r.longTasks, longest: r.longest, slowFrames: r.slowFrames,
      busyPct: ((after.TaskDuration - before.TaskDuration) * 1000 / r.wall) * 100,
      layouts: after.LayoutCount - before.LayoutCount, styles: after.RecalcStyleCount - before.RecalcStyleCount,
      heapBeforeMB: heapBefore / 1e6, heapAfterMB: heapAfter / 1e6,
    },
  };
}

// openBenchChat knocks on the first person Tonight lists and has the door
// open, so the chat is ready for messages. It returns their id.
async function openBenchChat(page) {
  const peer = await page.evaluate(() => {
    const knock = document.querySelector('#side [data-key^="knock-"]');
    knock.click();
    return Number(knock.dataset.key.slice('knock-'.length));
  });
  await page.evaluate((id) => window.__bench.push([
    JSON.stringify({ type: 'dm', id: 1e9, from: 1, to: id, content: 'hi', knock: true, ts: Math.floor(Date.now() / 1000) }),
    JSON.stringify({ type: 'door', with: window.__bench.cardOf(id) }),
  ]), peer);
  await page.waitForSelector(`#side .convo[data-peer="${peer}"][data-phase="open"]`);
  await page.waitForTimeout(200);
  return peer;
}

// dmChat opens an already-open chat with one person, then draws DM_COUNT
// messages: once as one batch (a burst after a reconnect) and once one
// message at a time (a lively chat).
async function dmChat(env) {
  const room = await openRoom(env);
  const { page } = room;
  await page.evaluate(() => window.__bench.hello(1000));
  await page.evaluate(() => window.__bench.deliverReplies());
  const peer = await openBenchChat(page);
  const burst = await page.evaluate(async ([id, n]) => window.__bench.push(window.__bench.dm(id, n, false)), [peer, DM_COUNT]);
  const each = await page.evaluate(async ([id, n]) => {
    const times = [];
    for (const line of window.__bench.dm(id, n, true)) times.push((await window.__bench.push([line])).script);
    return times;
  }, [peer, DM_COUNT]);
  const drawn = await page.evaluate(() => document.querySelectorAll('#bubbles .msg').length);
  return { room, sample: { burst: burst.paint, eachAvg: average(each), eachMax: Math.max(...each), drawn } };
}

// faceImages enters a room of n and waits until the people pane has built
// every card in idle time, then counts the face images the page asked
// for. Cards off screen skip drawing (content-visibility), so their faces
// should not load until they are scrolled into view.
async function faceImages(env, n) {
  const room = await openRoom(env);
  await room.page.evaluate((count) => window.__bench.hello(count), n);
  await room.page.evaluate(() => window.__bench.deliverReplies());
  await room.page.waitForTimeout(IMAGES_SETTLE_MS);
  return { room, sample: { faces: room.faces.size } };
}

// ---------------------------------------------------------------------------
// Running and reporting
// ---------------------------------------------------------------------------

const average = (xs) => xs.reduce((a, b) => a + b, 0) / xs.length;

function median(xs) {
  const s = [...xs].sort((a, b) => a - b);
  const mid = s.length >> 1;
  return s.length % 2 ? s[mid] : (s[mid - 1] + s[mid]) / 2;
}

// repeat runs a test in a fresh page each time and closes the page after,
// keeping any unplanned requests and page errors for the report.
async function repeat(runs, test, problems) {
  const samples = [];
  for (let i = 0; i < runs; i++) {
    const { room, sample } = await test();
    for (const u of room.unexpected) problems.add(`unexpected request: ${u}`);
    for (const e of room.errors) problems.add(`page error: ${e}`);
    await room.context.close();
    samples.push(sample);
  }
  return samples;
}

// LOWER_IS_WORSE marks metrics where the worst run is the smallest one.
const LOWER_IS_WORSE = new Set(['drawn']);

function summarize(samples, key) {
  const xs = samples.map((s) => s[key]);
  return { median: median(xs), worst: LOWER_IS_WORSE.has(key) ? Math.min(...xs) : Math.max(...xs) };
}

const formatNumber = (x) => (x == null || Number.isNaN(x) ? '-' : Math.abs(x) >= 100 ? x.toFixed(0) : x.toFixed(1));

function table(rows) {
  const head = ['Test', 'Metric', 'Unit', 'Laptop med', 'Laptop worst', 'Phone med', 'Phone worst'];
  const body = rows.map((r) => [r.test, r.metric, r.unit, formatNumber(r.laptop?.median), formatNumber(r.laptop?.worst),
    formatNumber(r.phone?.median), formatNumber(r.phone?.worst)]);
  const widths = head.map((h, i) => Math.max(h.length, ...body.map((b) => b[i].length)));
  const line = (cells) => cells.map((c, i) => (i < 3 ? c.padEnd(widths[i]) : c.padStart(widths[i]))).join('  ');
  return [line(head), widths.map((w) => '-'.repeat(w)).join('  '), ...body.map(line)].join('\n');
}

// METRICS names each number in the table: [test, sample key, label, unit].
const METRICS = {
  load: [['fcp', 'First Contentful Paint', 'ms'], ['lcp', 'Largest Contentful Paint', 'ms'],
    ['dcl', 'DOMContentLoaded', 'ms'], ['jsRaw', 'JS bytes', 'KB'], ['jsGzip', 'JS bytes gzip -9', 'KB'],
    ['cssRaw', 'CSS bytes', 'KB'], ['cssGzip', 'CSS bytes gzip -9', 'KB']],
  enter: [['paint', 'hello to painted frame', 'ms'], ['script', 'hello handler (script only)', 'ms'],
    ['main', 'main thread busy', 'ms'], ['longest', 'longest task (0 = none over 50 ms)', 'ms'], ['loafBlocking', 'slow frame blocking time (LoAF)', 'ms'], ['forcedLayout', 'forced style and layout in slow frames', 'ms'], ['nodes', 'DOM nodes after', 'count'], ['heapMB', 'JS heap after (GC)', 'MB']],
  churn: [['mainAvg', 'main thread per batch (avg)', 'ms'], ['mainMax', 'main thread per batch (max)', 'ms'],
    ['paintAvg', 'batch to painted frame (avg)', 'ms'], ['paintMax', 'batch to painted frame (max)', 'ms']],
  busy: [['longTasks', 'long tasks > 50 ms', 'count'], ['longest', 'longest task', 'ms'],
    ['slowFrames', 'frames slower than 20 ms', 'count'], ['busyPct', 'main thread busy', '%'],
    ['layouts', 'LayoutCount delta', 'count'], ['styles', 'RecalcStyleCount delta', 'count'],
    ['heapBeforeMB', 'JS heap before (GC)', 'MB'], ['heapAfterMB', 'JS heap after (GC)', 'MB']],
  dm: [['burst', `${DM_COUNT} DMs in one message to painted frame`, 'ms'],
    ['eachAvg', `${DM_COUNT} DMs one by one, handler per message (avg)`, 'ms'],
    ['eachMax', `${DM_COUNT} DMs one by one, handler per message (max)`, 'ms'], ['drawn', 'bubbles drawn', 'count']],
  faces: [['faces', 'face images requested', 'count']],
};

function rowsFor(test, group, laptop, phone) {
  return METRICS[group].map(([key, metric, unit]) => {
    const scale = unit === 'KB' ? (v) => v / 1024 : (v) => v;
    const scaled = (samples) => samples && samples.map((s) => ({ ...s, [key]: scale(s[key]) }));
    return {
      test, metric, unit,
      laptop: laptop && summarize(scaled(laptop), key),
      phone: phone && summarize(scaled(phone), key),
    };
  });
}

// profileScenario records a CPU profile of one test on the phone setting
// and prints the functions with the most self time.
async function profileScenario(env, name) {
  const room = await openRoom(env, { cpu: PHONE_CPU });
  const { page, cdp } = room;
  const warm = name === 'hello5000' ? 0 : 1000;
  if (warm) {
    await page.evaluate((n) => window.__bench.hello(n), warm);
    await page.evaluate(() => window.__bench.deliverReplies());
  }
  const peer = name === 'dm' ? await openBenchChat(page) : 0;
  await cdp.send('Profiler.enable');
  await cdp.send('Profiler.setSamplingInterval', { interval: 100 });
  await cdp.send('Profiler.start');
  if (name === 'hello5000') await page.evaluate(() => window.__bench.hello(5000));
  if (name === 'churn') for (let i = 0; i < CHURN_BATCHES; i++) await page.evaluate((s) => window.__bench.churn(s), CHURN_LINES);
  if (name === 'busy') await page.evaluate((a) => window.__bench.busyRoom(...a), [BUSY_RATE, BUSY_SECONDS, BUSY_WINDOW_MS]);
  if (name === 'dm') await page.evaluate(([id, n]) => window.__bench.push(window.__bench.dm(id, n, false)), [peer, DM_COUNT]);
  const { profile } = await cdp.send('Profiler.stop');
  await room.context.close();
  return profile;
}

function topSelfTime(profile, limit = 15) {
  const byId = new Map(profile.nodes.map((n) => [n.id, n]));
  const self = new Map();
  for (let i = 0; i < profile.samples.length; i++) {
    const f = byId.get(profile.samples[i]).callFrame;
    const key = `${f.functionName || '(anonymous)'} ${f.url.replace(ORIGIN, '')}:${f.lineNumber + 1}`;
    self.set(key, (self.get(key) || 0) + (profile.timeDeltas[i] || 0));
  }
  const total = [...self.values()].reduce((a, b) => a + b, 0);
  return [...self].sort((a, b) => b[1] - a[1]).slice(0, limit)
    .map(([key, us]) => `${(us / 1000).toFixed(1).padStart(8)} ms  ${((us / total) * 100).toFixed(1).padStart(5)}%  ${key}`)
    .join('\n');
}

async function main() {
  const opts = parseArgs(process.argv.slice(2));
  const runs = opts.quick ? 1 : opts.runs;
  const browser = await launchBrowser();
  const env = { browser, webFile: createFileReader(opts.web) };
  const problems = new Set();
  const out = [];
  const say = (s) => {
    out.push(s);
    console.log(s);
  };

  if (opts.profile) {
    const profile = await profileScenario(env, opts.profile);
    const file = opts.out || `uibench-${opts.profile}.cpuprofile`;
    writeFileSync(file, JSON.stringify(profile));
    say(`CPU profile of ${opts.profile} (phone, ${PHONE_CPU}x slower CPU) saved to ${file}\nTop self time:`);
    say(topSelfTime(profile));
    await browser.close();
    return;
  }

  say(`Drift UI benchmark, ${new Date().toISOString()}`);
  say(`Chromium ${browser.version()} headless, viewport ${VIEWPORT.width}x${VIEWPORT.height}, ${runs} runs each, fresh page per run.`);
  say(`Web folder: ${opts.web}`);
  say(`Phone = Emulation.setCPUThrottlingRate ${PHONE_CPU}. No server: files from the web folder, fake WebSocket in the page.\n`);

  const rows = [];
  const progress = (s) => process.stderr.write(`${s}\n`);

  progress('cold load');
  const load = await repeat(runs, () => coldLoad(env), problems);
  rows.push(...rowsFor('1 cold load', 'load', load, null));

  for (const n of ONLINE_SIZES) {
    progress(`enter room, ${n} online`);
    const laptop = await repeat(runs, () => enterRoom(env, n, 1), problems);
    const phone = await repeat(runs, () => enterRoom(env, n, PHONE_CPU), problems);
    rows.push(...rowsFor(`2 enter, ${n} online`, 'enter', laptop, phone));
  }

  progress('join/leave churn');
  rows.push(...rowsFor(`3 churn, ${CHURN_BATCHES}x${CHURN_LINES} presence, 1000 online`, 'churn',
    await repeat(runs, () => churn(env, 1), problems), await repeat(runs, () => churn(env, PHONE_CPU), problems)));

  progress('busy room');
  rows.push(...rowsFor(`4 busy room, ${BUSY_RATE}/s for ${BUSY_SECONDS}s, 1000 online`, 'busy',
    await repeat(runs, () => busy(env, 1), problems), await repeat(runs, () => busy(env, PHONE_CPU), problems)));

  progress('dm chat');
  rows.push(...rowsFor(`5 DM chat, 1000 online`, 'dm', await repeat(runs, () => dmChat(env), problems), null));

  for (const n of IMAGE_SIZES) {
    progress(`face images, ${n} online`);
    rows.push(...rowsFor(`6 faces, ${n} online`, 'faces', await repeat(runs, () => faceImages(env, n), problems), null));
  }

  say(table(rows));
  say(problems.size ? `\nProblems seen:\n${[...problems].map((p) => `  ${p}`).join('\n')}` : '\nNo unexpected requests or page errors.');
  await browser.close();
  if (opts.out) writeFileSync(opts.out, `${out.join('\n')}\n`);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
