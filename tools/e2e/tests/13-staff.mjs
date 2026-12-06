// Staff against the real server: two-step sign-in and the attack
// switches. The suite's server makes a fresh admin for each run
// (lib/server.mjs SUITE_ADMIN); the codes come from lib/totp.mjs, the same
// maths an authenticator app runs.

import { assert, seen, toastSeen, until } from '../lib/check.mjs';
import { RUN, apiFor, enterWithToken, openDoor, openMe, uniqueName, waitPhase } from '../lib/drift.mjs';
import { SUITE_ADMIN } from '../lib/server.mjs';
import { test } from '../lib/suite.mjs';
import { createAuthenticator } from '../lib/totp.mjs';

const form = 'form.make-card';
const submit = `${form} button[type=submit]`;
const deskMain = '.desk main';
const row = (page, text) => page.locator(`${deskMain} .table > *`, { hasText: text }).first();

// adminApp is the suite admin's authenticator once two-step is on. The
// first test turns it on through the screens; a test run alone turns it on
// through the API instead.
let adminApp = null;
// adminToken is a signed-in admin session, kept so a later test does not
// wait up to 30 seconds for a fresh code.
let adminToken = '';

// adminApi signs the suite admin in, with two-step on, for tests that need
// a real staff action.
async function adminApi(t, ip) {
  if (adminToken) return apiFor(t.base, ip, adminToken);
  const api = apiFor(t.base, ip);
  if (!adminApp) {
    const first = await login(api, SUITE_ADMIN);
    const staff = apiFor(t.base, ip, first.data.token);
    const setup = await staff('POST', '/staff/two-step/start');
    adminApp = createAuthenticator(setup.data.secret);
    const on = await staff('POST', '/staff/two-step/on', { code: await adminApp.nextCode() });
    assert(on.status === 204, `two-step on: ${on.status} ${JSON.stringify(on.data)}`);
  }
  const res = await login(api, SUITE_ADMIN, await adminApp.nextCode());
  assert(res.status === 200, `admin login: ${res.status} ${JSON.stringify(res.data)}`);
  adminToken = res.data.token;
  return apiFor(t.base, ip, adminToken);
}

const login = (api, who, code) => api('POST', '/auth/login', { email: who.email, password: who.password, accept_terms: true, code });

