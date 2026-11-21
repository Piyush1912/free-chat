// Your own card: settings that save at once (aura, who can knock, hide my
// gender) and what others then see; tags, about and location saved with
// Save; a member's photo; and the sounds sheet.

import { assert, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import { cardOf, dialogOpen, openChatWith, writeInChat } from '../lib/drift.mjs';
import { notAnImage, photoFile } from '../lib/images.mjs';
import { test } from '../lib/suite.mjs';

const card = 'dialog[open] form.dlg';

async function openCard(page) {
  await page.locator('.me-pill').click();
  await dialogOpen(page, 'Edit your card');
}

const chip = (page, group, label) => page.locator(`${card} .chips[aria-label="${group}"] .chip`, { hasText: label });
const pressed = (page, group) => page.locator(`${card} .chips[aria-label="${group}"] .chip[aria-pressed="true"]`).innerText();
const hideGender = (page) => page.locator(`${card} .switch-row`, { hasText: 'Hide my gender' }).locator('input');

export default [
  test('card: settings save at once, and others see them', [
    'CARD-1', 'CARD-2', 'CARD-3', 'CARD-4', 'CARD-5', 'CARD-15', 'PEOPLE-5', 'CHATS-3', 'CARD-14',
  ], async (t) => {
    const a = await t.person({ label: 'Gwen' });
    const b = await t.person({ label: 'Hank' });
    await openCard(a.page);
    t.step('aura');
    await chip(a.page, 'Aura', 'Rose').click();
    await toastSeen(a.page, 'Saved');
    await seen(a.page, `${card} .sheet-photo[data-aura="rose"]`);
    await cardOf(b.page, a.user.id);
    await seen(b.page, `.pcard[data-aura="rose"]:has([data-key="knock-${a.user.id}"])`);
    t.step('hide my gender');
    await seen(b.page, `.pcard:has([data-key="knock-${a.user.id}"]) .sub`, { text: 'Woman' });
    await hideGender(a.page).check();
    await until(async () => !(await b.page.locator(`.pcard:has([data-key="knock-${a.user.id}"]) .sub`).innerText()).includes('Woman'), 'the gender to leave their card');
    t.step('who can knock');
    await chip(a.page, 'Who can knock', 'Nobody for now').click();
    await toastSeen(a.page, 'Saved');
    await openChatWith(b.page, a.user.id);
    await writeInChat(b.page, 'may I knock?');
    await toastSeen(b.page, 'they are not taking knocks right now');
    t.step('the settings stick after Close; unsaved words do not');
    await a.page.fill(`${card} input[placeholder^="One line"]`, 'never saved');
    await a.page.locator(`${card} button`, { hasText: 'Close' }).click();
    await unseen(a.page, 'dialog[open]');
    await openCard(a.page);
    assert(await pressed(a.page, 'Aura') === 'Rose', 'the aura did not stick');
    assert(await pressed(a.page, 'Who can knock') === 'Nobody for now', 'who can knock did not stick');
    assert(await hideGender(a.page).isChecked(), 'hide my gender did not stick');
    assert(await a.page.inputValue(`${card} input[placeholder^="One line"]`) === '', 'an unsaved about was kept');
  }),

  test('card: tags, about and location save with Save; a failed save keeps the sheet', ['CARD-12', 'CARD-13'], async (t) => {
    const a = await t.person({ label: 'Ivo' });
    const b = await t.person({ label: 'Jan' });
    a.expectHttpError('/me');
    await openCard(a.page);
    await a.page.fill(`${card} .tag-input`, 'stargazing');
    await a.page.press(`${card} .tag-input`, 'Enter');
    await a.page.fill(`${card} input[placeholder^="One line"]`, 'up late, happy to talk');
    await a.page.fill(`${card} input[placeholder^="City"]`, 'Porto');
    await a.page.route('**/me', (route) => (route.request().method() === 'PATCH'
      ? route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"internal server error"}' })
      : route.continue()));
    await a.page.locator(`${card} button[type=submit]`).click();
    await seen(a.page, `${card} .error-text`, { text: 'Something went wrong on our side' });
    assert(await a.page.inputValue(`${card} input[placeholder^="City"]`) === 'Porto', 'a failed save lost the words');
    await a.page.unroute('**/me');
    await a.page.locator(`${card} button[type=submit]`).click();
    await unseen(a.page, 'dialog[open]');
    await toastSeen(a.page, 'Saved');
    await seen(a.page, '.me-pill', { text: 'stargazing' });
    await cardOf(b.page, a.user.id);
    await seen(b.page, `.pcard:has([data-key="knock-${a.user.id}"])`, { text: 'up late, happy to talk' });
  }),

  test('card: a failed setting save goes back to what was saved', ['CARD-6'], async (t) => {
    const a = await t.person({ label: 'Kay' });
    a.expectHttpError('/me');
    await openCard(a.page);
    await a.page.route('**/me', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"internal server error"}' }));
    const failed = `${card} .error-text`;
    t.step('aura');
    await chip(a.page, 'Aura', 'Sea').click();
    await seen(a.page, failed, { text: 'Not saved. Something went wrong on our side' });
    await seen(a.page, failed, { text: 'Your old choice is back.' });
    assert(await pressed(a.page, 'Aura') === 'None', 'the sheet shows an aura that was not saved');
    assert(await a.page.locator(`${card} .sheet-photo`).getAttribute('data-aura') === '', 'the preview kept a glow that was not saved');
    t.step('who can knock');
    await chip(a.page, 'Who can knock', 'Members only').click();
    await until(async () => (await pressed(a.page, 'Who can knock')) === 'Anyone', 'who can knock to go back to Anyone');
    t.step('hide my gender');
    await hideGender(a.page).click();
    await until(async () => !(await hideGender(a.page).isChecked()), 'hide my gender to go back to off');
    await seen(a.page, failed, { text: 'Not saved.' });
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
    await seen(g.page, card, { text: 'Create an account to add your own photo.' });
    assert(!(await g.page.locator('#edit-photo').count()), 'a guest got a photo picker');
    const res = await g.api('PATCH', '/me', { photo_id: 1 });
    assert(res.status === 403, `a guest photo got ${res.status}`);
  }),

  test('sounds: switch off and on, samples, kept after a reload', [
    'SOUNDS-1', 'SOUNDS-2', 'SOUNDS-3', 'SOUNDS-4', 'SOUNDS-5', 'SOUNDS-6', 'SOUNDS-7',
  ], async (t) => {
    const a = await t.person({ label: 'Ned' });
    const saved = () => a.page.evaluate(() => JSON.parse(localStorage.getItem('drift.sounds') || '{}'));
    const bellPath = () => a.page.locator('#sound-btn svg').innerHTML();
    const onBell = await bellPath();
    await a.page.click('#sound-btn');
    await dialogOpen(a.page, 'Notification sounds');
    const toggle = (label) => a.page.locator('dialog[open] .switch-row', { hasText: label }).locator('input');
    await toggle('Notification sounds').uncheck();
    await until(async () => (await saved()).on === false, 'sounds off saved');
    assert(await bellPath() !== onBell, 'the bell did not change when sounds went off');
    await toggle('Room chatter').check();
    await until(async () => (await saved()).room === true, 'room chatter saved');
    await a.page.locator('dialog[open] .sample', { hasText: 'Knock' }).click();
    await toggle('Notification sounds').check();
    await until(async () => (await saved()).on === true, 'sounds on saved');
    await toggle('Notification sounds').uncheck();
    await a.page.locator('dialog[open] .actions button', { hasText: 'Close' }).click();
    await unseen(a.page, 'dialog[open]');
    await a.page.reload();
    await seen(a.page, '#sound-btn');
    await a.page.click('#sound-btn');
    assert(!(await toggle('Notification sounds').isChecked()), 'sounds came back on after a reload');
    assert(await toggle('Room chatter').isChecked(), 'room chatter was lost after a reload');
    await never(async () => (await bellPath()) === onBell, 'the bell showed on after a reload', 300);
  }),
];
