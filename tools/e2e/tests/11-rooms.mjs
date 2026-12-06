// Rooms admins open and close, which room the Lounge shows, and the Rooms
// sheet behind the Lounge's title, where people switch, join and leave. Opening, renaming and closing need an admin,
// and there is no staff account to test with, so these run against the
// fake desk (lib/fake-desk.mjs). It answers /admin/rooms and, like the hub,
// pushes the new room list to the page; the page itself is the real one.
// internal/chat/rooms_test.go walks the same life against the real hub.

import { assert, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import { deskMain, installFakeDesk, onFakeDesk } from '../lib/fake-desk.mjs';
import { dropSocket, helloCount, showSide, waitLive } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const MAIN = { id: 1, slug: 'the-room', name: 'The Room', people: 3 };

async function admin(t, label, { role = 'admin', rooms, own, path = '/#desk', before } = {}) {
  const p = await t.person({ label, kind: 'visitor' });
  const d = await installFakeDesk(p, role, { rooms, own });
  if (before) await p.ctx.addInitScript(before);
  await p.page.goto(path);
  if (path === '/') await showSide(p.page, 'Lounge');
  return { p, d };
}

const roomRow = (page, name) => page.locator(`${deskMain} #desk-rooms > *`, { hasText: name }).first();
const sent = (page) => page.evaluate(() => window.__desk.sent.filter((f) => f.type === 'join' || f.type === 'leave'));
const feedSays = (page, text) => seen(page, '#feed .line', { text });

export default [
  test('rooms: an admin opens, renames and closes a room from the desk', onFakeDesk([
    'DESK-25', 'DESK-26', 'DESK-27', 'DESK-28', 'DESK-29', 'DESK-30', 'ROOM-1',
  ]), async (t) => {
    t.step('the Lounge is the main room');
    const { p } = await admin(t, 'Ada', { path: '/' });
    await seen(p.page, '#room-head', { text: 'Lounge' });

    p.expectHttpError('/admin/rooms');
    t.step('open a room');
    await p.page.goto('/#desk');
    await p.page.locator('.desk nav button', { hasText: 'Rooms' }).click();
    await seen(p.page, `${deskMain} #desk-rooms`, { text: '3 people in it now' });
    assert(!(await roomRow(p.page, 'The Room').locator('button', { hasText: 'Close' }).count()), 'the main room offers Close');
    const name = p.page.locator(`${deskMain} .room-form input[name="room-name"]`);
    await name.fill('Night owls');
    await p.page.locator(`${deskMain} .room-form button`, { hasText: 'Open room' }).click();
    await toastSeen(p.page, 'Night owls is open.');
    await seen(p.page, `${deskMain} #desk-rooms`, { text: 'Night owls' });

    t.step('a taken or bad name: the server says why in the form');
    await p.page.locator(`${deskMain} .room-form input[name="room-name"]`).fill('night OWLS');
    await p.page.locator(`${deskMain} .room-form button`, { hasText: 'Open room' }).click();
    await seen(p.page, `${deskMain} .room-form .error-text`, { text: 'A room with that name is already open.' });
    await p.page.locator(`${deskMain} .room-form input[name="room-name"]`).fill('<script>');
    await p.page.locator(`${deskMain} .room-form button`, { hasText: 'Open room' }).click();
    await seen(p.page, `${deskMain} .room-form .error-text`, { text: 'A room name is 2 to 32' });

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
    await seen(p.page, `${deskMain} #desk-rooms`, { text: 'Early birds' });

    t.step('a new room does not move the Lounge, and no picker shows');
    await p.page.locator('.topbar button', { hasText: 'Back to chat' }).click();
    await showSide(p.page, 'Lounge');
    await seen(p.page, '#room-head', { text: 'Lounge' });
    assert(!(await p.page.locator('#room-head select').count()), 'a room picker showed');

    t.step('close it, after a confirm');
    await p.page.goto('/#desk');
    await p.page.locator('.desk nav button', { hasText: 'Rooms' }).click();
    await roomRow(p.page, 'Early birds').locator('button', { hasText: 'Close' }).click();
    await seen(p.page, 'dialog[open]', { text: 'Close Early birds?' });
    await seen(p.page, 'dialog[open]', { text: 'Nobody is in it now.' });
    await p.page.locator('dialog[open] button.danger', { hasText: 'Close room' }).click();
    await toastSeen(p.page, 'Early birds is closed.');
    await until(async () => !(await roomRow(p.page, 'Early birds').count()), 'the closed room left the list');

    t.step('a moderator has no Rooms page');
    const { p: mod } = await admin(t, 'Mo', { role: 'moderator' });
    await seen(mod.page, '.overview .tiles');
    assert(!(await mod.page.locator('.desk nav button', { hasText: 'Rooms' }).count()), 'a moderator sees the Rooms tab');
  }),

  test('rooms: the Lounge shows the room the server names; it closes and you are moved', onFakeDesk([
    'ROOM-5',
  ]), async (t) => {
    const rooms = [MAIN, { id: 2, slug: 'cricket', name: 'Cricket', people: 0 }];
    const { p } = await admin(t, 'Bea', { rooms, own: { first_room: 2 }, path: '/' });
    await feedSays(p.page, 'hello from room 2');
    await seen(p.page, '#room-head', { text: 'Cricket lounge' });
    await p.page.fill('#room-input', 'is anyone watching');
    await p.page.press('#room-input', 'Enter');
    await until(() => p.page.evaluate(() => window.__desk.sent.some((f) => f.type === 'chat' && f.room_id === 2)), 'the line went to that room');
    t.step('the room closes: back in the main room, told why');
    await p.page.evaluate((f) => window.__desk.deliver(JSON.stringify(f)), { type: 'rooms', rooms: [{ id: 1, name: 'The Room' }] });
    await toastSeen(p.page, 'Cricket closed. You are back in The Room.');
    await feedSays(p.page, 'hello from room 1');
    await seen(p.page, '#room-head', { text: 'Lounge' });
    assert(!(await sent(p.page)).some((f) => f.type === 'leave'), 'a room was left; a closed one needs no leave');
  }),

  test('rooms: in the place and tag rooms at once, the city lounge first, others quiet', onFakeDesk([
    'ROOM-10',
  ]), async (t) => {
    const own = { places: [{ id: 7, name: 'Mumbai' }, { id: 8, name: 'India' }], tag_rooms: [{ id: 9, name: '#cricket' }], first_room: 7 };
    const { p } = await admin(t, 'Dev', { own, path: '/' });
    t.step('the city room is shown first, and nothing is joined by hand');
    await feedSays(p.page, 'hello from room 7');
    await seen(p.page, '#room-head', { text: 'Mumbai lounge' });
    assert((await sent(p.page)).length === 0, 'the page joined rooms the server already put it in');
    t.step('a line in another room stays out of the Lounge');
    const line = (room, text) => p.page.evaluate((f) => window.__desk.deliver(JSON.stringify(f)), ['c', 6000 + room, room, 11, 'ravi', text]);
    await line(1, 'over in the main room');
    await never(async () => (await p.page.locator('#feed .line', { hasText: 'over in the main room' }).count()) > 0, 'a line from another room showed in the Lounge');
    t.step('a mention in a room not on screen still reaches them');
    await line(9, 'hey @staffer who is batting?');
    await toastSeen(p.page, 'ravi mentioned you');
  }),
  test('rooms: the Rooms sheet switches, leaves and joins a room', [
    'ROOM-13', 'ROOM-14', 'ROOM-15', 'ROOM-16', 'ROOM-17', 'ROOM-18', 'ROOM-19',
  ], async (t) => {
    const p = await t.person({ label: 'Rua', card: { tags: ['night owl'] } });
    const other = await t.person({ label: 'Sid', card: { tags: ['night owl'] } });
    const sheetRow = (name) => p.page.locator('dialog[open] .room-row', { hasText: name }).first();
    t.step('the title opens the sheet: the Lounge and the tag room are yours, the Lounge shows');
    await p.page.click('#room-head .room-switch');
    await seen(p.page, 'dialog[open] .rooms-sheet');
    await seen(p.page, 'dialog[open] .room-row.here', { text: 'Lounge' });
    await seen(p.page, 'dialog[open] .room-row', { text: 'night owl' });
    assert(!(await sheetRow('Lounge').locator('button.btn').count()), 'the main room offers Leave');
    await p.page.keyboard.press('Escape');
    t.step('a line in the tag room stays quiet and is counted');
    await other.page.click('#room-head .room-switch');
    await other.page.locator('dialog[open] .room-open', { hasText: 'night owl' }).click();
    await seen(other.page, '#room-head', { text: 'night owl' });
    await other.page.fill('#room-input', 'owls only here');
    await other.page.press('#room-input', 'Enter');
    await p.page.click('#room-head .room-switch');
    await seen(p.page, 'dialog[open] .room-row .room-new', { text: '1 new' });
    t.step('tapping it shows that room and its lines');
    await sheetRow('night owl').locator('.room-open').click();
    await seen(p.page, '#room-head', { text: 'night owl' });
    await seen(p.page, '#feed .line', { text: 'owls only here' });
    t.step('Leave the room on screen: back in the Lounge, the room moves to More rooms');
    await p.page.click('#room-head .room-switch');
    await sheetRow('night owl').locator('button.btn', { hasText: 'Leave' }).click();
    await seen(p.page, 'dialog[open] .rooms-title', { text: 'More rooms' });
    await seen(p.page, '#room-head', { text: 'Lounge' });
    t.step('a reconnect keeps it left, and the server sends no lines from it');
    await p.page.keyboard.press('Escape');
    const before = await helloCount(p.page);
    await dropSocket(p.page);
    await waitLive(p.page, before);
    await p.page.click('#room-head .room-switch');
    await seen(sheetRow('night owl'), 'button.btn', { text: 'Join' });
    await p.page.keyboard.press('Escape');
    await other.page.fill('#room-input', 'nobody who left hears this');
    await other.page.press('#room-input', 'Enter');
    await seen(other.page, '#feed .line', { text: 'nobody who left hears this' });
    await p.page.click('#room-head .room-switch');
    await never(() => sheetRow('night owl').locator('.room-new').count(), 'a room that was left counted new lines', 1500);
    t.step('Join it again from More rooms; a reconnect keeps it joined');
    await sheetRow('night owl').locator('button.btn', { hasText: 'Join' }).click();
    await seen(sheetRow('night owl'), 'button.btn', { text: 'Leave' });
    await p.page.keyboard.press('Escape');
    const again = await helloCount(p.page);
    await dropSocket(p.page);
    await waitLive(p.page, again);
    await p.page.click('#room-head .room-switch');
    await seen(sheetRow('night owl'), 'button.btn', { text: 'Leave' });
  }),
];
