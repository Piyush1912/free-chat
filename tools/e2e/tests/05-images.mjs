// Images in a private chat once both got closer (the Lounge is text
// only): Share, the send sheet, failed uploads, blur, the viewer, and
// view-once photos, which every photo sent from the app now is.

import { assert, clearToasts, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import {
  clickBesidePhoto, dialogOpen, getCloser, openChatFromList, openDoor, openShare, pickSharePhoto, pressScreenshotKeys, sendPlainPhoto,
  sendRaw, uploadAs, viewerPoint,
} from '../lib/drift.mjs';
import { animatedGif, heicPhoto, hugeImage, notAnImage, photoFile } from '../lib/images.mjs';
import { test } from '../lib/suite.mjs';

const sheet = 'dialog[open] .send-sheet';
const viewer = 'dialog.lightbox[open]';
const lineCount = (page) => page.locator('.bubbles .msg').count();

// closeChat makes two people with an open chat in which both got closer,
// so photos and voice notes can be shared.
async function closeChat(t, aLabel, bLabel) {
  const a = await t.person({ label: aLabel });
  const b = await t.person({ label: bLabel });
  await openDoor(a, b, a.user, b.user);
  await getCloser(a, b, a.user, b.user);
  return { a, b };
}

// sendPhoto shares a photo from the chat's Share sheet and sends it. It is
// always view once: the sheet says so and has no switch for it.
async function sendPhoto(page, file) {
  await pickSharePhoto(page, file);
  await seen(page, sheet, { text: 'View once: they can open it one time, for 10 seconds.' });
  assert(!(await page.locator(`${sheet} .switch-row`, { hasText: 'View once' }).count()), 'a View once switch in the send sheet');
  await page.locator(`${sheet} button`, { hasText: 'Send photo' }).click();
  await unseen(page, sheet);
}

export default [
  test('images: a photo in a close chat, the viewer, and Report photo', [
    'UPLOAD-1', 'UPLOAD-2', 'UPLOAD-6', 'PHOTO-3', 'PHOTO-4', 'PHOTO-5', 'PHOTO-6', 'PHOTO-7', 'PHOTO-13',
    'PHOTO-14', 'PHOTO-17', 'REPORT-1', 'REPORT-5', 'ROOM-11',
  ], async (t) => {
    const { a, b } = await closeChat(t, 'Lin', 'Mo');
    b.expectHttpError('/thumb');
    await b.page.route('**/media/t/**/thumb', (route) => route.abort('failed'));
    // The viewer and Report photo are for photos that are not view once,
    // which only a raw frame sends now.
    await sendPlainPhoto(t.base, a, b.user.id, photoFile(41));
    t.step('mine is never held; a click on the photo keeps the viewer open');
    const mine = await seen(a.page, '.bubbles .msg.mine .shot-btn:not(.veiled)');
    await mine.click();
    await seen(a.page, `${viewer} canvas.viewer-photo`);
    const mid = await viewerPoint(a.page, 'photo');
    await a.page.mouse.click(mid.x, mid.y);
    await never(async () => !(await a.page.locator(viewer).count()), 'a click on the photo closed the viewer');
    const backdrop = await viewerPoint(a.page, 'backdrop');
    await a.page.mouse.click(backdrop.x, backdrop.y);
    await unseen(a.page, viewer);
    await mine.click();
    await clickBesidePhoto(a.page);
    await unseen(a.page, viewer);
    await mine.click();
    await a.page.locator(`${viewer} .viewer-foot button`, { hasText: 'Close' }).click();
    await unseen(a.page, viewer);
    t.step('a thumbnail that cannot load leaves a placeholder');
    const theirs = '.bubbles .msg:not(.mine) .shot-btn';
    await seen(b.page, `${theirs} canvas.shot.broken`);
    await b.page.unroute('**/media/t/**/thumb');
    t.step('Report photo from the viewer');
    await b.page.locator(theirs).last().click();
    await b.page.locator(`${viewer} .viewer-foot button`, { hasText: 'Report photo' }).click();
    await dialogOpen(b.page, 'What is wrong?');
    await b.page.locator('dialog[open] .chip', { hasText: 'Nudity' }).click();
    await b.page.locator('dialog[open] button', { hasText: 'Send report' }).click();
    await toastSeen(b.page, 'Thanks. A moderator will look at it.');
    t.step('a photo that cannot load');
    b.expectHttpError('/media/t/');
    await b.page.route('**/media/t/**/full', (route) => route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"image not found"}' }));
    await b.page.locator(theirs).last().click();
    await toastSeen(b.page, 'image not found');
    await unseen(b.page, viewer);
    t.step('the Lounge refuses a photo sent anyway');
    const up = await uploadAs(t.base, a, photoFile(47));
    await sendRaw(a.page, { type: 'chat', room_id: 1, media_id: up.id });
    await toastSeen(a.page, 'rooms are text only; send photos in a private chat');
  }),

  test('images: Share, failed uploads and Cancel send nothing', ['SHARE-1', 'SHARE-2', 'SHARE-4', 'UPLOAD-3', 'UPLOAD-4', 'UPLOAD-5', 'UPLOAD-7', 'UPLOAD-15'], async (t) => {
    const { a } = await closeChat(t, 'Oto', 'Oya');
    a.expectHttpError('/media/upload');
    const before = await lineCount(a.page);
    t.step('Share is one word button: Photo, Voice note, Cancel');
    const share = await openShare(a.page);
    for (const label of ['Photo', 'Voice note', 'Cancel']) await seen(a.page, 'dialog[open] .sheet-item', { text: label });
    await share.locator('.sheet-item', { hasText: 'Cancel' }).click();
    await unseen(a.page, 'dialog[open] .sheet-list');
    await pickSharePhoto(a.page, notAnImage());
    await toastSeen(a.page, 'only JPEG, PNG, GIF and WebP images are allowed');
    await pickSharePhoto(a.page, hugeImage());
    await toastSeen(a.page, 'image is too large');
    await pickSharePhoto(a.page, heicPhoto());
    await toastSeen(a.page, 'HEIC photos are not supported yet. Choose a JPEG or PNG.');
    await a.page.route('**/media/upload', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"internal server error"}' }));
    await pickSharePhoto(a.page, photoFile(42));
    await toastSeen(a.page, 'Something went wrong on our side');
    await a.page.unroute('**/media/upload');
    await pickSharePhoto(a.page, photoFile(43));
    await seen(a.page, sheet);
    await a.page.locator(`${sheet} button`, { hasText: 'Cancel' }).click();
    await unseen(a.page, sheet);
    await never(async () => (await lineCount(a.page)) !== before, 'a cancelled photo was sent');
  }),

  test('images: blur in the browser, the whole photo, and back', ['UPLOAD-8', 'UPLOAD-9', 'UPLOAD-11', 'UPLOAD-12'], async (t) => {
    const { a } = await closeChat(t, 'Ori', 'Oki');
    await pickSharePhoto(a.page, photoFile(45));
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
    await until(async () => (await lineCount(a.page)) > before, 'the photo reached the chat');
  }, { timeout: 90000 }),

  test('images: blur fails closed, and GIFs cannot be blurred', ['UPLOAD-8', 'UPLOAD-10', 'UPLOAD-14'], async (t) => {
    const { a } = await closeChat(t, 'Pim', 'Pom');
    // No detector in the browser, so blur falls back to the server's face
    // service, which the suite does not run: blur must fail closed.
    await a.page.route('**/vendor/mediapipe/**', (route) => route.abort());
    a.expectHttpError('/blur');
    a.expectHttpError('/vendor/mediapipe');
    await pickSharePhoto(a.page, photoFile(44));
    await seen(a.page, sheet);
    const blur = a.page.locator(`${sheet} .switch-row`, { hasText: 'Blur faces' }).locator('input');
    await blur.check();
    await seen(a.page, `${sheet} .send-status`, { text: 'can\'t blur photos right now' });
    assert(!(await blur.isChecked()), 'the blur switch stayed on after blur failed');
    assert(await a.page.locator(`${sheet} button`, { hasText: 'Send photo' }).isEnabled(), 'Send stayed disabled after blur failed');
    await a.page.locator(`${sheet} button`, { hasText: 'Cancel' }).click();
    t.step('a GIF');
    await pickSharePhoto(a.page, animatedGif());
    await seen(a.page, sheet, { text: 'GIFs can\'t be blurred' });
    assert(await a.page.locator(`${sheet} .switch-row`, { hasText: 'Blur faces' }).locator('input').isDisabled(), 'GIF blur switch is enabled');
  }),

  test('images: a view-once photo opens once, then never again', [
    'UPLOAD-13', 'ONCE-1', 'ONCE-3', 'ONCE-4', 'ONCE-5', 'ONCE-6', 'ONCE-7', 'ONCE-8', 'ONCE-9',
  ], async (t) => {
    const { a, b } = await closeChat(t, 'Sol', 'Tam');
    // sendOnce posts a view-once photo and returns the selector of its bubble.
    const sendOnce = async (seed) => {
      const count = await a.page.locator('.bubbles .msg.mine .once-bubble').count();
      await sendPhoto(a.page, photoFile(seed));
      await until(async () => (await a.page.locator('.bubbles .msg.mine .once-bubble').count()) > count, 'my view-once bubble');
      const id = await a.page.locator('.bubbles .msg.mine .once-bubble').last().getAttribute('data-once');
      return `.bubbles .once-bubble[data-once="${id}"]`;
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
    await seen(b.page, `${viewer} canvas.viewer-photo`);
    await b.page.locator(`${viewer} .viewer-foot button`, { hasText: 'Close' }).click();
    await unseen(b.page, viewer);
    await seen(b.page, `${first}[data-state="spent"]`, { text: 'Opened' });
    await seen(a.page, `${first}[data-state="opened"]`, { text: 'Opened' });
    t.step('a reload keeps it spent');
    await b.page.reload();
    await openChatFromList(b.page, a.user.id);
    await seen(b.page, `${first}[data-state="spent"][disabled]`);
    t.step('the server refuses a second open, even with the device forgetting');
    await b.page.evaluate(() => { for (const k of Object.keys(localStorage)) if (k.startsWith('drift.spent.')) localStorage.removeItem(k); });
    await b.page.reload();
    await openChatFromList(b.page, a.user.id);
    await (await seen(b.page, `${first}[data-state="sealed"]`)).click();
    await toastSeen(b.page, 'already opened. View-once photos and play-once voice notes open one time');
    await seen(b.page, `${first}[data-state="spent"]`);
    t.step('a screenshot shortcut spends it');
    await clearToasts(b.page);
    const second = await sendOnce(52);
    await (await seen(b.page, `${second}[data-state="sealed"]`)).click();
    await seen(b.page, `${viewer} canvas.viewer-photo`);
    await pressScreenshotKeys(b.page);
    await unseen(b.page, viewer);
    await seen(b.page, `${second}[data-state="spent"]`);
    t.step('a tap opens it, no holding, and it closes itself after ten seconds');
    const third = await sendOnce(53);
    await (await seen(b.page, `${third}[data-state="sealed"]`)).click();
    await seen(b.page, `${viewer} canvas.viewer-photo`);
    assert(!(await b.page.locator(`${viewer} .viewer-stage`).count()), 'a view-once photo asked to be held');
    await seen(b.page, `${viewer} .viewer-count`, { text: '9' });
    await unseen(b.page, viewer, { timeout: 14000 });
    await seen(b.page, `${third}[data-state="spent"]`);
  }, { timeout: 90000 }),
];
