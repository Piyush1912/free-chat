// The browser side: one Chromium for the run, and a "person" per test user.
// A person is a browser context with its own storage and its own made-up
// address (X-Forwarded-For), so two people never share a login or a
// sign-up limit. Every console error and page error a person's tabs hit
// is kept, and fails the test.

import { chromium } from 'playwright-core';
import { existsSync, readdirSync } from 'node:fs';
import { homedir } from 'node:os';
import { join } from 'node:path';

// chromiumPath finds the headless shell `npx playwright-core install
// --only-shell chromium` downloads, or null to let Playwright decide.
function chromiumPath() {
  const cache = join(homedir(), 'Library/Caches/ms-playwright');
  const linuxCache = join(homedir(), '.cache/ms-playwright');
  for (const dir of [cache, linuxCache]) {
    if (!existsSync(dir)) continue;
    const shell = readdirSync(dir).filter((d) => d.startsWith('chromium_headless_shell')).sort().pop();
    if (!shell) continue;
    for (const sub of ['chrome-headless-shell-mac-arm64', 'chrome-headless-shell-mac-x64', 'chrome-headless-shell-linux64']) {
      const bin = join(dir, shell, sub, 'chrome-headless-shell');
      if (existsSync(bin)) return bin;
    }
  }
  return null;
}

export async function launchBrowser({ headed = false } = {}) {
  const executablePath = headed ? undefined : chromiumPath() ?? undefined;
  return chromium.launch({ headless: !headed, executablePath, args: ['--disable-features=LocalNetworkAccessChecks', '--autoplay-policy=no-user-gesture-required', '--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream'] });
}

// watchSockets runs in every page before the app. It keeps each WebSocket
// the app opens and counts the frames by type, so a test can wait for the
// server's hello, drop the socket from the page side, or hand the page a
// frame. It does not change what the app sees.
function watchSockets() {
  const Native = window.WebSocket;
  const e2e = { sockets: [], hellos: 0, frames: {} };
  window.__e2e = e2e;
  window.WebSocket = class extends Native {
    constructor(...args) {
      super(...args);
      e2e.sockets.push(this);
      this.addEventListener('message', (e) => {
        for (const line of String(e.data).split('\n')) {
          let type;
          try { type = JSON.parse(line).type; } catch { continue; }
          e2e.frames[type] = (e2e.frames[type] || 0) + 1;
          if (type === 'hello') e2e.hellos++;
        }
      });
    }
  };
}

const PHONE = { width: 375, height: 812 };
const DESKTOP = { width: 1280, height: 900 };

// A failed request logs "Failed to load resource" as a console error. A
// test that expects a refusal (a 409, a 500 it caused) says so with
// expectHttpError; any other one fails the test.
const FAILED_RESOURCE = /^(Failed to load resource|WebSocket connection to)/;

// isRuntimeInfo is an informational line from the MediaPipe face detector's
// WebAssembly runtime (web/media/blur.js), which prints everything to
// console.error ("INFO: Created TensorFlow Lite XNNPACK delegate for CPU.").
// Only INFO lines from that one runtime pass; its errors still fail a test.
const isRuntimeInfo = (text, url) => url.includes('/vendor/mediapipe/') && text.startsWith('INFO:');

// Console lines can carry a socket URL with the session token in it; it
// never reaches the test output.
const redact = (text) => text.replace(/token=[^&\s'"]+/g, 'token=[hidden]');

// createPerson opens a context for one test user. ip is their made-up
// address; label names them in errors.
export async function createPerson(browser, { base, ip, label, phone = false }) {
  const ctx = await browser.newContext({
    baseURL: base,
    viewport: phone ? PHONE : DESKTOP,
    isMobile: false,
    hasTouch: phone,
    extraHTTPHeaders: { 'X-Forwarded-For': ip },
    permissions: ['clipboard-read', 'clipboard-write'],
  });
  await ctx.addInitScript(watchSockets);
  const errors = [];
  const allowed = [];
  const watch = (page) => {
    page.setDefaultTimeout(8000);
    page.on('pageerror', (e) => errors.push(`${label}: page error: ${e.message}`));
    page.on('console', (m) => {
      if (m.type() !== 'error') return;
      const url = m.location()?.url || '';
      const text = m.text();
      if (FAILED_RESOURCE.test(text) && allowed.some((part) => url.includes(part) || text.includes(part))) return;
      if (isRuntimeInfo(text, url)) return;
      errors.push(redact(`${label}: console error: ${text}${url ? ` (${url})` : ''}`));
    });
  };
  ctx.on('page', watch);
  const page = await ctx.newPage();
  return {
    label, ip, ctx, page, errors,
    expectHttpError(urlPart) { allowed.push(urlPart); },
    async newTab() { return ctx.newPage(); },
    async close() { await ctx.close().catch(() => {}); },
  };
}
