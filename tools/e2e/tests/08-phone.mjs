// The phone layout (375 px): the Tonight, Lounge and Chats tabs along the
// bottom, their badges, the knock toast clear of the composer, and no
// sideways scroll on any main screen.

import { assert, seen, toastSeen, unseen } from '../lib/check.mjs';
import { dialogOpen, knock, openMe, said, sayInRoom, showSide, waitPhase } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const tab = (page, label) => page.locator('.phone-tabs .tab', { hasText: label });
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

  test('phone: tabs, badges, knocking and the toast', [
    'PHONE-1', 'PHONE-2', 'PHONE-3', 'PHONE-4', 'PHONE-5', 'PHONE-6', 'PHONE-7', 'PHONE-8', 'PHONE-10', 'FEED-8',
  ], async (t) => {
    const a = await t.person({ label: 'Pat', phone: true });
    const b = await t.person({ label: 'Quo', phone: true });
    await fits(a.page, 'the Lounge');
    t.step('tabs');
    await tab(b.page, 'Tonight').click();
    assert(await view(b.page) === 'people', 'the Tonight tab did not show Tonight');
    await fits(b.page, 'Tonight');
    t.step('a mention while the room is not showing');
    await sayInRoom(a.page, said(`hey @${b.name}`));
    await toastSeen(b.page, `${a.name} mentioned you in the room`);
    await seen(b.page, '.phone-tabs .tab .badge', { text: '@1' });
    await tab(b.page, 'Lounge').click();
    assert(await view(b.page) === 'room', 'the Lounge tab did not show the Lounge');
    await unseen(b.page, '.phone-tabs .tab .badge', { text: '@1' });
    t.step('a knock: the toast clears the composer, the Chats tab counts it');
    await tab(a.page, 'Tonight').click();
    await knock(a.page, b.user.id, 'knock on a phone');
    assert(await view(a.page) === 'chats', 'knocking did not show the chat');
    await fits(a.page, 'a chat');
    const toast = await toastSeen(b.page, `${a.name} knocked`);
    const box = await b.page.locator('.pane.main .composer').boundingBox();
    assert(!overlaps(await toast.boundingBox(), box), 'the knock toast covers the Lounge composer');
    await seen(b.page, '.phone-tabs .tab .badge', { text: '1' });
    t.step('Chats, the chat, Back to the list');
    await tab(b.page, 'Chats').click();
    assert(await view(b.page) === 'chats', 'the Chats tab did not show chats');
    await b.page.click(`.convo-item[data-peer="${a.user.id}"]`);
    await waitPhase(b.page, a.user.id, 'incoming');
    await fits(b.page, 'a knock');
    await b.page.locator('.convo-head button[aria-label="Back"]').click();
    await seen(b.page, `.chats[data-open="false"] .convo-item[data-peer="${a.user.id}"]`);
    t.step('sheets fit');
    await openMe(b.page, 'My card');
    await dialogOpen(b.page, 'My card');
    await fits(b.page, 'the My card sheet');
  }),

  test('phone: a long word and right-to-left text stay in their box', ['PHONE-11', 'PHONE-12'], async (t) => {
    const longWord = 'Supercalifragilisticexpialidocious'.repeat(3);
    const arabic = 'مرحبا بالجميع، أنا هنا للحديث!';
    const a = await t.person({ label: 'Rae', phone: true, tab: 'Tonight', card: { about: longWord } });
    const b = await t.person({ label: 'Sol', phone: true, card: { about: arabic } });
    t.step('a long word in a message wraps');
    await sayInRoom(b.page, `${longWord} ${said('long')}`);
    await fits(b.page, 'the Lounge with a long word');
    t.step('a long word in a card wraps, in the card and in its sheet');
    await showSide(b.page, 'Tonight');
    await seen(b.page, `[data-person="${a.user.id}"]`);
    await fits(b.page, 'Tonight with a long About');
    await b.page.click(`[data-key="card-${a.user.id}"]`);
    const about = await seen(b.page, 'dialog[open] .person-sheet .about');
    const box = await about.evaluate((el) => el.scrollWidth - el.clientWidth);
    assert(box <= 0, `the About line is ${box} px wider than its box`);
    await fits(b.page, 'the person sheet with a long About');
    await b.page.keyboard.press('Escape');
    t.step('Arabic reads right to left: its first letter is at the right edge');
    await showSide(a.page, 'Tonight');
    await a.page.click(`[data-key="card-${b.user.id}"]`);
    const rtl = await seen(a.page, 'dialog[open] .person-sheet .about');
    const firstLetterAtRight = await rtl.evaluate((el) => {
      const range = document.createRange();
      range.setStart(el.firstChild, 0);
      range.setEnd(el.firstChild, 1);
      const letter = range.getBoundingClientRect();
      const line = el.getBoundingClientRect();
      return line.right - letter.right < 8;
    });
    assert(firstLetterAtRight, 'Arabic text started on the left');
  }),
];
