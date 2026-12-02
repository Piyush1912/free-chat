// Rooms admins open and close. Opening, renaming and closing need an admin,
// and there is no staff account to test with, so these run against the
// fake desk (lib/fake-desk.mjs). It answers /admin/rooms and, like the hub,
// pushes the new room list to the page; the page itself is the real one.
// internal/chat/rooms_test.go walks the same life against the real hub.

import { assert, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import { installFakeDesk } from '../lib/fake-desk.mjs';
import { test } from '../lib/suite.mjs';

const fake = (ids) => ids.map((id) => `${id} (fake server)`);
const main = '.desk main';
const picker = '#room-head select.room-pick';
const MAIN = { id: 1, slug: 'the-room', name: 'The Room', people: 3 };

async function admin(t, label, { role = 'admin', rooms, path = '/#desk', before } = {}) {
  const p = await t.person({ label, kind: 'visitor' });
  const d = await installFakeDesk(p, role, { rooms });
  if (before) await p.ctx.addInitScript(before);
  await p.page.goto(path);
  return { p, d };
}

const roomRow = (page, name) => page.locator(`${main} #desk-rooms > *`, { hasText: name }).first();
const sent = (page) => page.evaluate(() => window.__desk.sent.filter((f) => f.type === 'join' || f.type === 'leave'));
const feedSays = (page, text) => seen(page, '#feed .line', { text });

export default [
  test('rooms: an admin opens, renames and closes a room from the desk', fake([
    'DESK-25', 'DESK-26', 'DESK-27', 'DESK-28', 'DESK-29', 'DESK-30', 'ROOM-1', 'ROOM-2', 'ROOM-8',
  ]), async (t) => {
    t.step('one room: the title reads as before');
    const { p } = await admin(t, 'Ada', { path: '/' });
    await seen(p.page, '#room-head', { text: 'The Room' });
    assert(!(await p.page.locator(picker).count()), 'a picker showed with only one room');

    p.expectHttpError('/admin/rooms');
    t.step('open a room');
    await p.page.goto('/#desk');
    await p.page.locator('.desk nav button', { hasText: 'Rooms' }).click();
    await seen(p.page, `${main} #desk-rooms`, { text: '3 people in it now' });
    assert(!(await roomRow(p.page, 'The Room').locator('button', { hasText: 'Close' }).count()), 'the main room offers Close');
    const name = p.page.locator(`${main} .room-form input[name="room-name"]`);
    await name.fill('Night owls');
    await p.page.locator(`${main} .room-form button`, { hasText: 'Open room' }).click();
    await toastSeen(p.page, 'Night owls is open.');
    await seen(p.page, `${main} #desk-rooms`, { text: 'Night owls' });

    t.step('a taken or bad name: the server says why in the form');
    await p.page.locator(`${main} .room-form input[name="room-name"]`).fill('night OWLS');
    await p.page.locator(`${main} .room-form button`, { hasText: 'Open room' }).click();
    await seen(p.page, `${main} .room-form .error-text`, { text: 'A room with that name is already open.' });
    await p.page.locator(`${main} .room-form input[name="room-name"]`).fill('<script>');
    await p.page.locator(`${main} .room-form button`, { hasText: 'Open room' }).click();
    await seen(p.page, `${main} .room-form .error-text`, { text: 'A room name is 2 to 32' });

    t.step('rename: a refused name keeps the sheet open');
    await roomRow(p.page, 'Night owls').locator('button', { hasText: 'Rename' }).click();
    const field = p.page.locator('dialog[open] input[name="room-name"]');
    await field.fill('The Room');
    await p.page.locator('dialog[open] button', { hasText: 'Rename' }).click();
    await seen(p.page, 'dialog[open] .error-text', { text: 'A room with that name is already open.' });
    await field.fill('Early birds');
    await p.page.locator('dialog[open] button', { hasText: 'Rename' }).click();
    await toastSeen(p.page, 'Renamed to Early birds.');
    await unseen(p.page, 'dialog[open]');
    await seen(p.page, `${main} #desk-rooms`, { text: 'Early birds' });

    t.step('the room list reached the room screen too');
    await p.page.locator('.topbar button', { hasText: 'Back to chat' }).click();
    await seen(p.page, picker);
    assert((await p.page.locator(`${picker} option`).allTextContents()).join('|') === 'The Room|Early birds', 'picker lists both rooms');

    t.step('close it, after a confirm');
    await p.page.goto('/#desk');
    await p.page.locator('.desk nav button', { hasText: 'Rooms' }).click();
    await roomRow(p.page, 'Early birds').locator('button', { hasText: 'Close' }).click();
    await seen(p.page, 'dialog[open]', { text: 'Close Early birds?' });
    await seen(p.page, 'dialog[open]', { text: 'Nobody is in it now.' });
    await p.page.locator('dialog[open] button.danger', { hasText: 'Close room' }).click();
    await toastSeen(p.page, 'Early birds is closed.');
    await until(async () => !(await roomRow(p.page, 'Early birds').count()), 'the closed room left the list');
    await p.page.locator('.topbar button', { hasText: 'Back to chat' }).click();
    await seen(p.page, '#room-head', { text: 'The Room' });
    assert(!(await p.page.locator(picker).count()), 'the picker stayed with one room left');

    t.step('a moderator has no Rooms page');
    const { p: mod } = await admin(t, 'Mo', { role: 'moderator' });
    await seen(mod.page, '.overview .tiles');
    assert(!(await mod.page.locator('.desk nav button', { hasText: 'Rooms' }).count()), 'a moderator sees the Rooms tab');
  }),

  test('rooms: pick a room, keep it across a reload, move out when it closes', fake([
    'ROOM-3', 'ROOM-4', 'ROOM-5', 'ROOM-6', 'ROOM-7',
  ]), async (t) => {
    const rooms = [MAIN, { id: 2, slug: 'cricket', name: 'Cricket', people: 0 }];
    const { p } = await admin(t, 'Bea', { rooms, path: '/' });
    await feedSays(p.page, 'hello from room 1');

    t.step('pick another room: leave the old, join the new, its own lines');
    await p.page.locator(picker).selectOption({ label: 'Cricket' });
    await feedSays(p.page, 'hello from room 2');
    await until(async () => !(await p.page.locator('#feed .line', { hasText: 'hello from room 1' }).count()), 'the old room\'s lines stayed');
    const moves = (await sent(p.page)).map((f) => `${f.type} ${f.room_id}`).join(', ');
    assert(moves === 'join 1, leave 1, join 2', `sent ${moves}`);
    await p.page.fill('#room-input', 'is anyone watching');
    await p.page.press('#room-input', 'Enter');
    await until(() => p.page.evaluate(() => window.__desk.sent.some((f) => f.type === 'chat' && f.room_id === 2)), 'the line went to the picked room');

    t.step('a reload comes back to the same room');
    await p.page.reload();
    await feedSays(p.page, 'hello from room 2');
    assert(await p.page.locator(picker).inputValue() === '2', 'the picker shows the room after a reload');

    t.step('a rename shows at once');
    await p.page.evaluate((f) => window.__desk.deliver(JSON.stringify(f)), { type: 'rooms', rooms: [{ id: 1, name: 'The Room' }, { id: 2, name: 'Test match' }] });
    await until(async () => (await p.page.locator(`${picker} option[value="2"]`).textContent()) === 'Test match', 'the new name in the picker');
    assert(await p.page.locator(picker).inputValue() === '2', 'a rename moved the person');

    t.step('the room closes: back in the main room, told why');
    await p.page.evaluate((f) => window.__desk.deliver(JSON.stringify(f)), { type: 'rooms', rooms: [{ id: 1, name: 'The Room' }] });
    await toastSeen(p.page, 'Test match closed. You are back in The Room.');
    await feedSays(p.page, 'hello from room 1');
    await seen(p.page, '#room-head', { text: 'The Room' });
    const last = (await sent(p.page)).at(-1);
    assert(last.type === 'join' && last.room_id === 1, `last move ${JSON.stringify(last)}; a closed room needs no leave`);

    t.step('a saved room that closed while away: the main room');
    const { p: back } = await admin(t, 'Cy', { path: '/', before: () => { try { localStorage.setItem('drift.room', '42'); } catch { /* no storage */ } } });
    await feedSays(back.page, 'hello from room 1');
    const joins = (await sent(back.page)).map((f) => `${f.type} ${f.room_id}`).join(', ');
    assert(joins === 'join 1', `sent ${joins}`);
  }),
];
