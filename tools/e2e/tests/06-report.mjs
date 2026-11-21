// Reports: a room message, a person, a private message and a photo. The
// user once saw "internal server error" here, so every answer the server
// can give is walked: sent, failed, offline, already reported, too many,
// not visible, and three reports hiding a line for everyone.

import { assert, clearToasts, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import {
  cardOf, deliverFrame, dialogOpen, getCloser, givePhoto, lineId, openDoor, said, sayInRoom, sendRaw, showSide, uploadAs, writeInChat,
} from '../lib/drift.mjs';
import { photoFile } from '../lib/images.mjs';
import { test } from '../lib/suite.mjs';

const sheet = 'dialog[open] form.dlg';
const sheetError = `${sheet} .error-text`;
const sendButton = (page) => page.locator(`${sheet} button[type=submit]`, { hasText: 'Send report' });

// openLineReport presses the flag on a room line.
async function openLineReport(page, id) {
  const line = page.locator(`#feed .line[data-id="${id}"]`);
  await line.hover();
  await line.locator('.acts button[aria-label="Report"]').click();
  await dialogOpen(page, 'What is wrong?');
}

const pickReason = (page, label) => page.locator(`${sheet} .chip`, { hasText: label }).click();

// reportSent sends the open report sheet with a reason and returns what the
// page asked the server to report.
async function reportSent(page) {
  await pickReason(page, 'Nudity');
  const [req] = await Promise.all([
    page.waitForRequest((r) => r.method() === 'POST' && new URL(r.url()).pathname === '/reports'),
    sendButton(page).click(),
  ]);
  await toastSeen(page, 'Thanks. A moderator will look at it.');
  return req.postDataJSON();
}

// reportsSent counts the POST /reports requests a page makes.
function countReports(page) {
  const count = { n: 0 };
  page.on('request', (r) => { if (r.method() === 'POST' && new URL(r.url()).pathname === '/reports') count.n++; });
  return count;
}

export default [
  test('report: a room message; a server fault and no network say so plainly, then it goes through', [
    'REPORT-1', 'REPORT-2', 'REPORT-3', 'REPORT-4', 'REPORT-5', 'REPORT-6', 'REPORT-7', 'REPORT-11', 'REPORT-12',
  ], async (t) => {
    const a = await t.person({ label: 'Uma' });
    const b = await t.person({ label: 'Vic' });
    b.expectHttpError('/reports');
    await sayInRoom(a.page, said('a line worth reporting'));
    await seen(b.page, '#feed .line .text', { text: said('a line worth reporting') });
    const id = await lineId(b.page, said('a line worth reporting'));
    const sent = countReports(b.page);
    t.step('Close sends nothing');
    await openLineReport(b.page, id);
    await b.page.keyboard.press('Escape');
    await unseen(b.page, 'dialog[open]');
    assert(sent.n === 0, 'closing the sheet sent a report');
    t.step('no reason yet');
    await openLineReport(b.page, id);
    await sendButton(b.page).click();
    await seen(b.page, sheetError, { text: 'Pick a reason.' });
    assert(sent.n === 0, 'a report went out without a reason');
    await pickReason(b.page, 'Spam');
    await b.page.fill(`${sheet} textarea`, 'posts the same link');
    t.step('the server fails: a plain message, answers kept');
    await b.page.route('**/reports', (route) => route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"internal server error"}' }));
    await sendButton(b.page).click();
    await seen(b.page, sheetError, { text: 'Your report was not sent. Something went wrong on our side. Please try again in a moment. Your answers are still here.' });
    assert(!(await b.page.locator(sheetError).innerText()).includes('internal server error'), 'the raw server words reached the page');
    await seen(b.page, `${sheet} .chip[aria-pressed="true"]`, { text: 'Spam' });
    assert(await b.page.inputValue(`${sheet} textarea`) === 'posts the same link', 'the note was lost');
    t.step('no network');
    await b.page.unroute('**/reports');
    await b.page.route('**/reports', (route) => route.abort('internetdisconnected'));
    await sendButton(b.page).click();
    await seen(b.page, sheetError, { text: 'Could not reach Drift. Check your internet connection and try again.' });
    t.step('sending again goes through; the button is disabled while it goes');
    await b.page.unroute('**/reports');
    await b.page.route('**/reports', async (route) => { await new Promise((r) => setTimeout(r, 800)); await route.continue(); });
    await sendButton(b.page).click();
    assert(await sendButton(b.page).isDisabled(), 'Send report stayed enabled while sending');
    await unseen(b.page, 'dialog[open]');
    await toastSeen(b.page, 'Thanks. A moderator will look at it.');
  }),

  test('report: already reported, too many, and a message they cannot see', ['REPORT-8', 'REPORT-9', 'REPORT-10'], async (t) => {
    const a = await t.person({ label: 'Wes' });
    const b = await t.person({ label: 'Xia' });
    const c = await t.person({ label: 'Yan' });
    b.expectHttpError('/reports');
    c.expectHttpError('/reports');
    await sayInRoom(a.page, said('report me twice'));
    await seen(b.page, '#feed .line .text', { text: said('report me twice') });
    const id = await lineId(b.page, said('report me twice'));
    const report = async (page) => {
      await openLineReport(page, id);
      await pickReason(page, 'Harassment');
      await sendButton(page).click();
    };
    await report(b.page);
    await toastSeen(b.page, 'Thanks. A moderator will look at it.');
    t.step('the same line again');
    await report(b.page);
    await seen(b.page, sheetError, { text: 'You already reported this.' });
    await b.page.keyboard.press('Escape');
    t.step('ten reports in ten minutes, then the limit');
    for (let i = 0; i < 8; i++) await b.api('POST', '/reports', { target_type: 'message', target_id: Number(id), reason: 'spam' });
    await report(b.page);
    await seen(b.page, sheetError, { text: 'Too many reports, try again later.' });
    await b.page.keyboard.press('Escape');
    t.step('a private message between two others');
    await openDoor(a, b, a.user, b.user);
    await writeInChat(a.page, 'a private word');
    const dm = await seen(b.page, '.bubbles .msg', { text: 'a private word' });
    const dmId = await dm.getAttribute('data-id');
    await sayInRoom(a.page, said('c can see this one'));
    await seen(c.page, '#feed .line .text', { text: said('c can see this one') });
    const roomId = await lineId(c.page, said('c can see this one'));
    // C's sheet asks for a line C can see; the request names the private one.
    await c.page.route('**/reports', (route) => route.continue({ postData: route.request().postData().replace(`"target_id":${roomId}`, `"target_id":${dmId}`) }));
    await openLineReport(c.page, roomId);
    await pickReason(c.page, 'Spam');
    await sendButton(c.page).click();
    await seen(c.page, sheetError, { text: 'Message not found.' });
  }),

  test('report: a person, and a private message from inside the chat', ['PERSON-3', 'REPORT-1', 'REPORT-5'], async (t) => {
    const a = await t.person({ label: 'Zed' });
    const b = await t.person({ label: 'Abe' });
    await cardOf(b.page, a.user.id);
    await b.page.click(`[data-key="card-${a.user.id}"]`);
    await b.page.locator('dialog[open] button', { hasText: 'Report' }).click();
    await dialogOpen(b.page, 'What is wrong?');
    await pickReason(b.page, 'Scam');
    await sendButton(b.page).click();
    await toastSeen(b.page, 'Thanks. A moderator will look at it.');
    await clearToasts(b.page);
    await openDoor(a, b, a.user, b.user);
    await writeInChat(a.page, 'report this private line');
    const msg = await seen(b.page, '.bubbles .msg', { text: 'report this private line' });
    await msg.hover();
    await msg.locator('.msg-act[aria-label="Report"]').click();
    await pickReason(b.page, 'Harassment');
    await sendButton(b.page).click();
    await toastSeen(b.page, 'Thanks. A moderator will look at it.');
  }),

  test('report: a room photo and a profile photo seen after getting closer are reported as photos', [
    'REPORT-16', 'REPORT-17', 'PERSON-10',
  ], async (t) => {
    const a = await t.person({ label: 'Ida', kind: 'member' });
    const b = await t.person({ label: 'Jon', kind: 'member' });
    t.step('a room photo, from the viewer');
    const up = await uploadAs(t.base, a, photoFile(61));
    await sendRaw(a.page, { type: 'chat', room_id: 1, media_id: up.id });
    await seen(a.page, '#feed .line.mine .shot-btn');
    const shot = `#feed .line[data-id="${await a.page.locator('#feed .line.mine').last().getAttribute('data-id')}"] .shot-btn`;
    await (await seen(b.page, `${shot}.veiled`)).click();
    await (await seen(b.page, `${shot}:not(.veiled)`)).click();
    await b.page.locator('dialog.lightbox[open] .viewer-foot button', { hasText: 'Report photo' }).click();
    await dialogOpen(b.page, 'What is wrong?');
    const room = await reportSent(b.page);
    assert(room.target_type === 'media' && room.target_id === up.id, `the room photo was reported as ${JSON.stringify(room)}`);
    t.step('no Report photo before getting closer');
    const photoId = await givePhoto(t.base, b, 62);
    await cardOf(a.page, b.user.id);
    await a.page.click(`[data-key="card-${b.user.id}"]`);
    await dialogOpen(a.page);
    assert(!(await a.page.locator(`[data-key="report-photo-${b.user.id}"]`).count()), 'Report photo showed before the photo did');
    await a.page.keyboard.press('Escape');
    await unseen(a.page, 'dialog[open]');
    t.step('their profile photo, from their sheet');
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    await showSide(a.page, 'Here now');
    await a.page.click(`[data-key="card-${b.user.id}"]`);
    await a.page.click(`[data-key="report-photo-${b.user.id}"]`);
    await dialogOpen(a.page, 'What is wrong?');
    const profile = await reportSent(a.page);
    assert(profile.target_type === 'media' && profile.target_id === photoId, `the profile photo was reported as ${JSON.stringify(profile)}`);
  }),

  test('report: three reports from fresh guests do not hide a line', ['REPORT-15'], async (t) => {
    const author = await t.person({ label: 'Gia' });
    const guests = [await t.bot('hux'), await t.bot('ivy'), await t.bot('jem')];
    await sayInRoom(author.page, said('three new guests report this'));
    const id = Number(await lineId(author.page, said('three new guests report this')));
    for (const g of guests) {
      const res = await fetch(`${t.base}/reports`, {
        method: 'POST', headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${g.token}` },
        body: JSON.stringify({ target_type: 'message', target_id: id, reason: 'spam' }),
      });
      assert(res.status === 204, `a guest report got ${res.status}`);
    }
    await never(async () => !(await author.page.locator(`#feed .line[data-id="${id}"]`).count()), 'three fresh guests hid the line', 2000);
  }),

  test('report: three reports from members hide a line for everyone', ['REPORT-13', 'FEED-7'], async (t) => {
    const author = await t.person({ label: 'Bea' });
    const reporters = [];
    for (const label of ['Cas', 'Dee', 'Eon']) reporters.push(await t.person({ label, kind: 'member' }));
    await sayInRoom(author.page, said('three people will report this'));
    for (const r of reporters) await seen(r.page, '#feed .line .text', { text: said('three people will report this') });
    const id = await lineId(author.page, said('three people will report this'));
    for (const r of reporters.slice(0, 2)) await r.api('POST', '/reports', { target_type: 'message', target_id: Number(id), reason: 'spam' });
    await never(() => author.page.locator(`#feed .line[data-id="${id}"]`).count().then((n) => n === 0), 'the line went after two reports', 1000);
    const last = reporters[2];
    await openLineReport(last.page, id);
    await pickReason(last.page, 'Spam');
    await sendButton(last.page).click();
    await toastSeen(last.page, 'Thanks. A moderator will look at it.');
    for (const p of [author, ...reporters]) await until(async () => !(await p.page.locator(`#feed .line[data-id="${id}"]`).count()), `the line to go for ${p.label}`);
  }),

  test('report: staff acted on it', ['REPORT-14 (fake frame)'], async (t) => {
    const a = await t.person({ label: 'Fox' });
    await deliverFrame(a.page, { type: 'notice', code: 'report_actioned', text: 'A moderator acted on your report. Thank you for flagging it.' });
    await toastSeen(a.page, 'A moderator acted on your report. Thank you.');
  }),
];
