// The enter screen: one card with Guest, Sign in and Create account tabs,
// every check the form or the server makes (each shown under its field),
// the Terms of Service box, the proof of work wait, and coming back.

import { assert, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import { deliverFrame, leaveDrift, meName, openMe, waitLive } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const form = 'form.make-card';
const errorText = `${form} .error-text`;
const submit = `${form} button[type=submit]`;
const sheet = 'dialog[open] form';

async function fillCard(page, { name, age = '25', gender = 'Woman', agree = true }) {
  if (name != null) await page.fill(`${form} input[name=name]`, name);
  await page.fill(`${form} input[name=age]`, age);
  if (gender) await page.locator(`${form} .chips .chip`, { hasText: new RegExp(`^${gender}$`) }).click();
  await page.setChecked(`${form} input[name=agree]`, agree);
}

const expectError = (page, text) => seen(page, errorText, { text, timeout: 15000 });
// expectFieldError waits for the message under one field.
const expectFieldError = (page, field, text) => seen(page, `${form} [data-error="${field}"]`, { text, timeout: 15000 });

// meOnPage is /me as the page's own login sees it, for someone who came in
// through the card (their test api has no token).
const meOnPage = (page) => page.evaluate(() => fetch('/me', { headers: { Authorization: `Bearer ${localStorage.getItem('drift.token')}` } }).then((r) => r.json()));

async function openTab(page, mode) {
  await page.click(`${form} .enter-tabs [data-mode=${mode}]`);
  await seen(page, `${form}[data-mode=${mode}]`);
}

async function signIn(page, email, password) {
  await openTab(page, 'signin');
  await page.fill(`${form} input[name=email]`, email);
  await page.fill(`${form} input[name=password]`, password);
  await page.click(submit);
}

// saveCard fills Save my card in Me and sends it.
async function saveCard(page, email, password) {
  await openMe(page, 'Save my card');
  await page.fill(`${sheet} input[type=email]`, email);
  await page.fill(`${sheet} input[type=password]`, password);
  await page.locator(`${sheet} button[type=submit]`).click();
}

export default [
  test('entry: a guest walks in, with a slow proof of work', [
    'PUBLIC-1', 'SCREEN-1', 'SCREEN-4', 'SCREEN-5', 'ENTRY-1', 'ENTRY-4', 'ENTRY-6', 'ENTRY-8', 'ENTRY-23', 'ENTRY-26', 'CONN-1', 'CONN-3',
  ], async (t) => {
    const p = await t.person({ label: 'Gita', kind: 'visitor' });
    // The challenge answers late, so the wait for the proof shows.
    await p.page.route('**/auth/challenge', async (route) => { await new Promise((r) => setTimeout(r, 1500)); await route.continue(); });
    await p.page.goto('/');
    await seen(p.page, form);
    t.step('a free name is already filled in, and the 18+ box links the Terms of Service');
    assert(/^[A-Z][a-z]+_\d\d$/.test(await p.page.inputValue(`${form} input[name=name]`)), 'no suggested name');
    for (const href of ['/terms', '/privacy']) await seen(p.page, `${form} .agree a[href="${href}"]`);
    assert(!(await p.page.isChecked(`${form} input[name=agree]`)), 'the Terms of Service box starts ticked');
    await fillCard(p.page, { name: p.name });
    t.step('submit waits for the proof: the card is sending, the button and tabs locked');
    await p.page.click(submit);
    await seen(p.page, `${form}[data-state=sending]`);
    assert(await p.page.locator(submit).isDisabled(), 'the button is not disabled while the proof is solved');
    await p.page.click(`${form} .enter-tabs [data-mode=signin]`, { force: true });
    assert(await p.page.getAttribute(form, 'data-mode') === 'guest', 'a tab switched while the card was sending');
    await waitLive(p.page);
    await seen(p.page, '.tonight-head');
    assert(await meName(p.page) === p.name, 'Me does not show the new card');
  }),

  test('entry: the form\'s own checks', ['ENTRY-2', 'ENTRY-3', 'ENTRY-25', 'ENTRY-27'], async (t) => {
    const p = await t.person({ label: 'Hana', kind: 'visitor' });
    await p.page.goto('/');
    t.step('an empty card names every missing field under that field');
    await p.page.fill(`${form} input[name=name]`, '');
    await p.page.click(submit);
    await expectFieldError(p.page, 'name', 'Pick a name of 2 to 32 characters.');
    await expectFieldError(p.page, 'age', 'Enter your age.');
    await expectFieldError(p.page, 'gender', 'Pick who you are.');
    await expectFieldError(p.page, 'agree', 'Tick the box to agree to the Terms of Service.');
    await seen(p.page, `${form}[data-state=invalid]`);
    assert(await p.page.evaluate(() => document.activeElement?.name) === 'name', 'the cursor did not go to the first problem');
    t.step('a space in a name is caught before the server');
    await p.page.fill(`${form} input[name=name]`, 'Ravi K');
    await p.page.click(submit);
    await expectFieldError(p.page, 'name', 'No spaces in a name.');
    t.step('fixing a field clears its message and the card is editing again');
    await p.page.fill(`${form} input[name=name]`, p.name);
    await unseen(p.page, `${form} [data-error=name]`);
    await seen(p.page, `${form}[data-state=editing]`);
    t.step('under 18 and the unticked box are caught before the server');
    await fillCard(p.page, { name: p.name, age: '17', agree: false });
    await p.page.click(submit);
    await expectFieldError(p.page, 'age', 'You must be 18 or older.');
    await expectFieldError(p.page, 'agree', 'Tick the box');
    t.step('Sign in and Create account are tabs; Guest goes back to the card');
    await openTab(p.page, 'signin');
    await p.page.click(submit);
    await expectFieldError(p.page, 'email', 'Enter your email.');
    await expectFieldError(p.page, 'password', 'Enter your password.');
    await openTab(p.page, 'join');
    await seen(p.page, `${form} input[name=email]`);
    await openTab(p.page, 'guest');
    assert(await p.page.inputValue(`${form} input[name=name]`) === p.name, 'switching tabs lost the name');
  }),

  test('entry: Create account takes only mainstream email providers', ['ENTRY-24'], async (t) => {
    const p = await t.person({ label: 'Hiro', kind: 'visitor' });
    p.expectHttpError('/auth/register');
    await p.page.goto('/');
    await openTab(p.page, 'join');
    await fillCard(p.page, { name: p.name });
    await p.page.fill(`${form} input[name=email]`, `${p.name}@mycompany.com`);
    await p.page.fill(`${form} input[name=password]`, 'long enough pw');
    await p.page.click(submit);
    await expectFieldError(p.page, 'email', 'Use an email from Gmail, Outlook, Yahoo, iCloud or AOL.');
    t.step('an allowed provider makes the account and signs in');
    await p.page.fill(`${form} input[name=email]`, `${p.name}@e2e.example.test`);
    await p.page.click(submit);
    await waitLive(p.page);
    assert((await meOnPage(p.page)).kind === 'member', 'the new account is not a member');
  }),

  test('entry: the server refuses a card, then takes the fixed one', [
    'ENTRY-9', 'ENTRY-10', 'ENTRY-11', 'ENTRY-16',
  ], async (t) => {
    const here = await t.person({ label: 'Ines' });
    const p = await t.person({ label: 'Joy', kind: 'visitor' });
    p.expectHttpError('/auth/guest');
    await p.page.goto('/');
    t.step('a staff word');
    await fillCard(p.page, { name: 'admin' });
    await p.page.click(submit);
    await expectFieldError(p.page, 'name', 'that name is reserved');
    await seen(p.page, `${form}[data-state=refused]`);
    assert(await p.page.locator(submit).isEnabled(), 'the button stayed locked after a refusal');
    t.step('a name someone here uses');
    await fillCard(p.page, { name: here.name.toUpperCase() });
    await p.page.click(submit);
    await expectFieldError(p.page, 'name', 'someone here is using that name');
    t.step('fixed: a fresh proof goes with it');
    await fillCard(p.page, { name: p.name });
    await p.page.click(submit);
    await waitLive(p.page);
  }),

  test('entry: the page as the owner checked it by hand', [
    'ENTRY-23', 'ENTRY-28', 'ENTRY-29', 'ENTRY-30', 'ENTRY-31', 'ENTRY-33',
  ], async (t) => {
    const p = await t.person({ label: 'Ivy', kind: 'visitor' });
    await p.page.goto('/');
    await seen(p.page, form);
    t.step('the card fits without scrolling on a phone and a laptop, on every tab');
    for (const size of [{ width: 320, height: 568 }, { width: 390, height: 664 }, { width: 1366, height: 657 }]) {
      await p.page.setViewportSize(size);
      for (const mode of ['guest', 'signin', 'join']) {
        await openTab(p.page, mode);
        const bottom = await p.page.evaluate((sel) => document.querySelector(sel).getBoundingClientRect().bottom, submit);
        assert(bottom <= size.height, `${mode} at ${size.width}x${size.height}: the button ends at ${Math.round(bottom)}, below the screen`);
      }
    }
    await openTab(p.page, 'guest');
    t.step('Age is a small box beside Name');
    const age = await p.page.locator(`${form} input[name=age]`).boundingBox();
    const name = await p.page.locator(`${form} input[name=name]`).boundingBox();
    assert(age.width < 120, `the age box is ${Math.round(age.width)} px wide`);
    assert(Math.abs(age.y - name.y) < 4, 'Age is not on the same line as Name');
    t.step('the Terms of Service show on every tab');
    for (const mode of ['guest', 'join', 'signin']) {
      await openTab(p.page, mode);
      await seen(p.page, `${form} .agree a[href="/terms"]`, { text: 'Terms of Service' });
    }
    await openTab(p.page, 'guest');
    t.step('an own tag, typed in, is saved on the card');
    await p.page.fill(`${form} input[name=name]`, p.name);
    await p.page.fill(`${form} .tag-input`, 'night owl');
    await p.page.press(`${form} .tag-input`, 'Enter');
    await seen(p.page, `${form} .tag-chip`, { text: 'night owl' });
    await fillCard(p.page, {});
    await p.page.click(submit);
    await waitLive(p.page);
    assert((await meOnPage(p.page)).tags?.includes('night owl'), 'the typed tag was not saved');
    t.step('the top bar shows my own name, not "Me", on a laptop and a phone');
    await seen(p.page, '.me-pill .label', { text: p.name });
    assert(await p.page.innerText('.me-pill .label') === p.name, 'the top bar does not show the name');
    await p.page.setViewportSize({ width: 320, height: 568 });
    await seen(p.page, '.me-pill .label');
    assert(!(await p.page.evaluate(() => document.documentElement.scrollWidth > innerWidth)), 'the page scrolls sideways on a 320 wide phone');
    t.step('the back button closes a sheet and stays on Drift');
    await p.page.click('.me-pill');
    await seen(p.page, 'dialog[open]');
    await p.page.goBack();
    await unseen(p.page, 'dialog[open]');
    assert(new URL(p.page.url()).pathname === '/', 'back left Drift');
    await seen(p.page, '.me-pill');
  }),

  test('entry: server fault and no network say so plainly', ['ENTRY-14', 'ENTRY-15'], async (t) => {
    const p = await t.person({ label: 'Kai', kind: 'visitor' });
    p.expectHttpError('/auth/guest');
    await p.page.goto('/');
    await fillCard(p.page, { name: p.name });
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
    await p.page.click(submit);
    await expectError(p.page, 'Could not reach Drift');
    assert(!(await p.page.locator(errorText).innerText()).includes('Failed to fetch'), 'the browser\'s own words reached the page');
  }),

  test('entry: a guest saves the card, leaves, and signs in', [
    'ENTRY-5', 'ENTRY-9', 'ENTRY-11', 'ENTRY-12', 'ENTRY-17', 'ENTRY-32', 'CARD-12', 'CARD-14', 'SESSION-1', 'SCREEN-8', 'CONN-7',
  ], async (t) => {
    const p = await t.person({ label: 'Mara' });
    p.expectHttpError('/auth/');
    const email = `${p.name}@e2e.example.test`;
    const password = 'long enough pw';
    t.step('Save my card: bad email, a private email, short password, then saved');
    await saveCard(p.page, 'not-an-email', password);
    await seen(p.page, `${sheet} .error-text`, { text: 'a valid email is required' });
    await p.page.fill(`${sheet} input[type=email]`, `${p.name}@mycompany.com`);
    await p.page.locator(`${sheet} button[type=submit]`).click();
    await seen(p.page, `${sheet} .error-text`, { text: 'Use an email from Gmail, Outlook, Yahoo, iCloud or AOL' });
    await p.page.fill(`${sheet} input[type=email]`, email);
    await p.page.fill(`${sheet} input[type=password]`, 'short');
    await p.page.locator(`${sheet} button[type=submit]`).click();
    await seen(p.page, `${sheet} .error-text`, { text: 'password must be 8-72 bytes' });
    await p.page.fill(`${sheet} input[type=password]`, password);
    await p.page.locator(`${sheet} button[type=submit]`).click();
    await toastSeen(p.page, 'Your card is saved');
    await until(async () => (await p.api('GET', '/me')).data?.kind === 'member', 'kind member on /me');
    t.step('Me now offers Account, not Save my card');
    await openMe(p.page);
    await seen(p.page, 'dialog[open] .sheet-item', { text: 'Account' });
    await p.page.keyboard.press('Escape');
    t.step('Leave Drift forgets the device');
    await leaveDrift(p.page);
    await seen(p.page, errorText, { text: 'You left the room.' });
    assert(await p.page.evaluate(() => localStorage.getItem('drift.token')) === null, 'the token is still saved after Leave');
    t.step('sign in: wrong password, then the right one');
    await signIn(p.page, email, 'wrong password');
    await expectError(p.page, 'Wrong email or password.');
    await p.page.fill(`${form} input[name=password]`, password);
    await p.page.click(submit);
    await waitLive(p.page);
    assert(await meName(p.page) === p.name, 'signed in as someone else');
    t.step('a member sent back to the enter screen gets Sign in, email filled in');
    await deliverFrame(p.page, { type: 'notice', code: 'kicked', text: 'a moderator removed you from the chat' });
    await seen(p.page, `${form}[data-mode=signin] input[name=email]`);
    assert(await p.page.inputValue(`${form} input[name=email]`) === email, 'the email was not filled in');
    t.step('another guest cannot save a card with the same email');
    const q = await t.person({ label: 'Mira' });
    q.expectHttpError('/auth/upgrade');
    await saveCard(q.page, email, password);
    await seen(q.page, `${sheet} .error-text`, { text: 'email already registered' });
  }),

  test('entry: too many sign-in tries', ['ENTRY-13'], async (t) => {
    const p = await t.person({ label: 'Nia', kind: 'visitor' });
    p.expectHttpError('/auth/login');
    await p.page.goto('/');
    await signIn(p.page, `${p.name}@e2e.example.test`, 'not the password');
    for (let i = 0; i < 8; i++) {
      await expectError(p.page, 'Wrong email or password.');
      await p.page.evaluate((sel) => { document.querySelector(sel).textContent = ''; }, errorText);
      await p.page.click(submit);
    }
    await expectError(p.page, 'too many sign-in attempts, try again in a few minutes');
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
    assert(await meName(p.page) === p.name, 'resumed as someone else');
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
