// The phone layout (375 px): the Room, Here now and Chats tabs, their
// badges, the knock tray beside the composer, and no sideways scroll on
// any main screen.

import { assert, seen, toastSeen, unseen } from '../lib/check.mjs';
import { dialogOpen, knock, said, sayInRoom, waitPhase } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const tab = (page, label) => page.locator('#mobile-tabs .tab', { hasText: label });
const view = (page) => page.locator('#stage').getAttribute('data-view');

// sideways is how far the page scrolls sideways; 0 means it fits.
const sideways = (page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);

async function fits(page, where) {
  const over = await sideways(page);
  assert(over <= 0, `${where} scrolls sideways by ${over} px at 375 px`);
}

const overlaps = (a, b) => a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height;

export default [
  test('phone: the enter screen fits', ['PHONE-9'], async (t) => {
    const p = await t.person({ label: 'Ola', kind: 'visitor', phone: true });
    await p.page.goto('/');
    await seen(p.page, 'form.make-card');
    await fits(p.page, 'the enter screen');
  }),

  test('phone: tabs, badges, knocking and the tray', [
    'PHONE-1', 'PHONE-2', 'PHONE-3', 'PHONE-4', 'PHONE-5', 'PHONE-6', 'PHONE-7', 'PHONE-8', 'PHONE-10', 'FEED-8',
  ], async (t) => {
    const a = await t.person({ label: 'Pat', phone: true });
    const b = await t.person({ label: 'Quo', phone: true });
    await fits(a.page, 'the room');
    t.step('tabs');
    await tab(b.page, 'Here now').click();
    assert(await view(b.page) === 'people', 'the Here now tab did not show people');
    await fits(b.page, 'Here now');
    t.step('a mention while the room is not showing');
    await sayInRoom(a.page, said(`hey @${b.name}`));
    await toastSeen(b.page, `${a.name} mentioned you in the room`);
    await seen(b.page, '#mobile-tabs .tab .badge', { text: '@1' });
    await tab(b.page, 'Room').click();
    assert(await view(b.page) === 'room', 'the Room tab did not show the room');
    await unseen(b.page, '#mobile-tabs .tab .badge', { text: '@1' });
    t.step('a knock: the tray clears the composer, the Chats tab counts it');
    await tab(a.page, 'Here now').click();
    await knock(a.page, b.user.id, 'knock on a phone');
    assert(await view(a.page) === 'chats', 'knocking did not show the chat');
    await fits(a.page, 'a chat');
    const card = await seen(b.page, '#knocks .knock-card');
    const tray = await card.boundingBox();
    const box = await b.page.locator('.pane.main .composer').boundingBox();
    assert(!overlaps(tray, box), 'the knock tray covers the room composer');
    await seen(b.page, '#mobile-tabs .tab .badge', { text: '1' });
    t.step('Chats, the chat, Back to the list');
    await tab(b.page, 'Chats').click();
    assert(await view(b.page) === 'chats', 'the Chats tab did not show chats');
    await b.page.click(`.convo-item[data-peer="${a.user.id}"]`);
    await waitPhase(b.page, a.user.id, 'incoming');
    await fits(b.page, 'a knock');
    await b.page.locator('.convo-head button[aria-label="Back"]').click();
    await seen(b.page, `.chats[data-open="false"] .convo-item[data-peer="${a.user.id}"]`);
    t.step('sheets fit');
    await b.page.locator('.me-pill').click();
    await dialogOpen(b.page, 'Edit your card');
    await fits(b.page, 'the edit card sheet');
  }),
];
