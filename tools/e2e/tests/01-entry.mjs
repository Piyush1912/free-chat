// The enter screen: Guest, Create account and Sign in, every check the
// form or the server makes, the proof of work wait, and coming back.

import { assert, seen, toastSeen, until } from '../lib/check.mjs';
import { deliverFrame, uniqueName, waitLive } from '../lib/drift.mjs';
import { photoFile } from '../lib/images.mjs';
import { test } from '../lib/suite.mjs';

const form = 'form.make-card';
const errorText = `${form} .error-text`;
const submit = `${form} button[type=submit]`;

async function pickTab(page, label) {
  await page.locator(`${form} .enter-tabs .tab`, { hasText: label }).click();
}

async function fillCard(page, { name, age = '25', gender = 'Woman' }) {
  if (name != null) await page.fill(`${form} input[name=name]`, name);
  await page.fill(`${form} input[name=age]`, age);
  if (gender) await page.locator(`${form} .chips .chip`, { hasText: gender }).first().click();
}

async function tickTerms(page, on = true) {
  await page.locator(`${form} input[name=terms]`).setChecked(on);
}

const expectError = (page, text) => seen(page, errorText, { text, timeout: 15000 });

export default [
  test('entry: a guest walks in, with a slow proof of work', [
    'PUBLIC-1', 'SCREEN-1', 'SCREEN-4', 'SCREEN-5', 'ENTRY-1', 'ENTRY-4', 'ENTRY-6', 'ENTRY-8', 'CONN-1', 'CONN-3',
  ], async (t) => {
    const p = await t.person({ label: 'Gita', kind: 'visitor' });
    // The challenge answers late, so the wait for the proof shows.
    await p.page.route('**/auth/challenge', async (route) => { await new Promise((r) => setTimeout(r, 1500)); await route.continue(); });
    await p.page.goto('/');
    await seen(p.page, form);
    t.step('typed fields survive switching tabs');
    await p.page.fill(`${form} input[name=name]`, p.name);
    await pickTab(p.page, 'Create account');
    await seen(p.page, `${form} input[name=email]`);
    await pickTab(p.page, 'Guest');
    assert(await p.page.inputValue(`${form} input[name=name]`) === p.name, 'the name was lost when switching tabs');
    await fillCard(p.page, {});
    await tickTerms(p.page);
    t.step('submit waits for the proof with the button disabled');
    await p.page.click(submit);
    assert(await p.page.locator(submit).isDisabled(), 'the button is not disabled while the proof is solved');
    await waitLive(p.page);
    await seen(p.page, '.me-pill', { text: p.name });
  }),

  test('entry: the form\'s own checks', ['ENTRY-2', 'ENTRY-3'], async (t) => {
    const p = await t.person({ label: 'Hana', kind: 'visitor' });
    await p.page.goto('/');
    await fillCard(p.page, { name: p.name, gender: null });
    await tickTerms(p.page);
    await p.page.click(submit);
    await expectError(p.page, 'Pick who you are.');
    await fillCard(p.page, {});
    await tickTerms(p.page, false);
    await p.page.click(submit);
    await expectError(p.page, 'Tick the box to agree to the terms and continue.');
    for (const href of ['/terms', '/privacy']) await seen(p.page, `${form} .terms-check a[href="${href}"]`);
  }),

  test('entry: the server refuses a card, then takes the fixed one', [
    'ENTRY-9', 'ENTRY-10', 'ENTRY-11', 'ENTRY-16',
  ], async (t) => {
    const here = await t.person({ label: 'Ines' });
    const p = await t.person({ label: 'Joy', kind: 'visitor' });
    p.expectHttpError('/auth/guest');
    await p.page.goto('/');
    await tickTerms(p.page);
    t.step('name too short');
    await fillCard(p.page, { name: 'j' });
    await p.page.click(submit);
    await expectError(p.page, 'name must be 2-32 letters or numbers');
    t.step('under 18');
    await fillCard(p.page, { name: p.name, age: '17' });
    await p.page.click(submit);
    await expectError(p.page, 'you must be 18 or older');
    t.step('a staff word');
    await fillCard(p.page, { name: 'admin' });
    await p.page.click(submit);
    await expectError(p.page, 'that name is reserved');
    t.step('a name someone here uses');
    await fillCard(p.page, { name: here.name.toUpperCase() });
    await p.page.click(submit);
    await expectError(p.page, 'someone here is using that name');
    t.step('fixed: a fresh proof goes with it');
    await fillCard(p.page, { name: p.name });
    await p.page.click(submit);
    await waitLive(p.page);
  }),

  test('entry: server fault and no network say so plainly', ['ENTRY-14', 'ENTRY-15'], async (t) => {
    const p = await t.person({ label: 'Kai', kind: 'visitor' });
    p.expectHttpError('/auth/guest');
    await p.page.goto('/');
    await fillCard(p.page, { name: p.name });
    await tickTerms(p.page);
    await p.page.route('**/auth/guest', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"internal server error"}' }));
    await p.page.click(submit);
    await expectError(p.page, 'Something went wrong on our side. Please try again in a moment.');
    assert(!(await p.page.locator(errorText).innerText()).includes('internal server error'), 'the raw server words reached the page');
    await p.page.unroute('**/auth/guest');
    await p.page.route('**/auth/guest', (route) => route.abort('internetdisconnected'));
    await p.page.click(submit);
    await expectError(p.page, 'Could not reach Drift. Check your internet connection and try again.');
    assert(await p.page.locator(submit).isEnabled(), 'the button stayed disabled after a failure');
  }),

  test('entry: the proof of work cannot be fetched', ['ENTRY-7'], async (t) => {
    const p = await t.person({ label: 'Lena', kind: 'visitor' });
    p.expectHttpError('/auth/challenge');
    await p.page.route('**/auth/challenge', (route) => route.abort('internetdisconnected'));
    await p.page.goto('/');
    await fillCard(p.page, { name: p.name });
    await tickTerms(p.page);
    await p.page.click(submit);
    await expectError(p.page, 'Could not reach Drift');
    assert(!(await p.page.locator(errorText).innerText()).includes('Failed to fetch'), 'the browser\'s own words reached the page');
  }),

  test('entry: a member signs up with a photo, leaves, and signs in', [
    'ENTRY-5', 'ENTRY-9', 'ENTRY-11', 'ENTRY-12', 'SESSION-1', 'SCREEN-8', 'CONN-7',
  ], async (t) => {
    const p = await t.person({ label: 'Mara', kind: 'visitor' });
    p.expectHttpError('/auth/');
    const email = `${p.name}@e2e.example.test`;
    const password = 'long enough pw';
    await p.page.goto('/');
    await pickTab(p.page, 'Create account');
    await fillCard(p.page, { name: p.name });
    await p.page.setInputFiles('#photo-in', photoFile(7));
    await tickTerms(p.page);
    t.step('bad email, short password');
    await p.page.fill(`${form} input[name=email]`, 'not-an-email');
    await p.page.fill(`${form} input[name=password]`, password);
    await p.page.click(submit);
    await expectError(p.page, 'a valid email is required');
    await p.page.fill(`${form} input[name=email]`, email);
    await p.page.fill(`${form} input[name=password]`, 'short');
    await p.page.click(submit);
    await expectError(p.page, 'password must be 8-72 bytes');
    await p.page.fill(`${form} input[name=password]`, password);
    await p.page.click(submit);
    await waitLive(p.page);
    t.step('the photo was saved with the account');
    await until(async () => (await p.page.evaluate(async () => {
      const r = await fetch('/me', { headers: { Authorization: `Bearer ${localStorage.getItem('drift.token')}` } });
      return (await r.json()).has_photo;
    })), 'has_photo on /me');
    t.step('Leave forgets the device');
    await p.page.locator('.topbar button', { hasText: 'Leave' }).click();
    await seen(p.page, errorText, { text: 'You left the room.' });
    assert(await p.page.evaluate(() => localStorage.getItem('drift.token')) === null, 'the token is still saved after Leave');
    t.step('the same email again');
    await pickTab(p.page, 'Create account');
    await fillCard(p.page, { name: uniqueName('mara') });
    await p.page.fill(`${form} input[name=email]`, email);
    await p.page.fill(`${form} input[name=password]`, password);
    await tickTerms(p.page);
    await p.page.click(submit);
    await expectError(p.page, 'email already registered');
    t.step('sign in: wrong password, then the right one');
    await pickTab(p.page, 'Sign in');
    await p.page.fill(`${form} input[name=email]`, email);
    await p.page.fill(`${form} input[name=password]`, 'wrong password');
    await p.page.click(submit);
    await expectError(p.page, 'invalid credentials');
    await p.page.fill(`${form} input[name=password]`, password);
    await p.page.click(submit);
    await waitLive(p.page);
    await seen(p.page, '.me-pill', { text: p.name });
  }),

  test('entry: too many sign-in tries', ['ENTRY-13'], async (t) => {
    const p = await t.person({ label: 'Nia', kind: 'visitor' });
    p.expectHttpError('/auth/login');
    await p.page.goto('/');
    await pickTab(p.page, 'Sign in');
    await p.page.fill(`${form} input[name=email]`, `${p.name}@e2e.example.test`);
    await p.page.fill(`${form} input[name=password]`, 'not the password');
    await tickTerms(p.page);
    for (let i = 0; i < 8; i++) {
      await p.page.click(submit);
      await expectError(p.page, 'invalid credentials');
      await p.page.evaluate((sel) => { document.querySelector(sel).textContent = ''; }, errorText);
    }
    await p.page.click(submit);
    await expectError(p.page, 'too many sign-in attempts, try again in a few minutes');
  }),

  test('entry: a photo that fails to upload while joining', ['ENTRY-17'], async (t) => {
    const p = await t.person({ label: 'Omar', kind: 'visitor' });
    p.expectHttpError('/media/upload');
    await p.page.route('**/media/upload', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"internal server error"}' }));
    await p.page.goto('/');
    await pickTab(p.page, 'Create account');
    await fillCard(p.page, { name: p.name, gender: 'Man' });
    await p.page.setInputFiles('#photo-in', photoFile(8));
    await p.page.fill(`${form} input[name=email]`, `${p.name}@e2e.example.test`);
    await p.page.fill(`${form} input[name=password]`, 'long enough pw');
    await tickTerms(p.page);
    await p.page.click(submit);
    await waitLive(p.page);
    await toastSeen(p.page, 'Something went wrong on our side');
  }),

  test('entry: coming back with a saved login', [
    'SCREEN-2', 'ENTRY-18', 'ENTRY-19', 'ENTRY-20', 'ENTRY-21', 'ENTRY-22', 'SESSION-2 (fake frame)',
  ], async (t) => {
    const p = await t.person({ label: 'Pia' });
    t.step('a network error at boot keeps the login');
    p.expectHttpError('/me');
    await p.page.route('**/me', (route) => route.abort('internetdisconnected'));
    await p.page.reload();
    const failed = `${form} .error-state`;
    await seen(p.page, failed, { text: 'Could not reach Drift' });
    assert(await p.page.evaluate(() => localStorage.getItem('drift.token')), 'a network error dropped the saved login');
    t.step('Try again while still offline says so again');
    const resume = `${failed} button`;
    await p.page.evaluate(() => { document.querySelector('form.make-card .error-state p').textContent = ''; });
    await p.page.click(resume);
    await seen(p.page, failed, { text: 'Could not reach Drift' });
    t.step('Try again once the network is back resumes the saved login');
    await p.page.unroute('**/me');
    await p.page.click(resume);
    await waitLive(p.page);
    await seen(p.page, '.me-pill', { text: p.name });
    t.step('kicked: the card stays, so the way back reads Continue as');
    await deliverFrame(p.page, { type: 'notice', code: 'kicked', text: 'a moderator removed you from the chat' });
    await expectError(p.page, 'a moderator removed you from the chat');
    await seen(p.page, submit, { text: `Continue as ${p.name}` });
    t.step('a refused login is dropped and says why');
    await p.page.evaluate(() => localStorage.setItem('drift.token', 'not-a-real-token'));
    await p.page.reload();
    await expectError(p.page, 'invalid or expired token');
    assert(await p.page.evaluate(() => localStorage.getItem('drift.token')) === null, 'a refused login was kept');
  }),
];
