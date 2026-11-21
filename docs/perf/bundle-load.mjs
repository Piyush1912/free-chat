// Load timing of the Drift home page: median FCP, DOMContentLoaded,
// app-rendered time, JS request count, bytes over the network and how many
// requests reached the server, over N runs per server.
// REPEAT=1 measures a repeat visit instead of a cold one: each run loads
// the page once with the cache on, then measures a second load.
import { chromium } from 'playwright-core';
import { readdirSync } from 'node:fs';
import { homedir } from 'node:os';
const [N, ...targets] = process.argv.slice(2); // label=url pairs
const cache = `${homedir()}/Library/Caches/ms-playwright`;
const shell = readdirSync(cache).filter((d) => d.startsWith('chromium_headless_shell')).sort().pop();
const browser = await chromium.launch({ executablePath: `${cache}/${shell}/chrome-headless-shell-mac-arm64/chrome-headless-shell` });
const median = (xs) => { const s = [...xs].sort((a, b) => a - b); const m = s.length >> 1; return s.length % 2 ? s[m] : (s[m - 1] + s[m]) / 2; };

async function loadOnce(url) {
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 860 } });
  const page = await ctx.newPage();
  const cdp = await ctx.newCDPSession(page);
  await cdp.send('Network.enable');
  const repeat = process.env.REPEAT === '1';
  await cdp.send('Network.setCacheDisabled', { cacheDisabled: !repeat });
  // THROTTLE=slow4g applies Lighthouse's mobile profile: 150 ms round
  // trip, 1.6 Mbit/s down, 750 kbit/s up.
  if (process.env.THROTTLE === 'slow4g') {
    await cdp.send('Network.emulateNetworkConditions', { offline: false, latency: 150, downloadThroughput: 1.6e6 / 8, uploadThroughput: 750e3 / 8 });
  }
  if (repeat) {
    await page.goto(url, { waitUntil: 'load' });
    await page.waitForFunction(() => document.querySelector('#app')?.children.length > 0, null, { timeout: 60000 });
  }
  // Counted from CDP for this server only (not Google Fonts): a response
  // served from the browser cache never reaches the network; a 304 does,
  // with headers only.
  const origin = new URL(url).origin;
  const ours = new Set(), cached = new Set(), sizes = new Map();
  let js = 0; const errors = [], encodings = new Set();
  cdp.on('Network.requestWillBeSent', (e) => { if (e.request.url.startsWith(origin)) ours.add(e.requestId); });
  cdp.on('Network.requestServedFromCache', (e) => cached.add(e.requestId));
  cdp.on('Network.responseReceived', (e) => {
    if (e.response.fromDiskCache) cached.add(e.requestId);
    const enc = e.response.headers['content-encoding'] || e.response.headers['Content-Encoding'];
    if (enc && ours.has(e.requestId)) encodings.add(enc);
  });
  cdp.on('Network.loadingFinished', (e) => sizes.set(e.requestId, e.encodedDataLength));
  page.on('request', (r) => { if (r.resourceType() === 'script') js++; });
  page.on('pageerror', (e) => errors.push(e.message));
  await page.goto(url, { waitUntil: 'load' });
  await page.waitForFunction(() => document.querySelector('#app')?.children.length > 0, null, { timeout: 60000 });
  const t = await page.evaluate(async () => {
    const nav = performance.getEntriesByType('navigation')[0];
    // A fast load can finish before the paint entry is recorded.
    const fcp = await new Promise((resolve) => {
      new PerformanceObserver((list) => {
        const hit = list.getEntriesByName('first-contentful-paint')[0];
        if (hit) resolve(hit);
      }).observe({ type: 'paint', buffered: true });
      setTimeout(() => resolve(undefined), 5000);
    });
    const scripts = performance.getEntriesByType('resource').filter((r) => r.initiatorType === 'script' || r.name.endsWith('.js'));
    return { fcp: fcp ? fcp.startTime : NaN, dcl: nav.domContentLoadedEventEnd, load: nav.loadEventEnd,
      jsBytes: scripts.reduce((s, r) => s + r.transferSize, 0) };
  });
  await ctx.close();
  const hits = [...ours].filter((id) => !cached.has(id));
  const bytes = hits.reduce((sum, id) => sum + (sizes.get(id) || 0), 0);
  return { ...t, js, network: hits.length, bytes, encodings: [...encodings], errors };
}

const results = Object.fromEntries(targets.map((t) => [t.split('=')[0], []]));
for (const t of targets) await loadOnce(t.split('=')[1]); // warm the servers, discarded
for (let i = 0; i < Number(N); i++) {
  for (const t of (i % 2 ? [...targets].reverse() : targets)) {
    const [label, url] = t.split('=');
    results[label].push(await loadOnce(url));
  }
}
for (const [label, runs] of Object.entries(results)) {
  const errs = runs.flatMap((r) => r.errors);
  console.log(`${label}: runs=${runs.length} fcp_ms=${median(runs.map((r) => r.fcp)).toFixed(1)} dcl_ms=${median(runs.map((r) => r.dcl)).toFixed(1)} load_ms=${median(runs.map((r) => r.load)).toFixed(1)} js_requests=${median(runs.map((r) => r.js))} js_transfer_bytes=${median(runs.map((r) => r.jsBytes))} network_requests=${median(runs.map((r) => r.network))} bytes_over_network=${median(runs.map((r) => r.bytes))} encodings=${[...new Set(runs.flatMap((r) => r.encodings))].join('+')} page_errors=${errs.length}${errs.length ? ' ' + errs[0] : ''}`);
}
await browser.close();
