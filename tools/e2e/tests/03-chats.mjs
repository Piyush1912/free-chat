// Private chats: knocking, the knock toast, passing, the chats list,
// reloads, and someone leaving. Two browsers (or a browser and a bot) walk
// the CHAT machine from both sides.

import { assert, clearToasts, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import {
  enterWithToken, knock, openChatFromList, openChatWith, openDoor, phaseOf, sendRaw, showSide, waitLive, waitPhase, writeInChat,
} from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const knockToast = (page, name) => toastSeen(page, `${name} knocked`);
const seeKnock = (page, name) => page.locator('#toasts .toast', { hasText: name }).locator('.toast-act', { hasText: 'See' }).click();
const chatsCount = '.main-tabs .tab:visible .badge';

export default [
  test('chats: a knock, the toast, See, and the door opens on both sides', [
    'CHATS-1', 'CHATS-2', 'CHATS-5', 'CHATS-6', 'CHATS-8', 'CHATS-9', 'CHATS-11', 'CHAT-1', 'CHAT-2', 'CHAT-5', 'CHAT-9', 'CHAT-12',
    'CHAT-13', 'KNOCK-1', 'KNOCK-2', 'KNOCK-3', 'PEOPLE-8',
  ], async (t) => {
    const a = await t.person({ label: 'Amy' });
    const b = await t.person({ label: 'Ben', card: { gender: 'male' } });
    t.step('no chats yet, with the way to Tonight');
    await showSide(b.page, 'Chats');
    await seen(b.page, '#side .empty', { text: 'No chats yet' });
    await b.page.locator('#side .empty button', { hasText: 'Go to Tonight' }).click();
    await seen(b.page, '.tonight-head');
    await showSide(b.page, 'Lounge');
    t.step('A knocks; one knock until they reply');
    await knock(a.page, b.user.id, 'knock knock from amy');
    assert(await a.page.locator('#dm-input').isDisabled(), 'the box is open after a knock');
    await seen(a.page, '.knock-panel', { text: `You can write more once ${b.name} replies.` });
    await sendRaw(a.page, { type: 'dm', to: b.user.id, content: 'a second message' });
    await toastSeen(a.page, 'wait for them to reply before sending more');
    t.step('B gets one toast and a count on Chats, and opens the knock with See');
    await knockToast(b.page, a.name);
    await seen(b.page, chatsCount, { text: '1' });
    await seeKnock(b.page, a.name);
    await waitPhase(b.page, a.user.id, 'incoming');
    await seen(b.page, '.knock-msg', { text: 'knock knock from amy' });
    await writeInChat(b.page, 'come in, amy');
    await waitPhase(b.page, a.user.id, 'open');
    await waitPhase(a.page, b.user.id, 'open');
    await seen(a.page, '.door-banner', { text: 'You are talking now.' });
    t.step('gender colour only inside an open chat');
    await seen(a.page, `.convo[data-peer="${b.user.id}"] .convo-head .who-name[data-gender="male"]`);
    t.step('messages flow; unread counts while the chat is not on screen');
    await writeInChat(a.page, 'thanks ben');
    await seen(b.page, '.bubbles .msg .bubble', { text: 'thanks ben' });
    await b.page.locator('.convo-head button[aria-label="Back"]').click();
    await seen(b.page, '#side .convo .empty', { text: 'Pick a chat on the left.' });
    await showSide(b.page, 'Tonight');
    await writeInChat(a.page, 'are you there');
    await seen(b.page, chatsCount, { text: '1' });
    await openChatFromList(b.page, a.user.id);
    await seen(b.page, '.bubbles .msg .bubble', { text: 'are you there' });
    await unseen(b.page, chatsCount);
  }),

  test('chats: Pass on a knock; a second knock is refused', [
    'KNOCK-4', 'CHAT-6', 'CHAT-10', 'CHAT-15', 'CHAT-16', 'CHATS-7',
  ], async (t) => {
    const a = await t.person({ label: 'Cal' });
    const b = await t.person({ label: 'Dot' });
    await knock(a.page, b.user.id, 'hi dot, from cal');
    await knockToast(b.page, a.name);
    await seeKnock(b.page, a.name);
    await b.page.locator('.knock-panel button', { hasText: 'Pass' }).click();
    t.step('the knocker sees it was passed and cannot knock again');
    await waitPhase(a.page, b.user.id, 'declined');
    await seen(a.page, '.composer.ended', { text: `${b.name} passed on this chat.` });
    await sendRaw(a.page, { type: 'dm', to: b.user.id, content: 'please?' });
    await toastSeen(a.page, 'they passed on this chat');
    t.step('the one who passed may knock; declined moves to incoming');
    await showSide(b.page, 'Chats');
    await never(() => b.page.locator(`.convo-item[data-peer="${a.user.id}"]`).count(), 'the passed chat stayed in the list', 500);
    await knock(b.page, a.user.id, 'sorry cal, hi again');
    await waitPhase(a.page, b.user.id, 'incoming');
    t.step('Pass from inside the chat');
    await a.page.locator('.knock-panel button', { hasText: 'Pass' }).click();
    await waitPhase(b.page, a.user.id, 'declined');
    await until(async () => !(await a.page.locator(`.convo[data-peer="${b.user.id}"]`).count()), 'the passed chat to close');
    t.step('the one who passed leaves');
    await a.page.close();
    await waitPhase(b.page, a.user.id, 'gone');
  }),

  test('chats: two knocks head the list; a knocker who leaves', ['KNOCK-3', 'KNOCK-5', 'CHAT-11', 'CHATS-10'], async (t) => {
    const a = await t.person({ label: 'Eli' });
    const knocker = async (label, text) => {
      const bot = await t.bot(label);
      bot.send({ type: 'dm', to: a.user.id, content: text });
      return bot;
    };
    const fin = await knocker('fin', 'hello from fin');
    await knockToast(a.page, fin.name);
    const gil = await knocker('gil', 'hello from gil');
    await knockToast(a.page, gil.name);
    await seen(a.page, chatsCount, { text: '2' });
    t.step('knocks come first in the list');
    await showSide(a.page, 'Chats');
    await seen(a.page, `.convo-item.knock-in[data-peer="${fin.user.id}"]`);
    await seen(a.page, `.convo-item.knock-in[data-peer="${gil.user.id}"]`);
    t.step('the knocker leaves: the row says they left');
    gil.close();
    await seen(a.page, `.convo-item.gone[data-peer="${gil.user.id}"]`, { text: `${gil.name} left` });
  }),

  test('chats: knocks refused by the other person\'s settings and by the knock limit', ['CHATS-3', 'CHATS-4', 'CHAT-3', 'CHAT-7'], async (t) => {
    const a = await t.person({ label: 'Kim' });
    const shy = await t.bot('shy');
    const picky = await t.bot('picky');
    // Their card turns Knock off once it says so, so each one changes the
    // setting after the chat is open: the knock still meets the server's no.
    t.step('they take no knocks');
    await openChatWith(a.page, shy.user.id);
    await setKnocks(t, shy, 'nobody');
    await writeInChat(a.page, 'hello shy');
    await toastSeen(a.page, 'they are not taking knocks right now');
    assert(await phaseOf(a.page, shy.user.id) === 'none', 'a refused knock moved the chat');
    await openChatWith(a.page, picky.user.id);
    await setKnocks(t, picky, 'members');
    await writeInChat(a.page, 'hello picky');
    await toastSeen(a.page, 'they only take knocks from members');
    t.step('six knocks in ten minutes, then the limit');
    const targets = [];
    for (let i = 0; i < 6; i++) {
      const target = await t.bot(`tgt${i}`);
      targets.push(target);
      await openChatWith(a.page, target.user.id);
      await writeInChat(a.page, `knock number ${i}`);
      await waitPhase(a.page, target.user.id, 'outgoing');
      // A person's pace: six lines in a few seconds trips the burst limit
      // (5 in 5 s) before the knock limit this step is about.
      await new Promise((r) => setTimeout(r, 1000));
    }
    const last = await t.bot('tgtlast');
    await clearToasts(a.page);
    await openChatWith(a.page, last.user.id);
    await writeInChat(a.page, 'one knock too many');
    await toastSeen(a.page, 'you have knocked on a lot of people; give them time to answer');
    t.step('they leave before a knock, and after one');
    last.close();
    await waitPhase(a.page, last.user.id, 'gone');
    await showSide(a.page, 'Chats');
    targets[0].close();
    await seen(a.page, `.convo-item.gone[data-peer="${targets[0].user.id}"]`);
  }, { timeout: 90000 }),

  test('chats: Knock is off, with the reason, on the cards of members-only people', [
    'PEOPLE-11', 'PEOPLE-12', 'PERSON-9',
  ], async (t) => {
    const a = await t.person({ label: 'Ola', tab: 'Tonight' });
    const m = await t.person({ label: 'Pia', kind: 'member', tab: 'Tonight' });
    const picky = await t.bot('picky');
    await setKnocks(t, picky, 'members');
    const pickyKnock = `[data-key="knock-${picky.user.id}"]`;
    await seen(a.page, `${pickyKnock}[disabled][aria-disabled="true"]`, { text: 'Takes knocks from members' });
    t.step('a member may knock on members-only people');
    await seen(m.page, `${pickyKnock}:not([disabled])`, { text: 'Knock' });
    t.step('the sheet says the same');
    await a.page.click(`[data-key="card-${picky.user.id}"]`);
    await seen(a.page, 'dialog[open] button[disabled]', { text: 'Takes knocks from members' });
    await a.page.keyboard.press('Escape');
    await unseen(a.page, 'dialog[open]');
    t.step('they change their mind: the card changes with them');
    await setKnocks(t, picky, 'anyone');
    await seen(a.page, `${pickyKnock}:not([disabled])`, { text: 'Knock' });
  }),

  test('chats: a reload keeps the open chat and the waiting knock', ['SESSION-10', 'CHAT-19'], async (t) => {
    const a = await t.person({ label: 'Lia' });
    const b = await t.person({ label: 'Max' });
    await openDoor(a, b, a.user, b.user);
    await writeInChat(a.page, 'remember this line');
    await seen(b.page, '.bubbles .msg .bubble', { text: 'remember this line' });
    const nia = await t.bot('nia');
    nia.send({ type: 'dm', to: a.user.id, content: 'knock from nia' });
    await knockToast(a.page, nia.name);
    t.step('reload');
    await a.page.reload();
    await waitLive(a.page);
    await showSide(a.page, 'Chats');
    await seen(a.page, `.convo-item.knock-in[data-peer="${nia.user.id}"]`, { text: 'knock from nia' });
    await openChatFromList(a.page, b.user.id);
    await waitPhase(a.page, b.user.id, 'open');
    await seen(a.page, '.bubbles .msg .bubble', { text: 'remember this line' });
    await never(async () => (await phaseOf(b.page, a.user.id)) !== 'open', 'the other side saw the chat end');
  }),

  test('chats: they leave, the chat ends and stays readable; they come back', [
    'CHAT-14', 'CHAT-17', 'CHATS-10', 'CHATS-12', 'CONN-1', 'SCREEN-2',
  ], async (t) => {
    const a = await t.person({ label: 'Ned' });
    const b = await t.person({ label: 'Ora' });
    await openDoor(a, b, a.user, b.user);
    await writeInChat(a.page, 'remember this line');
    await seen(b.page, '.bubbles .msg .bubble', { text: 'remember this line' });
    t.step('B leaves');
    await b.page.close();
    await waitPhase(a.page, b.user.id, 'gone');
    await seen(a.page, '.composer.ended', { text: `${b.name} left. This chat has ended.` });
    t.step('the ended chat is kept on the device');
    await a.page.evaluate(() => window.dispatchEvent(new Event('pagehide')));
    await a.page.reload();
    await waitLive(a.page);
    await openChatFromList(a.page, b.user.id);
    await waitPhase(a.page, b.user.id, 'past');
    await seen(a.page, '.bubbles .msg .bubble', { text: 'remember this line' });
    await seen(a.page, '.composer.ended', { text: 'This chat has ended.' });
    t.step('B comes back: a new knock is possible');
    const back = await b.newTab();
    await enterWithToken(back, b.token);
    await seen(a.page, '.composer.ended button', { text: 'Knock again' });
    await a.page.locator('.composer.ended button', { hasText: 'Knock again' }).click();
    await waitPhase(a.page, b.user.id, 'none');
  }),
];

// setKnocks changes who may knock on a bot, through PATCH /me as the bot.
async function setKnocks(t, bot, value) {
  const res = await fetch(`${t.base}/me`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${bot.token}` },
    body: JSON.stringify({ knocks_from: value }),
  });
  assert(res.ok, `PATCH /me knocks_from=${value} got ${res.status}`);
}