export default [
  test('staff: two-step sign-in and the attack switches', [
    'DESK-34', 'DESK-35', 'DESK-36', 'DESK-37', 'DESK-38', 'DESK-39', 'DESK-40', 'DESK-41', 'DESK-42', 'DESK-43', 'DESK-44',
  ], async (t) => {
    const p = await t.person({ label: 'Ada', kind: 'visitor' });
    const api = apiFor(t.base, p.ip);
    p.expectHttpError('/admin/');
    p.expectHttpError('/staff/two-step/on');
    p.expectHttpError('/auth/login');

    t.step('a password alone signs in, but no staff tool answers');
    const first = await login(api, SUITE_ADMIN);
    assert(first.status === 200, `admin login: ${first.status} ${JSON.stringify(first.data)}`);
    const before = await apiFor(t.base, p.ip, first.data.token)('GET', '/admin/overview');
    assert(before.status === 403 && before.data.code === 'two_step_needed', `overview before two-step: ${before.status} ${JSON.stringify(before.data)}`);
    await enterWithToken(p.page, first.data.token);
    await p.page.goto('/#desk');
    await seen(p.page, `${deskMain} .error-state`, { text: 'two-step sign-in first' });

    t.step('set up two-step in Me: a wrong code is refused, the right one signs out');
    await p.page.goto('/');
    await seen(p.page, '.me-pill');
    await openMe(p.page, 'Two-step sign-in');
    const key = (await (await seen(p.page, 'dialog[open] .two-step-key')).textContent()).replace(/\s/g, '');
    assert(/^[A-Z2-7]{32}$/.test(key), `setup key: ${key}`);
    const link = await p.page.locator('dialog[open] .two-step a').getAttribute('href');
    assert(link.startsWith('otpauth://totp/') && link.includes(`secret=${key}`), `setup link: ${link}`);
    const app = createAuthenticator(key);
    adminApp = app;
    await p.page.fill('dialog[open] input[name=code]', '000000');
    await p.page.locator('dialog[open] button[type=submit]').click();
    await seen(p.page, 'dialog[open] .error-text', { text: 'That code is wrong or already used' });
    await p.page.fill('dialog[open] input[name=code]', await app.nextCode());
    await p.page.locator('dialog[open] button[type=submit]').click();
    await seen(p.page, `${form} .error-text`, { text: 'Two-step sign-in is on. Sign in again' });
    const old = await apiFor(t.base, p.ip, first.data.token)('GET', '/me');
    assert(old.status === 401, `the session from before two-step still works: ${old.status}`);

    t.step('signing in asks for the code in place, keeping the password');
    await p.page.click(`${form} .enter-tabs [data-mode=signin]`);
    await p.page.fill(`${form} input[name=email]`, SUITE_ADMIN.email);
    await p.page.fill(`${form} input[name=password]`, SUITE_ADMIN.password);
    await p.page.click(submit);
    await seen(p.page, `${form} input[name=code]`);
    assert(await p.page.inputValue(`${form} input[name=password]`) === SUITE_ADMIN.password, 'the password was emptied');
    await p.page.fill(`${form} input[name=code]`, '123456');
    await p.page.click(submit);
    await seen(p.page, `${form} [data-error=code]`, { text: 'That code is wrong or already used' });
    await p.page.fill(`${form} input[name=code]`, await app.nextCode());
    await p.page.click(submit);
    await seen(p.page, '.me-pill');

    t.step('the control panel works now; Me says two-step is on');
    await openMe(p.page, 'Two-step sign-in');
    await seen(p.page, 'dialog[open] .dlg', { text: 'Two-step sign-in is on' });
    await p.page.keyboard.press('Escape');
    await p.page.goto('/#desk');
    await seen(p.page, '.overview .tiles');

    t.step('pause new accounts: sign-ups are refused with a plain message, then turn back on');
    await p.page.locator('.desk nav button', { hasText: 'Switches' }).click();
    await row(p.page, 'New accounts').locator('button', { hasText: 'Pause' }).click();
    await toastSeen(p.page, 'New accounts: paused.');
    await seen(row(p.page, 'New accounts'), '.tag', { text: 'Paused' });
    const stranger = apiFor(t.base, '198.18.7.7');
    const name = uniqueName('paused');
    const refused = await stranger('POST', '/auth/register', {
      name, gender: 'female', age: 25, tags: [], accept_terms: true, website: '', proof: {}, email: `${name}@e2e.example.test`, password: 'a-good-password',
    });
    assert(refused.status === 503 && /new accounts are paused/.test(refused.data.error), `register while paused: ${refused.status} ${JSON.stringify(refused.data)}`);
    await row(p.page, 'New accounts').locator('button', { hasText: 'Turn back on' }).click();
    await toastSeen(p.page, 'New accounts: back on.');
    await seen(row(p.page, 'New accounts'), '.tag', { text: 'On' });

    t.step('a new moderator is held at the same gate; the admin can reset two-step');
    adminToken = (await login(api, SUITE_ADMIN, await app.nextCode())).data.token;
    const admin = apiFor(t.base, p.ip, adminToken);
    const mod = { email: `${uniqueName('mod')}@e2e.example.test`, password: 'a-good-password' };
    const made = await admin('POST', '/admin/staff', { name: uniqueName('mod'), gender: 'male', age: 30, email: mod.email, password: mod.password, role: 'moderator', accept_terms: true });
    assert(made.status === 201, `create moderator: ${made.status} ${JSON.stringify(made.data)}`);
    const modToken = (await login(api, mod)).data.token;
    const modTry = await apiFor(t.base, p.ip, modToken)('GET', '/admin/reports');
    assert(modTry.status === 403 && modTry.data.code === 'two_step_needed', `moderator before two-step: ${modTry.status}`);
    const reset = await admin('POST', `/admin/users/${made.data.id}/two-step/reset`);
    assert(reset.status === 204, `reset: ${reset.status}`);
    const audit = await admin('GET', '/admin/audit');
    const kinds = audit.data.map((a) => a.action);
    assert(kinds.includes('set_switch') && kinds.includes('reset_two_step'), `audit: ${kinds.slice(0, 6)}`);
  }),

  test('staff: a ban during an open chat', ['SESSION-11', 'CHAT-14'], async (t) => {
    const a = await t.person({ label: 'Bea', kind: 'member' });
    const b = await t.person({ label: 'Cal', kind: 'member' });
    await openDoor(a, b, a.user, b.user);
    const admin = await adminApi(t, '198.18.9.9');
    const ban = await admin('POST', `/admin/users/${b.user.id}/ban`, { minutes: 60, reason: 'e2e: ban during a chat' });
    assert(ban.status === 204, `ban: ${ban.status} ${JSON.stringify(ban.data)}`);
    t.step('the banned person lands on the enter card with the reason, never a blank page');
    await seen(b.page, `${form} .error-text`, { text: 'You have been banned.' });
    t.step('the other side sees the chat end');
    await waitPhase(a.page, b.user.id, 'gone');
    t.step('a reload stays out: the saved login is refused');
    b.expectHttpError('/me');
    await b.page.reload();
    await seen(b.page, form);
    const again = await login(apiFor(t.base, b.ip), b);
    assert(again.status === 403, `a banned member signed in again: ${again.status}`);
  }),

  test('staff: a page error reaches the control panel, without what anyone typed', ['DESK-45'], async (t) => {
    const p = await t.person({ label: 'Dov' });
    const marker = `e2e page error ${RUN}`;
    await p.page.evaluate((m) => { setTimeout(() => { throw new Error(m); }); }, marker);
    await until(() => p.errors.length > 0, 'the page error');
    // The suite fails a test on any page error; this one was on purpose.
    p.errors.splice(0);
    const admin = await adminApi(t, '198.18.9.10');
    let found;
    await until(async () => {
      const o = await admin('GET', '/admin/overview');
      found = o.data.page_errors.find((e) => e.message.includes(marker));
      return found;
    }, 'the error on the overview');
    // Code run by the test has no script file, so source is empty here; a
    // real error carries "/file.js line:col" (unit test in Go).
    assert(found.count === 1 && !found.source.includes('?'), `page error: ${JSON.stringify(found)}`);
  }),

  test('staff: taps are counted by name, and nothing says who', ['DESK-46'], async (t) => {
    const admin = await adminApi(t, '198.18.9.11');
    const before = (await admin('GET', '/admin/overview')).data.taps_24h;
    const p = await t.person({ label: 'Eli' });
    const sent = p.page.waitForRequest((r) => r.url().endsWith('/events'));
    await p.page.click('#room-head .room-switch');
    await seen(p.page, 'dialog[open] .rooms-sheet');
    await p.page.keyboard.press('Escape');
    // A hidden tab sends what it counted.
    await p.page.evaluate(() => {
      Object.defineProperty(document, 'hidden', { configurable: true, get: () => true });
      document.dispatchEvent(new Event('visibilitychange'));
    });
    // A beacon's body is not readable here; the request going out, and the
    // count on the server, are what is checked. The body is only names and
    // counts (web/core/events.js; uievents drops anything else).
    await sent;
    await until(async () => {
      const after = (await admin('GET', '/admin/overview')).data.taps_24h;
      return (after.rooms_open || 0) > (before.rooms_open || 0);
    }, 'the tap on the overview');
  }),
];
