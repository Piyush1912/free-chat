// Inside an open chat: the reveal ladder, profile photos only once both
// get closer, private photos held to view, letters, promises, notes, the
// chat menu, and blocking.

import { assert, clearToasts, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import {
  cardOf, dialogOpen, enterWithToken, getCloser, givePhoto, openChatFromList, openDoor, said, sayInRoom, sendRaw, showSide, uploadAs,
  viewerPoint, waitLive, waitPhase, writeInChat,
} from '../lib/drift.mjs';
import { photoFile } from '../lib/images.mjs';
import { test } from '../lib/suite.mjs';

const ladder = (page, peerId) => `.convo[data-peer="${peerId}"] .ladder`;
const menuItem = (page, label) => page.locator('dialog[open] .sheet-item', { hasText: label });

async function openMenu(page) {
  await page.locator('.convo-head button[aria-label="More"]').click();
  await seen(page, 'dialog[open] .sheet-list');
}

// backgroundOf is the picture a card's face shows: a blob: URL is a
// photo fetched with the session, an /avatar/ URL is the drawn face.
const backgroundOf = (page, selector) => page.locator(selector).first().evaluate((el) => getComputedStyle(el).backgroundImage);

export default [
  test('closeness: the ladder, and profile photos only once both get closer', [
    'LADDER-2', 'LADDER-3', 'LADDER-6', 'LADDER-8', 'LADDER-10', 'PEOPLE-9', 'UPLOAD-1', 'UPLOAD-2', 'UPLOAD-6',
  ], async (t) => {
    const a = await t.person({ label: 'Ana', kind: 'member' });
    const b = await t.person({ label: 'Bram', kind: 'member', card: { gender: 'male' } });
    await givePhoto(t.base, a, 21);
    await givePhoto(t.base, b, 22);
    await a.page.reload();
    await enterWithToken(a.page, a.token);
    t.step('before: faces, a photo pill, no photo button, photos refused');
    await cardOf(a.page, b.user.id);
    await seen(a.page, `.pcard:has([data-key="knock-${b.user.id}"]) .pill[title*="photo"]`);
    assert((await backgroundOf(a.page, `[data-key="card-${b.user.id}"]`)).includes('/avatar/'), 'a photo showed before getting closer');
    await openDoor(a, b, a.user, b.user);
    assert(!(await a.page.locator('label[for="dm-photo"]').count()), 'the photo button showed before getting closer');
    const early = await uploadAs(t.base, a, photoFile(23));
    await sendRaw(a.page, { type: 'dm', to: b.user.id, media_id: early.id });
    await toastSeen(a.page, 'photos and voice notes open up once you both choose to get closer');
    t.step('the ladder');
    await a.page.locator(`${ladder(a.page, b.user.id)} button`, { hasText: 'Get closer' }).click();
    await seen(a.page, `${ladder(a.page, b.user.id)} .ladder-note`, { text: `Waiting for ${b.name}. Your ask stays until they answer.` });
    await seen(b.page, `${ladder(b.page, a.user.id)} .ladder-note`, { text: `${a.name} wants to get closer` });
    await b.page.locator(`${ladder(b.page, a.user.id)} button`, { hasText: 'Get closer too' }).click();
    for (const [page, peer] of [[a.page, b.user.id], [b.page, a.user.id]]) {
      await seen(page, `${ladder(page, peer)} .ladder-note`, { text: 'Photos are open' });
      await seen(page, '.door-banner', { text: 'You both chose to get closer. Photos are open.' });
    }
    t.step('after: the photo shows on the card, and photos can be sent');
    await showSide(a.page, 'Here now');
    await until(async () => (await backgroundOf(a.page, `[data-key="card-${b.user.id}"]`)).includes('blob:'), 'the photo on the card');
    await unseen(a.page, `.pcard:has([data-key="knock-${b.user.id}"]) .pill[title*="photo"]`);
    await openChatFromList(a.page, b.user.id);
    await a.page.setInputFiles('#dm-photo', photoFile(24));
    await dialogOpen(a.page, 'Send photo');
    await a.page.locator('dialog[open] button', { hasText: 'Send photo' }).click();
    await seen(b.page, '.bubbles .shot-btn.veiled', { text: 'Hold to view' });
  }),

  test('closeness: a private photo shows only while held; the viewer closes only on purpose', [
    'PHOTO-8', 'PHOTO-9', 'PHOTO-10', 'PHOTO-11', 'PHOTO-12', 'PHOTO-13', 'PHOTO-14', 'PHOTO-15', 'PHOTO-16',
  ], async (t) => {
    const a = await t.person({ label: 'Cleo' });
    const b = await t.person({ label: 'Dev' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    await a.page.setInputFiles('#dm-photo', photoFile(31));
    await a.page.locator('dialog[open] button', { hasText: 'Send photo' }).click();
    const held = await seen(b.page, '.bubbles .shot-btn.veiled', { text: 'Hold to view' });
    const viewer = 'dialog.lightbox[open]';
    const openViewer = async () => {
      await held.click();
      await seen(b.page, `${viewer} .viewer-stage`);
    };
    t.step('hold shows, release hides');
    await openViewer();
    const mid = await viewerPoint(b.page, 'photo');
    await b.page.mouse.move(mid.x, mid.y);
    await b.page.mouse.down();
    await seen(b.page, '.viewer-stage[data-shown]');
    await b.page.mouse.up();
    await unseen(b.page, '.viewer-stage[data-shown]');
    t.step('a press that slides off the photo does not close it');
    await b.page.mouse.down();
    const off = await viewerPoint(b.page, 'backdrop');
    await b.page.mouse.move(off.x, off.y, { steps: 5 });
    await b.page.mouse.up();
    await never(async () => !(await b.page.locator(viewer).count()), 'the viewer closed after a hold slid off the photo');
    t.step('Enter on Close after a hold closes it');
    await b.page.locator(`${viewer} .viewer-foot button`, { hasText: 'Close' }).focus();
    await b.page.keyboard.press('Enter');
    await unseen(b.page, viewer);
    t.step('a click beside the photo closes it');
    await openViewer();
    const beside = await viewerPoint(b.page, 'beside');
    assert(beside, 'no empty spot beside the photo to click');
    await b.page.mouse.click(beside.x, beside.y);
    await unseen(b.page, viewer);
    t.step('a click on the dark backdrop closes it');
    await openViewer();
    const backdrop = await viewerPoint(b.page, 'backdrop');
    await b.page.mouse.click(backdrop.x, backdrop.y);
    await unseen(b.page, viewer);
    t.step('a screenshot shortcut closes it and tells the sender');
    await openViewer();
    await b.page.keyboard.down('Meta');
    await b.page.keyboard.down('Shift');
    await b.page.keyboard.up('Shift');
    await b.page.keyboard.up('Meta');
    await unseen(b.page, viewer);
    await toastSeen(a.page, `${b.name} may have taken a screenshot of your photo`);
  }),

  test('closeness: letters between members', [
    'MENU-1', 'MENU-4', 'LETTER-1', 'LETTER-2', 'LETTER-3', 'LETTER-4', 'LETTER-5', 'LETTER-6', 'LETTER-9',
  ], async (t) => {
    const a = await t.person({ label: 'Ezra', kind: 'member' });
    const b = await t.person({ label: 'Faye', kind: 'member' });
    await openDoor(a, b, a.user, b.user);
    t.step('write; an empty letter is not sent');
    await openMenu(a.page);
    await menuItem(a.page, 'Write a letter').click();
    await dialogOpen(a.page, 'A letter takes a few hours to arrive.');
    await a.page.locator('dialog[open] button', { hasText: 'Send letter' }).click();
    await dialogOpen(a.page, 'A letter takes a few hours to arrive.');
    await a.page.fill('dialog[open] textarea', 'Dear Faye, it was good to talk.');
    await a.page.locator('dialog[open] button', { hasText: 'Send letter' }).click();
    await toastSeen(a.page, 'Your letter is on its way. It arrives around');
    await unseen(a.page, 'dialog[open]');
    t.step('one waiting letter at a time: the sheet stays, with the words and the reason');
    await openMenu(a.page);
    await menuItem(a.page, 'Write a letter').click();
    await a.page.fill('dialog[open] textarea', 'a second letter');
    await a.page.locator('dialog[open] button', { hasText: 'Send letter' }).click();
    await seen(a.page, 'dialog[open] .error-text', { text: 'Not sent. Your last letter to them has not arrived yet.' });
    assert(await a.page.inputValue('dialog[open] textarea') === 'a second letter', 'a refused letter lost its words');
    t.step('Close leaves the sheet');
    await a.page.locator('dialog[open] button', { hasText: 'Close' }).click();
    await unseen(a.page, 'dialog[open]');
    t.step('it arrives (the server checks once a minute)');
    await toastSeen(b.page, `A letter from ${a.name} arrived`, 150000);
    await showSide(b.page, 'Chats');
    await seen(b.page, '.letters-item .badge', { text: '1' });
    await b.page.locator('.letters-item').click();
    await dialogOpen(b.page, 'Dear Faye, it was good to talk.');
    await b.page.locator('dialog[open] button', { hasText: 'Close' }).click();
    await unseen(b.page, '.letters-item .badge');
  }, { timeout: 200000, background: true }),

  test('closeness: promises, notes, plain, and the chat menu', [
    'MENU-2', 'MENU-3', 'MENU-5', 'MENU-6', 'MENU-9', 'LETTER-7', 'PROMISE-1', 'PROMISE-2', 'PROMISE-3', 'PROMISE-4',
    'NOTE-1', 'NOTE-2', 'NOTE-3', 'NOTE-4',
  ], async (t) => {
    const a = await t.person({ label: 'Gail' });
    const b = await t.person({ label: 'Hugo' });
    await openDoor(a, b, a.user, b.user);
    t.step('a guest chat has no letters');
    await openMenu(a.page);
    assert(!(await menuItem(a.page, 'Write a letter').count()), 'guests were offered a letter');
    await menuItem(a.page, 'Close').click();
    await unseen(a.page, 'dialog[open]');
    t.step('View card');
    await openMenu(a.page);
    await menuItem(a.page, 'View card').click();
    await dialogOpen(a.page, b.name);
    await a.page.keyboard.press('Escape');
    t.step('pick this up tomorrow, and me too');
    await openMenu(a.page);
    await menuItem(a.page, 'Pick this up tomorrow').click();
    await toastSeen(a.page, `Saved. You will hear when ${b.name} is here.`);
    await seen(a.page, '.door-banner', { text: 'You said you would pick this up tomorrow.' });
    await seen(b.page, '.door-banner', { text: `${a.name} would like to pick this up tomorrow.` });
    await b.page.locator('.door-banner button', { hasText: 'Me too' }).click();
    await seen(b.page, '.door-banner', { text: 'You said you would pick this up tomorrow.' });
    t.step('a note to self');
    await openMenu(a.page);
    await menuItem(a.page, 'Note to self').click();
    await a.page.fill('dialog[open] input', 'likes night walks');
    await a.page.locator('dialog[open] button', { hasText: 'Save' }).click();
    await seen(a.page, '.memory .memory-note', { text: 'likes night walks' });
    await openMenu(a.page);
    await menuItem(a.page, 'Note to self').click();
    await a.page.fill('dialog[open] input', 'changed my mind');
    await a.page.locator('dialog[open] button', { hasText: 'Close' }).click();
    await seen(a.page, '.memory .memory-note', { text: 'likes night walks' });
    await openMenu(a.page);
    await menuItem(a.page, 'Note to self').click();
    await a.page.fill('dialog[open] input', '');
    await a.page.locator('dialog[open] button', { hasText: 'Save' }).click();
    await unseen(a.page, '.memory .memory-note');
    t.step('keep it plain');
    await openMenu(a.page);
    await menuItem(a.page, 'Keep it plain').click();
    await openMenu(a.page);
    await seen(a.page, 'dialog[open] .sheet-item', { text: 'Bring back the glow' });
    await menuItem(a.page, 'Bring back the glow').click();
    t.step('they come back on a new visit: the promise says so once');
    await showSide(a.page, 'Here now');
    await seen(a.page, `.pcard:has([data-key="knock-${b.user.id}"]) .pill.promise`);
    await b.page.close();
    await until(async () => !(await a.page.locator(`[data-key="knock-${b.user.id}"]`).count()), 'their card to go');
    await clearToasts(a.page);
    const back = await b.newTab();
    await enterWithToken(back, b.token);
    await toastSeen(a.page, `${b.name} is here. You said you would pick it up.`);
  }),

  test('closeness: the panic exit blocks in one tap; Undo in the note unblocks', ['BLOCK-8', 'BLOCK-9'], async (t) => {
    const a = await t.person({ label: 'Pia' });
    const b = await t.person({ label: 'Rex' });
    await openDoor(a, b, a.user, b.user);
    await writeInChat(b.page, 'something nobody wants to read');
    t.step('one tap on the shield: blocked, and the chat is gone');
    await a.page.locator(`.convo[data-peer="${b.user.id}"] .panic-btn`).click();
    await toastSeen(a.page, `${b.name} is blocked and this chat is gone.`);
    await unseen(a.page, `.convo[data-peer="${b.user.id}"]`);
    await showSide(a.page, 'Chats');
    await unseen(a.page, `.convo-item[data-peer="${b.user.id}"]`);
    await showSide(a.page, 'Here now');
    await unseen(a.page, `[data-key="knock-${b.user.id}"]`);
    await waitPhase(b.page, a.user.id, 'gone');
    t.step('Undo in the note unblocks; the chat stays gone');
    await a.page.locator('#toasts .toast .toast-act', { hasText: 'Undo' }).click();
    await seen(a.page, `[data-key="knock-${b.user.id}"]`);
    await showSide(a.page, 'Chats');
    await unseen(a.page, `.convo-item[data-peer="${b.user.id}"]`);
  }),

  test('closeness: block from the chat menu, the card and a knock; unblock from my card, and undo', [
    'MENU-7', 'MENU-8', 'CHAT-20', 'BLOCK-1', 'BLOCK-2', 'BLOCK-3', 'BLOCK-4', 'BLOCK-5', 'BLOCK-6', 'BLOCK-7', 'PERSON-4',
  ], async (t) => {
    const a = await t.person({ label: 'Iris' });
    const b = await t.person({ label: 'Jude' });
    await openDoor(a, b, a.user, b.user);
    t.step('Report in the chat menu opens the report sheet');
    await openMenu(a.page);
    await menuItem(a.page, 'Report').click();
    await dialogOpen(a.page, 'What is wrong?');
    await a.page.keyboard.press('Escape');
    await unseen(a.page, 'dialog[open]');
    t.step('block from the chat menu');
    await openMenu(a.page);
    await menuItem(a.page, 'Block').click();
    await toastSeen(a.page, 'Blocked. You will not see each other. You can undo this in your card.');
    await showSide(a.page, 'Chats');
    await unseen(a.page, `.convo-item[data-peer="${b.user.id}"]`);
    await showSide(a.page, 'Here now');
    await unseen(a.page, `[data-key="knock-${b.user.id}"]`);
    t.step('the other side sees them leave, and cannot write');
    await waitPhase(b.page, a.user.id, 'gone');
    await sendRaw(b.page, { type: 'dm', to: a.user.id, content: 'hello?' });
    await toastSeen(b.page, 'this person is not available');
    await sayInRoom(b.page, said('jude talks to the room'));
    await never(() => a.page.locator('#feed .line .text', { hasText: said('jude talks to the room') }).count(), 'a blocked person\'s line reached the room');
    t.step('my card lists the blocked person, and Unblock brings them back at once');
    await a.page.locator('.me-pill').click();
    const row = await seen(a.page, `dialog[open] .blocked-row[data-blocked="${b.user.id}"]`, { text: b.name });
    await row.locator('button', { hasText: 'Unblock' }).click();
    await seen(a.page, `dialog[open] .blocked-row[data-blocked="${b.user.id}"]`, { text: `${b.name} is unblocked.` });
    await seen(a.page, `[data-key="knock-${b.user.id}"]`);
    t.step('Undo in the same row blocks them again');
    await row.locator('button', { hasText: 'Undo' }).click();
    await unseen(a.page, `[data-key="knock-${b.user.id}"]`);
    await seen(row, 'button', { text: 'Unblock' });
    t.step('the list is kept after a reload');
    await a.page.reload();
    await waitLive(a.page);
    await a.page.locator('.me-pill').click();
    await (await seen(a.page, `dialog[open] .blocked-row[data-blocked="${b.user.id}"]`)).locator('button', { hasText: 'Unblock' }).click();
    await a.page.keyboard.press('Escape');
    await seen(a.page, `[data-key="knock-${b.user.id}"]`);
    await a.page.locator('.me-pill').click();
    await seen(a.page, 'dialog[open] .blocked-list', { text: 'You have not blocked anyone.' });
    await a.page.keyboard.press('Escape');
    t.step('block from a person\'s card');
    const bot = await t.bot('kip');
    await cardOf(a.page, bot.user.id);
    await a.page.click(`[data-key="card-${bot.user.id}"]`);
    await a.page.locator('dialog[open] button', { hasText: 'Block' }).click();
    await unseen(a.page, `[data-key="knock-${bot.user.id}"]`);
    await bot.waitFrame('presence', (f) => f.event === 'leave' && f.user_id === a.user.id);
  }),
];
