// Images in the room: the send sheet, failed uploads, blur, the GIF and
// photo picker, the viewer, and view-once photos opened once.

import { assert, clearToasts, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import { dialogOpen, uploadAs, viewerPoint } from '../lib/drift.mjs';
import { animatedGif, hugeImage, notAnImage, photoFile } from '../lib/images.mjs';
import { test } from '../lib/suite.mjs';

const sheet = 'dialog[open] .send-sheet';
const viewer = 'dialog.lightbox[open]';
const lineCount = (page) => page.locator('#feed .line').count();

// sendToRoom uploads a photo from the room's photo button and sends it,
// with view once if asked.
async function sendToRoom(page, file, { once = false } = {}) {
  await page.setInputFiles('#room-photo', file);
  await seen(page, sheet);
  await page.locator(`${sheet} .switch-row`, { hasText: 'View once' }).locator('input').setChecked(once);
  await page.locator(`${sheet} button`, { hasText: 'Send photo' }).click();
  await unseen(page, sheet);
}

export default [
  test('images: a room photo, veiled for others, and the viewer', [
    'UPLOAD-1', 'UPLOAD-2', 'UPLOAD-6', 'PHOTO-1', 'PHOTO-2', 'PHOTO-3', 'PHOTO-4', 'PHOTO-5', 'PHOTO-6', 'PHOTO-7', 'PHOTO-13',
    'PHOTO-14', 'PHOTO-17', 'REPORT-1', 'REPORT-5',
  ], async (t) => {
    const a = await t.person({ label: 'Lin' });
    const b = await t.person({ label: 'Mo' });
    const c = await t.person({ label: 'Nell' });
    c.expectHttpError('/thumb');
    await c.page.route('**/media/t/**/thumb', (route) => route.abort('failed'));
    await sendToRoom(a.page, photoFile(41));
    t.step('mine is never veiled; a click on the photo keeps the viewer open');
    const mine = await seen(a.page, '#feed .line.mine .shot-btn:not(.veiled)');
    const shot = `#feed .line[data-id="${await a.page.locator('#feed .line.mine').last().getAttribute('data-id')}"] .shot-btn`;
    await mine.click();
    await seen(a.page, `${viewer} canvas.viewer-photo`);
    const mid = await viewerPoint(a.page, 'photo');
    await a.page.mouse.click(mid.x, mid.y);
    await never(async () => !(await a.page.locator(viewer).count()), 'a click on the photo closed the viewer');
    const backdrop = await viewerPoint(a.page, 'backdrop');
    await a.page.mouse.click(backdrop.x, backdrop.y);
    await unseen(a.page, viewer);
    t.step('others see it veiled until they tap');
    const theirs = await seen(b.page, `${shot}.veiled`, { text: 'Tap to view' });
    await theirs.click();
    await seen(b.page, `${shot}:not(.veiled)`);
    await b.page.locator(shot).click();
    await seen(b.page, `${viewer} canvas.viewer-photo`);
    const beside = await viewerPoint(b.page, 'beside');
    assert(beside, 'no empty spot beside the photo to click');
    await b.page.mouse.click(beside.x, beside.y);
    await unseen(b.page, viewer);
    await b.page.locator(shot).click();
    await b.page.locator(`${viewer} .viewer-foot button`, { hasText: 'Close' }).click();
    await unseen(b.page, viewer);
    t.step('Report from the viewer');
    await b.page.locator(shot).click();
    await b.page.locator(`${viewer} .viewer-foot button`, { hasText: 'Report photo' }).click();
    await dialogOpen(b.page, 'What is wrong?');
    await b.page.locator('dialog[open] .chip', { hasText: 'Nudity' }).click();
    await b.page.locator('dialog[open] button', { hasText: 'Send report' }).click();
    await toastSeen(b.page, 'Thanks. A moderator will look at it.');
    t.step('a photo that cannot load');
    b.expectHttpError('/media/t/');
    await b.page.route('**/media/t/**/full', (route) => route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"image not found"}' }));
    await b.page.locator(shot).click();
    await toastSeen(b.page, 'image not found');
    await unseen(b.page, viewer);
    t.step('a thumbnail that cannot load leaves a placeholder');
    await seen(c.page, `${shot} canvas.shot.broken`);
  }),

  test('images: failed uploads and Cancel send nothing', ['UPLOAD-3', 'UPLOAD-4', 'UPLOAD-5', 'UPLOAD-7'], async (t) => {
    const a = await t.person({ label: 'Oto' });
    a.expectHttpError('/media/upload');
    const before = await lineCount(a.page);
    await a.page.setInputFiles('#room-photo', notAnImage());
    await toastSeen(a.page, 'only JPEG, PNG, GIF and WebP images are allowed');
    await a.page.setInputFiles('#room-photo', hugeImage());
    await toastSeen(a.page, 'image is too large');
    await a.page.route('**/media/upload', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"internal server error"}' }));
    await a.page.setInputFiles('#room-photo', photoFile(42));
    await toastSeen(a.page, 'Something went wrong on our side');
    await a.page.unroute('**/media/upload');
    await a.page.setInputFiles('#room-photo', photoFile(43));
    await seen(a.page, sheet);
    await a.page.locator(`${sheet} button`, { hasText: 'Cancel' }).click();
    await unseen(a.page, sheet);
    await never(async () => (await lineCount(a.page)) !== before, 'a cancelled photo was sent');
  }),

  test('images: blur in the browser, the whole photo, and back', ['UPLOAD-8', 'UPLOAD-9', 'UPLOAD-11', 'UPLOAD-12'], async (t) => {
    const a = await t.person({ label: 'Ori' });
    await a.page.setInputFiles('#room-photo', photoFile(45));
    await seen(a.page, sheet);
    const stored = a.page.waitForResponse((r) => r.url().includes('/blurred') && r.status() === 201, { timeout: 30000 });
    const blur = a.page.locator(`${sheet} .switch-row`, { hasText: 'Blur faces' }).locator('input');
    await blur.check();
    // The test photos are drawn, not real faces: the detector runs in the
    // page and finds none, and the copy is still made and stored.
    await seen(a.page, `${sheet} .send-status`, { text: 'No faces found.', timeout: 30000 });
    await stored;
    t.step('the whole photo');
    await a.page.locator(`${sheet} button`, { hasText: 'Blur the whole photo' }).click();
    await seen(a.page, `${sheet} .send-status`, { text: 'Whole photo blurred.', timeout: 30000 });
    t.step('blur off shows the original, and it sends');
    await blur.uncheck();
    await until(async () => (await a.page.locator(`${sheet} .send-status`).textContent()) === '', 'the status cleared');
    const before = await lineCount(a.page);
    await a.page.locator(`${sheet} button`, { hasText: 'Send photo' }).click();
    await until(async () => (await lineCount(a.page)) > before, 'the photo reached the room');
  }, { timeout: 90000 }),

  test('images: blur fails closed, and GIFs cannot be blurred', ['UPLOAD-8', 'UPLOAD-10', 'UPLOAD-14'], async (t) => {
    const a = await t.person({ label: 'Pim' });
    // No detector in the browser, so blur falls back to the server's face
    // service, which the suite does not run: blur must fail closed.
    await a.page.route('**/vendor/mediapipe/**', (route) => route.abort());
    a.expectHttpError('/blur');
    a.expectHttpError('/vendor/mediapipe');
    await a.page.setInputFiles('#room-photo', photoFile(44));
    await seen(a.page, sheet);
    const blur = a.page.locator(`${sheet} .switch-row`, { hasText: 'Blur faces' }).locator('input');
    await blur.check();
    await seen(a.page, `${sheet} .send-status`, { text: 'can\'t blur photos right now' });
    assert(!(await blur.isChecked()), 'the blur switch stayed on after blur failed');
    assert(await a.page.locator(`${sheet} button`, { hasText: 'Send photo' }).isEnabled(), 'Send stayed disabled after blur failed');
    await a.page.locator(`${sheet} button`, { hasText: 'Cancel' }).click();
    t.step('a GIF');
    await a.page.setInputFiles('#room-photo', animatedGif());
    await seen(a.page, sheet, { text: 'GIFs can\'t be blurred' });
    assert(await a.page.locator(`${sheet} .switch-row`, { hasText: 'Blur faces' }).locator('input').isDisabled(), 'GIF blur switch is enabled');
  }),

  test('images: the picker\'s Recent tab: send again', ['GIF-5'], async (t) => {
    const a = await t.person({ label: 'Quin' });
    await sendToRoom(a.page, photoFile(45));
    await seen(a.page, '#feed .line.mine .shot-btn');
    const sent = await lineCount(a.page);
    await a.page.locator('.pane.main .gif-btn').click();
    await seen(a.page, 'dialog[open] .picker .tab[aria-selected="true"]', { text: 'Recent' });
    await a.page.locator('dialog[open] .gif-tile:not(.upload)').first().click();
    await unseen(a.page, 'dialog[open] .picker');
    await until(async () => (await lineCount(a.page)) > sent, 'the recent photo sent again');
    t.step('the photo sent again keeps its thumbnail in Recent');
    await a.page.locator('.pane.main .gif-btn').click();
    await seen(a.page, 'dialog[open] .gif-tile:not(.upload) canvas.recent-thumb');
    await never(async () => !(await a.page.locator('dialog[open] .gif-tile:not(.upload)').count()), 'the recent tile disappeared');
  }),

  test('images: the picker\'s Recent tab: upload, GIFs tab, clear', ['GIF-1', 'GIF-2', 'GIF-3', 'GIF-4', 'GIF-6', 'GIF-8', 'GIF-15'], async (t) => {
    const a = await t.person({ label: 'Ruth' });
    const gifsOff = (await a.api('GET', '/gifs?q=&next=')).status === 404;
    if (gifsOff) a.expectHttpError('/gifs');
    const sent = await lineCount(a.page);
    t.step('with no recents and search off, Recent says what it is for');
    await a.page.locator('.pane.main .gif-btn').click();
    if (gifsOff) await seen(a.page, 'dialog[open] .picker-body', { text: 'GIF search is not switched on for this server yet.' });
    await a.page.locator('dialog[open] .picker .tab', { hasText: 'Recent' }).click();
    await seen(a.page, 'dialog[open] .picker-body', { text: 'Photos and GIFs you send land here' });
    t.step('the upload tile sends at once');
    await a.page.setInputFiles('#picker-photo', photoFile(46));
    await unseen(a.page, 'dialog[open] .picker');
    await until(async () => (await lineCount(a.page)) > sent, 'the uploaded photo');
    t.step('the GIFs tab');
    await a.page.locator('.pane.main .gif-btn').click();
    await seen(a.page, 'dialog[open] .picker .tab[aria-selected="true"]', { text: 'Recent' });
    await a.page.locator('dialog[open] .picker .tab', { hasText: 'GIFs' }).click();
    if (gifsOff) await seen(a.page, 'dialog[open] .picker-body', { text: 'GIF search is not switched on for this server yet.' });
    else await seen(a.page, 'dialog[open] .picker-body .credit');
    t.step('clear recents');
    await a.page.locator('dialog[open] .picker .tab', { hasText: 'Recent' }).click();
    await a.page.locator('dialog[open] button', { hasText: 'Clear recents' }).click();
    await seen(a.page, 'dialog[open] .picker-body', { text: 'Photos and GIFs you send land here' });
    await a.page.locator('dialog[open] .picker-top button[aria-label="Close"]').click();
    await unseen(a.page, 'dialog[open]');
  }),

  test('images: GIF search with a library answering', [
    'GIF-7 (fake server)', 'GIF-9 (fake server)', 'GIF-10 (fake server)', 'GIF-11 (fake server)', 'GIF-12 (fake server)',
    'GIF-13 (fake server)', 'GIF-14 (fake server)',
  ], async (t) => {
    const a = await t.person({ label: 'Rae' });
    a.expectHttpError('/gifs');
    const real = await uploadAs(t.base, a, animatedGif());
    // The library is canned; the import answers with a real upload, so the
    // send goes through the real server.
    let importFails = true;
    await a.page.route('**/gifs?**', (route) => {
      const q = new URL(route.request().url()).searchParams.get('q');
      if (q === 'broken') return route.fulfill({ status: 415, contentType: 'application/json', body: '{"error":"the GIF library did not answer, try again"}' });
      const results = q === 'nothing' ? [] : [{ id: 'abc', title: `cat ${q}`, preview_url: '/flags/pt.svg', width: 200, height: 150 }];
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ results, next: '', provider: 'giphy' }) });
    });
    await a.page.route('**/gifs/import', (route) => (importFails
      ? route.fulfill({ status: 415, contentType: 'application/json', body: '{"error":"the GIF library did not answer, try again"}' })
      : route.fulfill({ status: 201, contentType: 'application/json', body: JSON.stringify(real) })));
    await a.page.locator('.pane.main .gif-btn').click();
    await seen(a.page, 'dialog[open] .picker .credit', { text: 'Powered by GIPHY' });
    await seen(a.page, 'dialog[open] .gif-tile[title="cat "]');
    await a.page.fill('dialog[open] input[type=search]', 'nothing');
    await seen(a.page, 'dialog[open] .picker-body', { text: 'No GIFs for that. Try another word.' });
    await a.page.fill('dialog[open] input[type=search]', 'broken');
    await seen(a.page, 'dialog[open] .picker-body', { text: 'the GIF library did not answer' });
    await a.page.fill('dialog[open] input[type=search]', 'dance');
    const tile = await seen(a.page, 'dialog[open] .gif-tile[title="cat dance"]');
    t.step('an import that fails keeps the picker open');
    await tile.click();
    await toastSeen(a.page, 'the GIF library did not answer, try again');
    await seen(a.page, 'dialog[open] .picker');
    importFails = false;
    const before = await lineCount(a.page);
    await tile.click();
    await unseen(a.page, 'dialog[open] .picker');
    await until(async () => (await lineCount(a.page)) > before, 'the GIF in the room');
    await seen(a.page, '#feed .line.mine .shot-btn.gif');
  }),

  test('images: a view-once photo opens once, then never again', [
    'UPLOAD-13', 'ONCE-1', 'ONCE-3', 'ONCE-4', 'ONCE-5', 'ONCE-6', 'ONCE-7', 'ONCE-8', 'ONCE-9',
  ], async (t) => {
    const a = await t.person({ label: 'Sol' });
    const b = await t.person({ label: 'Tam' });
    // sendOnce posts a view-once photo and returns the selector of its bubble.
    const sendOnce = async (seed) => {
      const count = await a.page.locator('#feed .line.mine .once-bubble').count();
      await sendToRoom(a.page, photoFile(seed), { once: true });
      await until(async () => (await a.page.locator('#feed .line.mine .once-bubble').count()) > count, 'my view-once bubble');
      const id = await a.page.locator('#feed .line.mine .once-bubble').last().getAttribute('data-once');
      return `#feed .once-bubble[data-once="${id}"]`;
    };
    const first = await sendOnce(51);
    await seen(a.page, `${first}[data-state="sent"]`, { text: 'Sent' });
    const sealed = await seen(b.page, `${first}[data-state="sealed"]`, { text: 'Tap to open' });
    t.step('no answer: nothing is claimed, it stays sealed');
    b.expectHttpError('/media/t/');
    await b.page.route('**/media/t/**', (route) => route.abort('internetdisconnected'));
    await sealed.click();
    await seen(b.page, '#toasts .toast.bad');
    await seen(b.page, `${first}[data-state="sealed"]:not([disabled])`, { text: 'Tap to open' });
    await b.page.unroute('**/media/t/**');
    t.step('open, close: spent on both sides');
    await sealed.click();
    await seen(b.page, `${viewer} .viewer-stage`);
    await b.page.locator(`${viewer} .viewer-foot button`, { hasText: 'Close' }).click();
    await unseen(b.page, viewer);
    await seen(b.page, `${first}[data-state="spent"]`, { text: 'Opened' });
    await seen(a.page, `${first}[data-state="opened"]`, { text: 'Opened' });
    t.step('a reload keeps it spent');
    await b.page.reload();
    await seen(b.page, `${first}[data-state="spent"][disabled]`);
    t.step('the server refuses a second open, even with the device forgetting');
    await b.page.evaluate(() => { for (const k of Object.keys(localStorage)) if (k.startsWith('drift.spent.')) localStorage.removeItem(k); });
    await b.page.reload();
    await (await seen(b.page, `${first}[data-state="sealed"]`)).click();
    await toastSeen(b.page, 'already opened. View-once photos and play-once voice notes open one time');
    await seen(b.page, `${first}[data-state="spent"]`);
    t.step('a screenshot shortcut spends it');
    await clearToasts(b.page);
    const second = await sendOnce(52);
    await (await seen(b.page, `${second}[data-state="sealed"]`)).click();
    await seen(b.page, `${viewer} .viewer-stage`);
    await b.page.keyboard.down('Meta');
    await b.page.keyboard.down('Shift');
    await b.page.keyboard.up('Shift');
    await b.page.keyboard.up('Meta');
    await unseen(b.page, viewer);
    await seen(b.page, `${second}[data-state="spent"]`);
    t.step('ten seconds of holding spends it');
    const third = await sendOnce(53);
    await (await seen(b.page, `${third}[data-state="sealed"]`)).click();
    await seen(b.page, `${viewer} .viewer-stage`);
    const mid = await viewerPoint(b.page, 'photo');
    await b.page.mouse.move(mid.x, mid.y);
    await b.page.mouse.down();
    await unseen(b.page, viewer, { timeout: 14000 });
    await b.page.mouse.up();
    await seen(b.page, `${third}[data-state="spent"]`);
  }, { timeout: 90000 }),
];
