// Me: my card (two switches that save at once; about and tags saved with
// Save; a member's photo), who can knock (the bar on Tonight and the same
// choices in Me), sounds, and the account: saving a guest card, a new
// password, deleting the account and Leave Drift.

import { assert, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import {
  cardOf, dialogOpen, helloCount, openChatWith, openDoor, openMe, signUpGuest, showSide, waitLive, waitPhase, writeInChat,
} from '../lib/drift.mjs';
import { notAnImage, photoFile } from '../lib/images.mjs';
import { test } from '../lib/suite.mjs';

const card = 'dialog[open] form.dlg';
const sheet = 'dialog[open] form';
const reach = '#reach';

async function openCard(page) {
  await openMe(page, 'My card');
  await dialogOpen(page, 'My card');
}

const settingSwitch = (page, label) => page.locator(`${card} .switch-row`, { hasText: label }).locator('input');
const checkedChoice = (page, root) => page.locator(`${root} .choice[aria-checked="true"]`).innerText();
const subOf = (page, id) => page.locator(`.pcard:has([data-key="knock-${id}"]) .sub`).innerText();

export default [
  test('card: the two switches save at once, and others see them', [
    'CARD-1', 'CARD-4', 'CARD-5', 'CARD-14', 'CARD-15', 'CARD-16', 'PEOPLE-5', 'ACCOUNT-1',
  ], async (t) => {
    const a = await t.person({ label: 'Gwen' });
    const b = await t.person({ label: 'Hank', tab: 'Tonight' });
    await cardOf(b.page, a.user.id);
    t.step('Me lists everything about me');
    await openMe(a.page);
    for (const row of ['My card', 'Who can knock on you', 'Sounds', 'Blocked people', 'Save my card', 'Leave Drift']) {
      await seen(a.page, 'dialog[open] .sheet-item', { text: row });
    }
    await a.page.keyboard.press('Escape');
    t.step('hide my gender: it leaves my card for others');
    await openCard(a.page);
    assert((await subOf(b.page, a.user.id)).includes('Woman'), 'the gender was not on the card');
    await settingSwitch(a.page, 'Hide my gender').check();
    await toastSeen(a.page, 'Saved');
    await until(async () => !(await subOf(b.page, a.user.id)).includes('Woman'), 'the gender to leave their card');
    t.step('hide my city');
    await settingSwitch(a.page, 'Hide my city').check();
    await until(async () => (await a.api('GET', '/me')).data.hide_city === true, 'hide_city on /me');
    t.step('the switches stick after Close; unsaved words do not');
    await a.page.fill(`${card} input[placeholder^="One line"]`, 'never saved');
    await a.page.locator(`${card} button`, { hasText: 'Close' }).click();
    await unseen(a.page, 'dialog[open]');
    await openCard(a.page);
    assert(await settingSwitch(a.page, 'Hide my gender').isChecked(), 'hide my gender did not stick');
    assert(await settingSwitch(a.page, 'Hide my city').isChecked(), 'hide my city did not stick');
    assert(await a.page.inputValue(`${card} input[placeholder^="One line"]`) === '', 'an unsaved about was kept');
  }),

  test('card: about and tags save with Save; a failed save keeps the sheet', ['CARD-12', 'CARD-13'], async (t) => {
    const a = await t.person({ label: 'Ivo' });
    const b = await t.person({ label: 'Jan', tab: 'Tonight' });
    a.expectHttpError('/me');
    await openCard(a.page);
    await a.page.fill(`${card} .tag-input`, 'stargazing');
    await a.page.press(`${card} .tag-input`, 'Enter');
    await a.page.fill(`${card} input[placeholder^="One line"]`, 'up late, happy to talk');
    await a.page.route('**/me', (route) => (route.request().method() === 'PATCH'
      ? route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"internal server error"}' })
      : route.continue()));
    await a.page.locator(`${card} button[type=submit]`).click();
    await seen(a.page, `${card} .error-text`, { text: 'Something went wrong on our side' });
    assert(await a.page.inputValue(`${card} input[placeholder^="One line"]`) === 'up late, happy to talk', 'a failed save lost the words');
    await a.page.unroute('**/me');
    await a.page.locator(`${card} button[type=submit]`).click();
    await unseen(a.page, 'dialog[open]');
    await toastSeen(a.page, 'Saved');
    assert((await a.api('GET', '/me')).data.tags.includes('stargazing'), 'the tag was not saved');
    await cardOf(b.page, a.user.id);
    await seen(b.page, `.pcard:has([data-key="knock-${a.user.id}"]) .about`, { text: 'up late, happy to talk' });
  }),

  test('card: a failed switch save goes back to what was saved', ['CARD-6'], async (t) => {
    const a = await t.person({ label: 'Kay' });
    a.expectHttpError('/me');
    await openCard(a.page);
    await a.page.route('**/me', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"internal server error"}' }));
    await settingSwitch(a.page, 'Hide my gender').click();
    await until(async () => !(await settingSwitch(a.page, 'Hide my gender').isChecked()), 'hide my gender to go back to off');
    await seen(a.page, `${card} .error-text`, { text: 'Not saved. Something went wrong on our side' });
    await seen(a.page, `${card} .error-text`, { text: 'Your old choice is back.' });
  }),

  test('card: a member changes and removes the photo; a guest cannot add one', [
    'CARD-7', 'CARD-8', 'CARD-9', 'CARD-10', 'CARD-11',
  ], async (t) => {
    const m = await t.person({ label: 'Lev', kind: 'member', card: { gender: 'male' } });
    const g = await t.person({ label: 'Mia' });
    m.expectHttpError('/media/upload');
    const hasPhoto = async () => (await m.api('GET', '/me')).data.has_photo;
    await openCard(m.page);
    t.step('a file that is not a photo');
    await m.page.setInputFiles('#edit-photo', notAnImage());
    await seen(m.page, `${card} .error-text`, { text: 'only JPEG, PNG, GIF and WebP images are allowed' });
    t.step('a photo');
    await m.page.setInputFiles('#edit-photo', photoFile(61));
    await until(async () => (await m.page.locator(`${card} .sheet-photo`).evaluate((el) => el.style.backgroundImage)).includes('blob:'), 'the photo preview');
    await m.page.locator(`${card} button[type=submit]`).click();
    await unseen(m.page, 'dialog[open]');
    await until(hasPhoto, 'has_photo after Save');
    t.step('remove it');
    await openCard(m.page);
    await m.page.locator(`${card} button`, { hasText: 'Remove photo' }).click();
    await m.page.locator(`${card} button[type=submit]`).click();
    await unseen(m.page, 'dialog[open]');
    await until(async () => !(await hasPhoto()), 'has_photo cleared');
    t.step('a guest has no photo buttons, and the server refuses one');
    await openCard(g.page);
    await seen(g.page, card, { text: 'Save your card to add your own photo.' });
    assert(!(await g.page.locator('#edit-photo').count()), 'a guest got a photo picker');
    const res = await g.api('PATCH', '/me', { photo_id: 1 });
    assert(res.status === 403, `a guest photo got ${res.status}`);
  }),

  test('reach: the bar on Tonight saves a choice at once; a failed save goes back', [
    'REACH-1', 'REACH-2', 'REACH-3', 'REACH-4', 'REACH-5', 'REACH-6', 'CHATS-3',
  ], async (t) => {
    const a = await t.person({ label: 'Rhea', tab: 'Tonight' });
    const b = await t.person({ label: 'Saul', tab: 'Tonight' });
    a.expectHttpError('/me');
    await seen(a.page, reach, { text: 'Anyone can knock on you.' });
    t.step('Change shows five choices, the saved one checked');
    await openChatWith(b.page, a.user.id);
    await a.page.locator(`${reach} button`, { hasText: 'Change' }).click();
    assert(await a.page.locator(`${reach} .choice`).count() === 5, 'not five choices');
    assert(await checkedChoice(a.page, reach) === 'Anyone', 'Anyone is not checked');
    t.step('a tap saves it, and the sentence follows');
    await a.page.locator(`${reach} .choice`, { hasText: 'Only members' }).click();
    await toastSeen(a.page, 'Saved');
    await seen(a.page, reach, { text: 'Only members can knock on you.' });
    await writeInChat(b.page, 'may I knock?');
    await toastSeen(b.page, 'they only take knocks from members');
    t.step('a failed save puts the old choice back');
    await a.page.route('**/me', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"internal server error"}' }));
    await a.page.locator(`${reach} button`, { hasText: 'Change' }).click();
    await a.page.locator(`${reach} .choice`, { hasText: 'Only men' }).click();
    await toastSeen(a.page, 'Not saved.');
    await seen(a.page, reach, { text: 'Only members can knock on you.' });
    await a.page.unroute('**/me');
    t.step('Close changes nothing');
    await a.page.locator(`${reach} button`, { hasText: 'Change' }).click();
    await a.page.locator(`${reach} button`, { hasText: 'Close' }).click();
    await seen(a.page, reach, { text: 'Only members can knock on you.' });
    t.step('the same choices in Me');
    await openMe(a.page, 'Who can knock on you');
    assert(await checkedChoice(a.page, 'dialog[open]') === 'Only members', 'Me shows another choice');
    await a.page.locator('dialog[open] .choice', { hasText: 'Anyone' }).click();
    await until(async () => (await a.api('GET', '/me')).data.knocks_from === 'anyone', 'anyone saved');
  }),

  test('account: a guest saves the card and keeps the chat; Leave Drift asks once', [
    'ACCOUNT-2', 'ACCOUNT-7', 'ACCOUNT-8',
  ], async (t) => {
    const a = await t.person({ label: 'Tia' });
    const b = await t.person({ label: 'Uri' });
    await openDoor(a, b, a.user, b.user);
    await openMe(a.page, 'Save my card');
    await a.page.fill(`${sheet} input[type=email]`, `${a.name}@e2e.example.test`);
    await a.page.fill(`${sheet} input[type=password]`, 'long enough pw');
    await a.page.locator(`${sheet} button[type=submit]`).click();
    await toastSeen(a.page, 'Your card is saved');
    await showSide(a.page, 'Chats');
    await waitPhase(a.page, b.user.id, 'open');
    await writeInChat(a.page, 'still here, now a member');
    await seen(b.page, '.bubbles .msg .bubble', { text: 'still here, now a member' });
    t.step('Leave Drift asks once; Cancel keeps everything');
    await openMe(a.page, 'Leave Drift');
    await dialogOpen(a.page, 'Your chats end for everyone.');
    await a.page.locator('dialog[open] button', { hasText: 'Cancel' }).click();
    await unseen(a.page, 'dialog[open]');
    await never(async () => (await b.page.locator(`.convo[data-peer="${a.user.id}"][data-phase="gone"]`).count()) > 0, 'the chat ended on Cancel');
  }),

  test('account: a new password logs in again; a wrong one is refused', ['ACCOUNT-3', 'ACCOUNT-4'], async (t) => {
    const m = await t.person({ label: 'Vic', kind: 'member' });
    m.expectHttpError('/me/password');
    m.expectHttpError('/ws');
    const oldToken = m.token;
    const changePassword = async (old, next) => {
      await openMe(m.page, 'Account');
      await m.page.locator('dialog[open] .sheet-item', { hasText: 'Change password' }).click();
      await m.page.fill(`${sheet} input[autocomplete="current-password"]`, old);
      await m.page.fill(`${sheet} input[autocomplete="new-password"]`, next);
      await m.page.locator(`${sheet} button[type=submit]`).click();
    };
    await changePassword('not my password', 'a brand new pw');
    await seen(m.page, `${sheet} .error-text`, { text: 'your current password is not right' });
    await m.page.keyboard.press('Escape');
    const hellos = await helloCount(m.page);
    await changePassword(m.password, 'a brand new pw');
    await toastSeen(m.page, 'Password changed.');
    await waitLive(m.page, hellos);
    assert(await m.page.evaluate(() => localStorage.getItem('drift.token')) !== oldToken, 'the new login was not saved');
    const old = await fetch(`${t.base}/me`, { headers: { Authorization: `Bearer ${oldToken}` } });
    assert(old.status === 401, `the old token still works (${old.status})`);
  }),

  test('account: delete needs the name typed; then the name is free', ['ACCOUNT-5', 'ACCOUNT-6'], async (t) => {
    const m = await t.person({ label: 'Wes', kind: 'member' });
    m.expectHttpError('/me');
    m.expectHttpError('/ws');
    m.expectHttpError('/auth/logout');
    const deleteAs = async (typed) => {
      await m.page.fill(`${sheet} input`, typed);
      await m.page.locator(`${sheet} button[type=submit]`, { hasText: 'Delete for good' }).click();
    };
    await openMe(m.page, 'Account');
    await m.page.locator('dialog[open] .sheet-item', { hasText: 'Delete my account' }).click();
    await dialogOpen(m.page, `Type your name, ${m.name}`);
    await deleteAs('someone else');
    await seen(m.page, `${sheet} .error-text`, { text: 'type your name exactly' });
    await deleteAs(m.name.toUpperCase());
    await seen(m.page, 'form.make-card .error-text', { text: 'Your account is deleted.' });
    const again = await signUpGuest(t.base, '10.251.3.7', { name: m.name });
    assert(again.user.name === m.name, 'the name was not free again');
  }),
  test('sounds: two switches, kept after a reload', [
    'SOUNDS-1', 'SOUNDS-2', 'SOUNDS-3', 'SOUNDS-4', 'SOUNDS-6', 'SOUNDS-7',
  ], async (t) => {
    const a = await t.person({ label: 'Ned' });
    const saved = () => a.page.evaluate(() => JSON.parse(localStorage.getItem('drift.sounds') || '{}'));
    const toggle = (label) => a.page.locator('dialog[open] .switch-row', { hasText: label }).locator('input');
    await openMe(a.page, 'Sounds');
    await dialogOpen(a.page, 'Notification sounds');
    assert(await a.page.locator('dialog[open] .switch-row').count() <= 2, 'more than two switches');
    await toggle('Notification sounds').uncheck();
    await until(async () => (await saved()).on === false, 'sounds off saved');
    await toggle('Notification sounds').check();
    await until(async () => (await saved()).on === true, 'sounds on saved');
    if (await toggle('Vibrate').count()) {
      await toggle('Vibrate').uncheck();
      await until(async () => (await saved()).vibrate === false, 'vibrate off saved');
    }
    await toggle('Notification sounds').uncheck();
    await a.page.locator('dialog[open] .actions button', { hasText: 'Close' }).click();
    await unseen(a.page, 'dialog[open]');
    await a.page.reload();
    await waitLive(a.page);
    await openMe(a.page, 'Sounds');
    assert(!(await toggle('Notification sounds').isChecked()), 'sounds came back on after a reload');
  }),
];
