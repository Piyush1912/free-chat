// Staff against the real server: two-step sign-in and the attack
// switches. The suite's server makes a fresh admin for each run
// (lib/server.mjs SUITE_ADMIN); the codes come from lib/totp.mjs, the same
// maths an authenticator app runs.

import { assert, seen, toastSeen } from '../lib/check.mjs';
import { apiFor, enterWithToken, openMe, uniqueName } from '../lib/drift.mjs';
import { SUITE_ADMIN } from '../lib/server.mjs';
import { test } from '../lib/suite.mjs';
import { createAuthenticator } from '../lib/totp.mjs';

const form = 'form.make-card';
const submit = `${form} button[type=submit]`;
const deskMain = '.desk main';
const row = (page, text) => page.locator(`${deskMain} .table > *`, { hasText: text }).first();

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
    const admin = apiFor(t.base, p.ip, (await login(api, SUITE_ADMIN, await app.nextCode())).data.token);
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
];
