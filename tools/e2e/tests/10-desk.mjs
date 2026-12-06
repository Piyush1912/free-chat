// The control panel. There is no staff account to test with, so these run
// against canned /admin/* answers (lib/fake-desk.mjs); the page itself is
// the real one, served by the real server.

import { assert, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import { deskMain, installFakeDesk, onFakeDesk } from '../lib/fake-desk.mjs';
import { leaveDrift, openMe } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const deskTab = (page, label) => page.locator('.desk nav button', { hasText: label }).click();

async function staff(t, label, role = 'admin', path = '/#desk') {
  const p = await t.person({ label, kind: 'visitor' });
  const d = await installFakeDesk(p, role);
  await p.page.goto(path);
  return { p, d };
}

const row = (page, text) => page.locator(`${deskMain} .table > *`, { hasText: text }).first();

export default [
  test('desk: in and out, and only for staff', onFakeDesk([
    'SCREEN-3', 'SCREEN-10', 'SCREEN-12', 'SCREEN-13', 'DESK-1', 'DESK-2', 'DESK-3', 'DESK-4', 'DESK-20', 'PERSON-8',
  ]), async (t) => {
    const { p } = await staff(t, 'Uli', 'moderator', '/');
    await seen(p.page, '.tonight-head');
    t.step('a card offers staff actions');
    await p.page.click('[data-key="card-10"]');
    await p.page.locator('dialog[open] .mod-box button', { hasText: 'Kick' }).click();
    await toastSeen(p.page, 'maya was removed from the chat.');
    await openMe(p.page, 'Control panel');
    await seen(p.page, '.overview .tiles');
    assert(!(await p.page.locator('.desk nav button', { hasText: 'Staff' }).count()), 'a moderator sees the Staff tab');
    await p.page.locator('.topbar button', { hasText: 'Back to chat' }).click();
    await seen(p.page, '.tonight-head');
    await p.page.goto('/#desk');
    await seen(p.page, '.overview .tiles');
    await leaveDrift(p.page);
    await seen(p.page, 'form.make-card .error-text', { text: 'You left the room.' });
    t.step('not staff: #desk shows the room');
    const { p: user } = await staff(t, 'Val', 'user');
    await seen(user.page, '.tonight-head');
    assert(!(await user.page.locator('.desk').count()), 'a non-staff user got the desk');
  }),

  test('desk: pages load, come up empty, fail and try again', onFakeDesk([
    'DESK-5', 'DESK-6', 'DESK-7', 'DESK-8',
  ]), async (t) => {
    const { p, d } = await staff(t, 'Wim');
    p.expectHttpError('/admin/');
    await seen(p.page, '.overview .tiles');
    t.step('empty pages say why');
    d.fail = { '/admin/reports': 'empty', '/admin/words': 'empty', '/admin/audit': 'empty' };
    await deskTab(p.page, 'Reports');
    await seen(p.page, deskMain, { text: 'Nothing waiting. Quiet night.' });
    await deskTab(p.page, 'Banned words');
    await seen(p.page, deskMain, { text: 'No banned words yet. Add one above.' });
    await deskTab(p.page, 'Audit log');
    await seen(p.page, deskMain, { text: 'Nothing has been done yet.' });
    t.step('a failed page says why and offers Try again');
    d.fail = { '/admin/reports': 500 };
    await deskTab(p.page, 'Reports');
    await seen(p.page, `${deskMain} .error-state`, { text: 'Could not load reports.' });
    d.fail = {};
    await p.page.locator(`${deskMain} .error-state button`, { hasText: 'Try again' }).click();
    await seen(p.page, `${deskMain} .report`);
    t.step('the overview keeps its numbers when a refresh fails');
    await deskTab(p.page, 'Overview');
    await seen(p.page, '.overview .tiles');
    d.fail = { '/admin/overview': 500 };
    await seen(p.page, '.desk-head', { text: 'Could not refresh. Showing numbers from', timeout: 20000 });
    await seen(p.page, '.overview .tiles');
  }, { timeout: 60000 }),

  test('desk: act on reports, with a confirm before a ban', onFakeDesk([
    'DESK-9', 'DESK-10', 'DESK-11', 'DESK-12', 'DESK-13', 'DESK-14', 'DESK-47',
  ]), async (t) => {
    const { p, d } = await staff(t, 'Xan');
    p.expectHttpError('/admin/');
    await deskTab(p.page, 'Reports');
    const report = (text) => p.page.locator(`${deskMain} .report`, { hasText: text });
    await seen(p.page, `${deskMain} .report`, { text: 'buy now' });
    t.step('the most urgent first: harassment (25 min) above an older spam report (50 min)');
    await seen(p.page, `${deskMain} .report:first-of-type .reason`, { text: 'Harassment' });
    const waited = await report('buy now').locator('.top').textContent();
    assert(/Waiting [0-9]+ min/.test(waited) && !waited.includes('over the'), `waiting label: ${waited}`);
    t.step('a ban asks first; Cancel sends nothing');
    await report('kit').locator('button', { hasText: 'Ban 24h' }).first().click();
    await seen(p.page, 'dialog[open]', { text: 'Ban kit for 24 hours?' });
    const before = d.requests.length;
    await p.page.locator('dialog[open] button', { hasText: 'Cancel' }).click();
    await unseen(p.page, 'dialog[open]');
    assert(d.requests.length === before, 'Cancel still sent the ban');
    t.step('a failed action keeps the page');
    d.fail = { '/admin/users/12/mute': 500 };
    await report('kit').locator('button', { hasText: 'Mute 30 min' }).click();
    await toastSeen(p.page, 'Something went wrong on our side');
    await seen(p.page, `${deskMain} .report`, { text: 'kit' });
    d.fail = {};
    t.step('the ban goes through after the confirm');
    await report('kit').locator('button', { hasText: 'Ban 24h' }).first().click();
    await p.page.locator('dialog[open] button.danger', { hasText: 'Ban kit' }).click();
    await toastSeen(p.page, 'kit is banned for 24 hours.');
    await until(async () => !(await report('kit').count()), 'the report on kit to go');
    t.step('remove a message, dismiss a report');
    d.reports.push({ ...d.reports[0], id: 2, target_id: 78, evidence: { message: { id: 78, room_id: 1, sender_id: 11, sender_name: 'rahul', body: 'dismiss me' } } });
    await report('buy now').locator('button', { hasText: 'Remove message' }).click();
    await toastSeen(p.page, 'Message removed.');
    await report('dismiss me').locator('button', { hasText: 'Dismiss report' }).click();
    await toastSeen(p.page, 'Report dismissed.');
    await seen(p.page, deskMain, { text: 'Nothing waiting. Quiet night.' });
  }),

  test('desk: people, banned words, staff and the audit log', onFakeDesk([
    'DESK-15', 'DESK-16', 'DESK-17', 'DESK-18', 'DESK-19', 'DESK-21', 'DESK-22', 'DESK-23', 'DESK-24', 'DESK-31', 'DESK-33',
  ]), async (t) => {
    const { p } = await staff(t, 'Yul');
    p.expectHttpError('/admin/words');
    await deskTab(p.page, 'People online');
    await seen(p.page, `${deskMain} .table`, { text: 'rahul' });
    t.step('possible ban evasion: listed above, marked on the row, strength said');
    await seen(p.page, `${deskMain} .evasion`, { text: 'Possible ban evasion (2)' });
    await seen(p.page, `${deskMain} .evasion li`, { text: 'lookalike · Similar device to banned troll' });
    await seen(row(p.page, 'kit'), '.evasion-tag', { text: 'Same browser as banned troll' });
    assert(!(await row(p.page, 'maya').locator('.evasion-tag').count()), 'maya is marked');
    t.step('karma: score and band on each row, why in the title');
    await seen(row(p.page, 'kit'), '.karma-tag.low', { text: 'Karma -35 · low' });
    await seen(row(p.page, 'rahul'), '.karma-tag.trusted', { text: 'Karma 60 · trusted' });
    const why = await row(p.page, 'kit').locator('.karma-tag').getAttribute('title');
    assert(why.startsWith('-30 muted for spam (2)'), `karma reasons: ${why}`);
    await p.page.fill(`${deskMain} input[type=search]`, 'nobody-like-this');
    await seen(p.page, deskMain, { text: 'Nobody online has a name with "nobody-like-this" in it.' });
    await p.page.fill(`${deskMain} input[type=search]`, '');
    t.step('mute and unmute');
    await row(p.page, 'maya').locator('button', { hasText: 'Mute 30 min' }).click();
    await toastSeen(p.page, 'maya is muted for 30 minutes.');
    await seen(p.page, `${deskMain} .table > *`, { text: 'Muted until' });
    await row(p.page, 'maya').locator('button', { hasText: 'Unmute' }).click();
    await toastSeen(p.page, 'maya can write again.');
    await seen(p.page, `${deskMain} .table > *:has-text("maya") button`, { text: 'Mute 30 min' });
    await row(p.page, 'rahul').locator('button', { hasText: 'Kick' }).click();
    await toastSeen(p.page, 'rahul was removed from the chat.');
    await until(async () => !(await row(p.page, 'rahul').count()), 'rahul to leave the list');
    t.step('banned words');
    await deskTab(p.page, 'Banned words');
    await seen(p.page, `${deskMain} .table`, { text: 'badword' });
    await p.page.locator(`${deskMain} .word-form button`, { hasText: 'Add word' }).click();
    await seen(p.page, `${deskMain} .error-text`, { text: 'Type a word or phrase first.' });
    await p.page.fill(`${deskMain} .word-form input`, 'two words');
    await p.page.locator(`${deskMain} .word-form button`, { hasText: 'Add word' }).click();
    await seen(p.page, `${deskMain} .error-text`, { text: 'A phrase can only be blocked.' });
    await p.page.fill(`${deskMain} .word-form input`, 'badword');
    await p.page.locator(`${deskMain} .word-form button`, { hasText: 'Add word' }).click();
    await seen(p.page, `${deskMain} .error-text`, { text: 'That word is already on the list.' });
    await p.page.fill(`${deskMain} .word-form input`, 'newword');
    await p.page.locator(`${deskMain} .word-form button`, { hasText: 'Add word' }).click();
    await toastSeen(p.page, '"newword" added.');
    await seen(p.page, `${deskMain} .table`, { text: 'newword' });
    await p.page.locator(`${deskMain} button[aria-label='Remove "newword"']`).click();
    await toastSeen(p.page, '"newword" removed.');
    await never(() => row(p.page, 'newword').count(), 'the removed word stayed', 800);
    t.step('staff');
    await deskTab(p.page, 'Staff');
    await row(p.page, 'mod_dana').locator('button', { hasText: 'Make admin' }).click();
    await p.page.locator('dialog[open] button.danger', { hasText: 'Make admin' }).click();
    await toastSeen(p.page, 'mod_dana is now an admin.');
    t.step('audit: unban');
    await deskTab(p.page, 'Audit log');
    await row(p.page, 'troll').locator('button', { hasText: 'Unban' }).click();
    await toastSeen(p.page, 'troll is no longer banned.');
  }),

  test('desk: a second tab takes over from the desk', onFakeDesk(['SESSION-8', 'SCREEN-16', 'SCREEN-17']), async (t) => {
    const { p } = await staff(t, 'Zoe');
    await seen(p.page, '.overview .tiles');
    const tab2 = await p.newTab();
    await tab2.goto('/');
    await seen(tab2, '.tonight-head');
    await seen(p.page, '.enter-main .hero p', { text: 'Drift is open in another tab.' });
    await p.page.locator('button', { hasText: 'Use here' }).click();
    await seen(p.page, '.overview .tiles');
  }),
];
