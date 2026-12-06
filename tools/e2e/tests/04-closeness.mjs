// Inside an open chat: getting closer, profile photos only once both
// get closer, private photos held to view, letters, the Leave sheet, and
// blocking.

import { assert, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import {
  cardOf, clickBesidePhoto, dialogOpen, enterWithToken, getCloser, givePhoto, openChatFromList, openDoor, openMe, pickSharePhoto, pressOnPhoto, sendPlainPhoto,
  pressScreenshotKeys, said, sayInRoom, sendRaw, showSide, uploadAs, viewerPoint, waitLive, waitPhase, writeInChat,
} from '../lib/drift.mjs';
import { photoFile } from '../lib/images.mjs';
import { test } from '../lib/suite.mjs';

const closerBar = (peerId) => `.convo[data-peer="${peerId}"] .closer-bar`;
const sheetItem = (page, label) => page.locator('dialog[open] .sheet-item', { hasText: label });

// openLeave opens the Leave sheet of the chat on screen.
async function openLeave(page) {
  await page.locator('.convo-head button', { hasText: 'Leave' }).click();
  await seen(page, 'dialog[open] .leave-sheet');
}

// expectGoneFromLists waits until peer is in neither Chats nor Tonight,
// as after a block.
async function expectGoneFromLists(page, peerId) {
  await showSide(page, 'Chats');
  await unseen(page, `.convo-item[data-peer="${peerId}"]`);
  await showSide(page, 'Tonight');
  await unseen(page, `[data-key="knock-${peerId}"]`);
}

// openBlocked opens Me, Blocked people.
const openBlocked = (page) => openMe(page, 'Blocked people');

// backgroundOf is the picture a card's face shows: a blob: URL is a
// photo fetched with the session, an /avatar/ URL is the drawn face.
const backgroundOf = (page, selector) => page.locator(selector).first().evaluate((el) => getComputedStyle(el).backgroundImage);

export default [
  test('closeness: getting closer, and profile photos only once both get closer', [
    'LADDER-2', 'LADDER-3', 'LADDER-6', 'LADDER-8', 'LADDER-10', 'UPLOAD-1', 'UPLOAD-2', 'UPLOAD-6',
  ], async (t) => {
    const a = await t.person({ label: 'Ana', kind: 'member' });
    const b = await t.person({ label: 'Bram', kind: 'member', card: { gender: 'male' } });
    await givePhoto(t.base, a, 21);
    await givePhoto(t.base, b, 22);
    await a.page.reload();
    await enterWithToken(a.page, a.token);
    t.step('before: faces, no photo button, photos refused');
    await cardOf(a.page, b.user.id);
    assert((await backgroundOf(a.page, `[data-key="card-${b.user.id}"]`)).includes('/avatar/'), 'a photo showed before getting closer');
    await openDoor(a, b, a.user, b.user);
    assert(!(await a.page.locator('.convo .share-btn').count()), 'Share showed before getting closer');
    const early = await uploadAs(t.base, a, photoFile(23));
    await sendRaw(a.page, { type: 'dm', to: b.user.id, media_id: early.id });
    await toastSeen(a.page, 'photos and voice notes open up once you both choose to get closer');
    t.step('the closer bar: one sentence, at most one button');
    await seen(a.page, closerBar(b.user.id), { text: 'Get closer to share photos and voice notes.' });
    await a.page.locator(`${closerBar(b.user.id)} button`, { hasText: 'Get closer' }).click();
    await seen(a.page, closerBar(b.user.id), { text: `Waiting for ${b.name}. Your ask stays until they answer.` });
    assert(!(await a.page.locator(`${closerBar(b.user.id)} button`).count()), 'a button while waiting');
    await seen(b.page, closerBar(a.user.id), { text: `${a.name} wants to get closer.` });
    await b.page.locator(`${closerBar(a.user.id)} button`, { hasText: 'Get closer' }).click();
    for (const [page, peer] of [[a.page, b.user.id], [b.page, a.user.id]]) {
      await seen(page, closerBar(peer), { text: 'You are close. Photos and voice notes are open.' });
      await seen(page, '.door-banner', { text: 'You both chose to get closer. Photos are open.' });
    }
    t.step('after: the photo shows on the card, and photos can be sent');
    await showSide(a.page, 'Tonight');
    await until(async () => (await backgroundOf(a.page, `[data-key="card-${b.user.id}"]`)).includes('blob:'), 'the photo on the card');
    await openChatFromList(a.page, b.user.id);
    await pickSharePhoto(a.page, photoFile(24));
    await dialogOpen(a.page, 'Send photo');
    await a.page.locator('dialog[open] button', { hasText: 'Send photo' }).click();
    await seen(b.page, '.bubbles .once-bubble', { text: 'Tap to open' });
  }),

  test('closeness: a private photo shows only while held; the viewer closes only on purpose', [
    'PHOTO-8', 'PHOTO-9', 'PHOTO-10', 'PHOTO-11', 'PHOTO-12', 'PHOTO-13', 'PHOTO-14', 'PHOTO-15', 'PHOTO-16',
  ], async (t) => {
    const a = await t.person({ label: 'Cleo' });
    const b = await t.person({ label: 'Dev' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    // Photos from the app are always view once; a plain one comes only
    // from a raw frame, and is held to view.
    await sendPlainPhoto(t.base, a, b.user.id, photoFile(31));
    const held = await seen(b.page, '.bubbles .shot-btn.veiled', { text: 'Hold to view' });
    const viewer = 'dialog.lightbox[open]';
    const openViewer = async () => {
      await held.click();
      await seen(b.page, `${viewer} .viewer-stage`);
    };
    t.step('hold shows, release hides');
    await openViewer();
    await pressOnPhoto(b.page);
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
    await clickBesidePhoto(b.page);
    await unseen(b.page, viewer);
    t.step('a click on the dark backdrop closes it');
    await openViewer();
    const backdrop = await viewerPoint(b.page, 'backdrop');
    await b.page.mouse.click(backdrop.x, backdrop.y);
    await unseen(b.page, viewer);
    t.step('a screenshot shortcut closes it and tells the sender');
    await openViewer();
    await pressScreenshotKeys(b.page);
    await unseen(b.page, viewer);
    await toastSeen(a.page, `${b.name} may have taken a screenshot of your photo`);
  }),

  test('closeness: letters between members', [
    'LEAVE-1', 'LEAVE-4', 'LETTER-1', 'LETTER-2', 'LETTER-3', 'LETTER-4', 'LETTER-5', 'LETTER-6', 'LETTER-9',
  ], async (t) => {
    const a = await t.person({ label: 'Ezra', kind: 'member' });
    const b = await t.person({ label: 'Faye', kind: 'member' });
    await openDoor(a, b, a.user, b.user);
    t.step('write; an empty letter is not sent');
    await openLeave(a.page);
    await sheetItem(a.page, 'Write a letter').click();
    await dialogOpen(a.page, 'A letter takes a few hours to arrive.');
    await a.page.locator('dialog[open] button', { hasText: 'Send letter' }).click();
    await dialogOpen(a.page, 'A letter takes a few hours to arrive.');
    await a.page.fill('dialog[open] textarea', 'Dear Faye, it was good to talk.');
    await a.page.locator('dialog[open] button', { hasText: 'Send letter' }).click();
    await toastSeen(a.page, 'Your letter is on its way. It arrives around');
    await unseen(a.page, 'dialog[open]');
    t.step('one waiting letter at a time: the sheet stays, with the words and the reason');
    await openLeave(a.page);
    await sheetItem(a.page, 'Write a letter').click();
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

  test('closeness: one letter after a chat ended, still offered after a reload', [
    'LETTER-10', 'LETTER-11', 'LETTER-12',
  ], async (t) => {
    const a = await t.person({ label: 'Iris', kind: 'member' });
    const b = await t.person({ label: 'Joel', kind: 'member' });
    await openDoor(a, b, a.user, b.user);
    t.step('they leave for good: the ended chat offers one letter');
    await b.close();
    await waitPhase(a.page, b.user.id, 'gone');
    const ended = `.convo[data-peer="${b.user.id}"] .composer.ended`;
    await seen(a.page, `${ended} button`, { text: 'Write a letter' });
    t.step('a reload keeps the offer (hello.letter_to), on the past chat');
    await a.page.reload();
    await waitLive(a.page);
    await openChatFromList(a.page, b.user.id);
    await waitPhase(a.page, b.user.id, 'past');
    await a.page.locator(`${ended} button`, { hasText: 'Write a letter' }).click();
    await dialogOpen(a.page, 'A letter takes a few hours to arrive.');
    await a.page.fill('dialog[open] textarea', 'Dear Joel, you left before I could say goodbye.');
    await a.page.locator('dialog[open] button', { hasText: 'Send letter' }).click();
    await toastSeen(a.page, 'Your letter is on its way. It arrives around');
  }),

  test('closeness: the Leave sheet: no letters for guests, Report, Cancel', [
    'LEAVE-1', 'LEAVE-3', 'LEAVE-5', 'LETTER-7',
  ], async (t) => {
    const a = await t.person({ label: 'Gail' });
    const b = await t.person({ label: 'Hugo' });
    await openDoor(a, b, a.user, b.user);
    t.step('a guest chat has no letters');
    await openLeave(a.page);
    await seen(a.page, 'dialog[open] .btn.primary', { text: `Leave and block ${b.name}` });
    assert(!(await sheetItem(a.page, 'Write a letter').count()), 'guests were offered a letter');
    t.step('Cancel changes nothing');
    await sheetItem(a.page, 'Cancel').click();
    await unseen(a.page, 'dialog[open]');
    await waitPhase(a.page, b.user.id, 'open');
    t.step('Report opens the report sheet');
    await openLeave(a.page);
    await sheetItem(a.page, `Report ${b.name}`).click();
    await dialogOpen(a.page, 'What is wrong?');
    await a.page.keyboard.press('Escape');
    await unseen(a.page, 'dialog[open]');
    await waitPhase(a.page, b.user.id, 'open');
  }),

  test('closeness: Leave and block; Undo in the note unblocks', ['LEAVE-2', 'BLOCK-8', 'BLOCK-9'], async (t) => {
    const a = await t.person({ label: 'Pia' });
    const b = await t.person({ label: 'Rex' });
    await openDoor(a, b, a.user, b.user);
    await writeInChat(b.page, 'something nobody wants to read');
    t.step('Leave, then Leave and block: blocked, and the chat is gone');
    await openLeave(a.page);
    await a.page.locator('dialog[open] .btn.primary', { hasText: `Leave and block ${b.name}` }).click();
    await toastSeen(a.page, `${b.name} is blocked and this chat is gone.`);
    await unseen(a.page, `.convo[data-peer="${b.user.id}"]`);
    await expectGoneFromLists(a.page, b.user.id);
    await waitPhase(b.page, a.user.id, 'gone');
    t.step('Undo in the note unblocks; the chat stays gone');
    await a.page.locator('#toasts .toast .toast-act', { hasText: 'Undo' }).click();
    await seen(a.page, `[data-key="knock-${b.user.id}"]`);
    await showSide(a.page, 'Chats');
    await unseen(a.page, `.convo-item[data-peer="${b.user.id}"]`);
  }),

  test('closeness: block from the card and a knock; unblock from Me, and undo', [
    'CHAT-20', 'BLOCK-1', 'BLOCK-2', 'BLOCK-3', 'BLOCK-4', 'BLOCK-5', 'BLOCK-6', 'BLOCK-7', 'PERSON-4',
  ], async (t) => {
    const a = await t.person({ label: 'Iris' });
    const b = await t.person({ label: 'Jude' });
    await openDoor(a, b, a.user, b.user);
    t.step('block from their card sheet');
    await cardOf(a.page, b.user.id);
    await a.page.click(`[data-key="card-${b.user.id}"]`);
    await a.page.locator('dialog[open] button', { hasText: `Block ${b.name}` }).click();
    await toastSeen(a.page, 'Blocked. You will not see each other.');
    await expectGoneFromLists(a.page, b.user.id);
    t.step('the other side sees them leave, and cannot write');
    await waitPhase(b.page, a.user.id, 'gone');
    await sendRaw(b.page, { type: 'dm', to: a.user.id, content: 'hello?' });
    await toastSeen(b.page, 'this person is not available');
    await sayInRoom(b.page, said('jude talks to the room'));
    await showSide(a.page, 'Lounge');
    await never(() => a.page.locator('#feed .line .text', { hasText: said('jude talks to the room') }).count(), 'a blocked person\'s line reached the room');
    t.step('Me, Blocked people lists them, and Unblock brings them back at once');
    await showSide(a.page, 'Tonight');
    await openBlocked(a.page);
    const row = await seen(a.page, `dialog[open] .blocked-row[data-blocked="${b.user.id}"]`, { text: b.name });
    await row.locator('button', { hasText: 'Unblock' }).click();
    await seen(a.page, `dialog[open] .blocked-row[data-blocked="${b.user.id}"]`, { text: `${b.name} is unblocked.` });
    await until(async () => (await a.page.locator(`[data-key="knock-${b.user.id}"]`).count()) > 0, 'their card back on Tonight');
    t.step('Undo in the same row blocks them again');
    await row.locator('button', { hasText: 'Undo' }).click();
    await until(async () => !(await a.page.locator(`[data-key="knock-${b.user.id}"]`).count()), 'their card gone again');
    await seen(row, 'button', { text: 'Unblock' });
    t.step('the list is kept after a reload');
    await a.page.reload();
    await waitLive(a.page);
    await openBlocked(a.page);
    await (await seen(a.page, `dialog[open] .blocked-row[data-blocked="${b.user.id}"]`)).locator('button', { hasText: 'Unblock' }).click();
    await a.page.keyboard.press('Escape');
    await seen(a.page, `[data-key="knock-${b.user.id}"]`);
    await openBlocked(a.page);
    await seen(a.page, 'dialog[open] .blocked-list', { text: 'You have not blocked anyone.' });
    await a.page.keyboard.press('Escape');
    t.step('block from a knock');
    const bot = await t.bot('kip');
    bot.send({ type: 'dm', to: a.user.id, content: 'hello from kip' });
    await toastSeen(a.page, `${bot.name} knocked`);
    await a.page.locator('#toasts .toast', { hasText: bot.name }).locator('.toast-act', { hasText: 'See' }).click();
    await a.page.locator('.knock-panel button', { hasText: `Block ${bot.name}` }).click();
    await unseen(a.page, `.convo[data-peer="${bot.user.id}"]`);
    await bot.waitFrame('presence', (f) => f.event === 'leave' && f.user_id === a.user.id);
  }),
];
