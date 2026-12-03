// The room: lines, the feed while reading back, @mentions, the limits on
// sending, a dropped socket, and a second tab.

import { assert, clearToasts, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import {
  cardOf, deliverFrame, dialogOpen, dropSocket, helloCount, said, sayInRoom, sendRaw, showSide, signUpGuest, waitLive,
} from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const lineCount = (page) => page.locator('#feed .line').count();

// tag is a two-letter word for i: lines that differ only in a number count
// as the same line on the server (a reworded pitch), so a run of test
// lines differs in a word instead.
const tag = (i) => String.fromCharCode(97 + (i % 26)) + String.fromCharCode(97 + Math.floor(i / 26));

export default [
  test('room: send a line, mention someone, both see it', [
    'COMPOSER-1', 'COMPOSER-2', 'FEED-1', 'MENTION-1', 'MENTION-2', 'MENTION-3', 'MENTION-4', 'MENTION-5', 'MENTION-6',
    'MENTION-7', 'MENTION-8', 'PEOPLE-2', 'PEOPLE-7', 'PERSON-1', 'PERSON-5', 'PERSON-7', 'SCREEN-7',
  ], async (t) => {
    const a = await t.person({ label: 'Ada' });
    const b = await t.person({ label: 'Bo' });
    t.step('an empty line sends nothing');
    const before = await lineCount(a.page);
    await a.page.press('#room-input', 'Enter');
    await never(async () => (await lineCount(a.page)) !== before, 'an empty line was sent');
    t.step('a line reaches both');
    await sayInRoom(a.page, said('hello room from ada'));
    await seen(b.page, '#feed .line .text', { text: said('hello room from ada') });
    t.step('@ suggests names');
    const prefix = b.name.slice(0, 4);
    await a.page.fill('#room-input', '');
    await a.page.type('#room-input', `hey @${prefix}`);
    await seen(a.page, '.mention-pop .mention-opt', { text: b.name });
    await a.page.press('#room-input', 'ArrowDown');
    await seen(a.page, '.mention-pop .mention-opt[aria-selected="true"]');
    await a.page.press('#room-input', 'Escape');
    await unseen(a.page, '.mention-pop');
    await a.page.type('#room-input', 'zzqq');
    await unseen(a.page, '.mention-pop');
    await a.page.fill('#room-input', '');
    await a.page.type('#room-input', `@${prefix}`);
    await seen(a.page, '.mention-pop .mention-opt');
    await a.page.locator('.pane.main .pane-head').click();
    await unseen(a.page, '.mention-pop');
    await a.page.fill('#room-input', '');
    await a.page.type('#room-input', `hi @${prefix}`);
    await seen(a.page, '.mention-pop .mention-opt', { text: b.name });
    await a.page.press('#room-input', 'Enter');
    assert(await a.page.inputValue('#room-input') === `hi @${b.name} `, 'picking a name did not write it');
    await a.page.type('#room-input', 'how are you');
    await a.page.press('#room-input', 'Enter');
    t.step('the mention is marked for the one mentioned');
    await seen(b.page, '#feed .line.at-me .mention.me', { text: `@${b.name}` });
    t.step('Mention on a card');
    await cardOf(b.page, a.user.id);
    await b.page.click(`[data-key="card-${a.user.id}"]`);
    await dialogOpen(b.page, a.name);
    await b.page.locator('dialog[open] button', { hasText: 'Mention' }).click();
    await unseen(b.page, 'dialog[open]');
    assert((await b.page.inputValue('#room-input')).includes(`@${a.name} `), 'Mention did not fill the room box');
    t.step('a person sheet closes on Close');
    await b.page.click(`[data-key="card-${a.user.id}"]`);
    await dialogOpen(b.page);
    await b.page.keyboard.press('Escape');
    await unseen(b.page, 'dialog[open]');
  }),

  test('room: reading back while lines arrive', ['FEED-2', 'FEED-3', 'FEED-4', 'FEED-5'], async (t) => {
    const a = await t.person({ label: 'Cy' });
    const b = await t.person({ label: 'Di' });
    // Four bots share the filler: one person sending 16 lines at test speed
    // would trip the burst limit (5 lines in 5 seconds).
    const bots = [];
    for (let k = 0; k < 4; k++) bots.push(await t.bot(`fill${k}`));
    for (const bot of bots) bot.send({ type: 'join', room_id: 1 });
    for (let i = 1; i <= 16; i++) {
      bots[i % 4].send({ type: 'chat', room_id: 1, content: said(`filler line ${tag(i)} from cy`) });
      await seen(b.page, '#feed .line .text', { text: said(`filler line ${tag(i)} from cy`) });
    }
    await seen(b.page, '#feed .line .text', { text: said(`filler line ${tag(16)} from cy`) });
    const scrollUp = () => b.page.evaluate(() => {
      const feed = document.querySelector('#feed');
      feed.scrollTop = 0;
      feed.dispatchEvent(new Event('scroll'));
    });
    const atEnd = () => b.page.evaluate(() => {
      const f = document.querySelector('#feed');
      return f.scrollHeight - f.scrollTop - f.clientHeight < 80;
    });
    await scrollUp();
    await sayInRoom(a.page, said('news while reading 1'));
    await seen(b.page, '#feed-jump', { text: '1 new message' });
    await sayInRoom(a.page, said('news while reading 2'));
    await seen(b.page, '#feed-jump', { text: '2 new messages' });
    assert(!(await atEnd()), 'the reader was pulled down while reading');
    await b.page.click('#feed-jump');
    await unseen(b.page, '#feed-jump');
    assert(await atEnd(), 'the jump button did not go to the end');
    await scrollUp();
    await sayInRoom(b.page, said('my own line while reading'));
    await until(atEnd, 'my own line scrolling to the end');
  }),

  test('room: the same line over and over mutes the sender', ['COMPOSER-5', 'COMPOSER-13', 'SESSION-3'], async (t) => {
    const a = await t.person({ label: 'Eve' });
    for (let i = 0; i < 3; i++) await sayInRoom(a.page, 'same thing again');
    t.step('the browser keeps a fourth copy back');
    await a.page.fill('#room-input', 'same thing again');
    await a.page.press('#room-input', 'Enter');
    await toastSeen(a.page, 'You already sent that');
    assert((await a.page.inputValue('#room-input')) === 'same thing again', 'the held-back line left the box');
    await clearToasts(a.page);
    t.step('a client without that check (a bot) is muted by the server');
    await sendRaw(a.page, { type: 'chat', room_id: 1, content: 'same thing again' });
    await toastSeen(a.page, 'you are muted for 10 minutes');
    await clearToasts(a.page);
    await a.page.fill('#room-input', 'something new');
    await a.page.press('#room-input', 'Enter');
    await toastSeen(a.page, 'you are muted for now');
  }),

  test('room: links are refused with a warning, the third mutes; numbers are hidden', [
    'COMPOSER-11', 'COMPOSER-12', 'FEED-9',
  ], async (t) => {
    const a = await t.person({ label: 'Lin' });
    const b = await t.person({ label: 'Max' });
    await a.page.fill('#room-input', said('call me on 98765 43210 please'));
    await a.page.press('#room-input', 'Enter');
    await seen(b.page, '#feed .line', { text: said('call me on [hidden] please') });
    t.step('the browser keeps a link back, with the words in the box');
    await a.page.fill('#room-input', 'see hotpics.com');
    await a.page.press('#room-input', 'Enter');
    await toastSeen(a.page, 'Links to other websites are not allowed');
    assert((await a.page.inputValue('#room-input')) === 'see hotpics.com', 'the held-back link left the box');
    await clearToasts(a.page);
    t.step('a client without that check: two warnings, then a mute');
    for (const link of ['see hotpics.com', 'hotpics dot com']) {
      await sendRaw(a.page, { type: 'chat', room_id: 1, content: link });
      await toastSeen(a.page, 'Send more and you will be muted');
      await clearToasts(a.page);
    }
    await sendRaw(a.page, { type: 'chat', room_id: 1, content: 'join t.me/hotgroup' });
    await toastSeen(a.page, 'links to other websites, so you are muted for 10 minutes');
    await never(async () => (await b.page.locator('#feed .line', { hasText: 'hotpics' }).count()) > 0, 'a link reached the room');
  }),

  test('device: the socket carries the device signals; the id stays across a reload', ['DESK-32'], async (t) => {
    const a = await t.person({ label: 'Dev' });
    const params = () => a.page.evaluate(() => Object.fromEntries(new URL(window.__e2e.sockets.at(-1).url).searchParams));
    const first = await params();
    assert(/^[0-9a-f-]{36}$/.test(first.device), `device id: ${first.device}`);
    assert(/^[0-9a-f]{64}$/.test(first.print), `print: ${first.print}`);
    await a.page.reload();
    await waitLive(a.page);
    const again = await params();
    assert(again.device === first.device && again.print === first.print, 'the signals changed across a reload');
  }),

  test('room: sending too fast is refused', ['COMPOSER-4'], async (t) => {
    const a = await t.person({ label: 'Fay' });
    for (let i = 0; i < 31; i++) {
      await a.page.fill('#room-input', `quick line ${tag(i)}`);
      await a.page.press('#room-input', 'Enter');
    }
    await toastSeen(a.page, 'slow down, you are sending too fast');
  }),

  test('room: a dropped socket reconnects and the room comes back', [
    'CONN-6', 'CONN-8', 'CONN-13', 'CONN-12', 'SESSION-9', 'FEED-6',
  ], async (t) => {
    const a = await t.person({ label: 'Gus' });
    const b = await t.person({ label: 'Hal' });
    await sayInRoom(b.page, said('before the drop'));
    await seen(a.page, '#feed .line .text', { text: said('before the drop') });
    const hellos = await helloCount(a.page);
    t.step('a send while the socket is down is refused out loud');
    await a.page.evaluate(() => {
      const ws = window.__e2e.sockets.at(-1);
      Object.defineProperty(ws, 'readyState', { get: () => WebSocket.CLOSING });
    });
    await a.page.fill('#room-input', 'typed while down');
    await a.page.press('#room-input', 'Enter');
    await seen(a.page, '#toasts .toast.bad', { text: 'Reconnecting...' });
    t.step('the server drops the socket');
    await dropSocket(a.page);
    await toastSeen(a.page, 'Reconnecting...');
    await waitLive(a.page, hellos);
    await seen(a.page, '#feed .line .text', { text: said('before the drop') });
    await sayInRoom(a.page, said('after the drop'));
    await seen(b.page, '#feed .line .text', { text: said('after the drop') });
    t.step('a blip never shows the offline bar');
    assert(!(await a.page.locator('#offline').count()), 'a single drop showed the offline bar');
  }),

  test('room: the server stays down: the offline bar, Try now, and back', [
    'CONN-13', 'CONN-14', 'CONN-15', 'CONN-16',
  ], async (t) => {
    const a = await t.person({ label: 'Lou' });
    a.expectHttpError('/me');
    a.expectHttpError('/ws');
    a.expectHttpError('/auth/logout');
    a.expectHttpError('/auth/challenge'); // the enter screen after Leave, still offline
    a.expectHttpError('/avatar/');
    const bar = '#offline';
    const socketCount = () => a.page.evaluate(() => window.__e2e.sockets.length);
    t.step('the first reconnect fails too: the bar shows');
    await a.ctx.setOffline(true);
    await dropSocket(a.page);
    await toastSeen(a.page, 'Reconnecting...');
    await seen(a.page, bar, { text: 'Offline. Trying to reconnect...' });
    t.step('Try now tries at once, without waiting for the next try');
    const before = await socketCount();
    await a.page.locator(`${bar} button`, { hasText: 'Try now' }).click();
    await until(async () => (await socketCount()) > before, 'a new socket right after Try now', 300);
    await seen(a.page, `${bar} button:not([disabled])`, { text: 'Try now' });
    t.step('back online: Try now reconnects and the bar goes');
    const hellos = await helloCount(a.page);
    await a.ctx.setOffline(false);
    await a.page.locator(`${bar} button`, { hasText: 'Try now' }).click();
    await waitLive(a.page, hellos);
    await unseen(a.page, bar);
    t.step('Leave while offline ends the session and the bar');
    await a.ctx.setOffline(true);
    await dropSocket(a.page);
    await seen(a.page, bar);
    await a.page.locator('.topbar button', { hasText: 'Leave' }).click();
    await seen(a.page, 'form.make-card .error-text', { text: 'You left the room.' });
    await unseen(a.page, bar);
  }),

  test('room: Leave right after a drop stops the retries', ['CONN-9'], async (t) => {
    const a = await t.person({ label: 'Mo' });
    a.expectHttpError('/ws');
    for (const path of ['/me', '/auth/logout', '/auth/challenge', '/avatar/']) a.expectHttpError(path);
    await a.ctx.setOffline(true);
    await dropSocket(a.page);
    await a.page.locator('.topbar button', { hasText: 'Leave' }).click();
    await seen(a.page, 'form.make-card .error-text', { text: 'You left the room.' });
    const sockets = await a.page.evaluate(() => window.__e2e.sockets.length);
    await never(async () => (await a.page.evaluate(() => window.__e2e.sockets.length)) > sockets, 'a retry after Leave', 1500);
    await never(() => a.page.locator('#offline').count(), 'the offline bar after Leave', 300);
  }),

  test('room: a message typed while the socket is down is kept', ['COMPOSER-3'], async (t) => {
    const a = await t.person({ label: 'Ivy' });
    await a.page.evaluate(() => {
      const ws = window.__e2e.sockets.at(-1);
      Object.defineProperty(ws, 'readyState', { get: () => WebSocket.CLOSING });
    });
    await a.page.fill('#room-input', 'please do not lose me');
    await a.page.press('#room-input', 'Enter');
    await toastSeen(a.page, 'Reconnecting...');
    assert(await a.page.inputValue('#room-input') === 'please do not lose me', 'the unsent message was cleared');
  }),

  test('room: a reconnect keeps the half-typed line', ['COMPOSER-10'], async (t) => {
    const a = await t.person({ label: 'Jo' });
    const hellos = await helloCount(a.page);
    await a.page.fill('#room-input', 'half typed');
    await dropSocket(a.page);
    await waitLive(a.page, hellos);
    assert(await a.page.inputValue('#room-input') === 'half typed', 'the reconnect wiped the half-typed line');
  }),

  test('room: the login is refused on reconnect (name taken while offline)', [
    'CONN-14', 'CONN-16', 'SCREEN-8', 'SESSION-4',
  ], async (t) => {
    const a = await t.person({ label: 'Kit' });
    a.expectHttpError('/me');
    a.expectHttpError('/ws');
    t.step('offline: the reconnect fails while connecting');
    await a.ctx.setOffline(true);
    await dropSocket(a.page);
    await toastSeen(a.page, 'Reconnecting...');
    t.step('someone takes the guest name while they are away');
    await until(async () => (await signUpGuest(t.base, '10.250.1.7', { name: a.name }).catch(() => null)), 'the name to be free', 10000);
    await a.ctx.setOffline(false);
    await seen(a.page, 'form.make-card .error-text', { text: 'someone took your name while you were away, pick another', timeout: 20000 });
  }, { timeout: 60000 }),

  test('room: a second tab takes over, Use here takes it back, Leave ends both', [
    'SESSION-5', 'SESSION-6', 'SESSION-7', 'SCREEN-9', 'SCREEN-14', 'SCREEN-15', 'CONN-10', 'CONN-11',
  ], async (t) => {
    const a = await t.person({ label: 'Lu' });
    const tab2 = await a.newTab();
    await tab2.goto('/');
    await waitLive(tab2);
    await seen(a.page, '.enter-main .hero p', { text: 'Drift is open in another tab.' });
    t.step('Use here');
    const hellos = await helloCount(a.page);
    await a.page.locator('button', { hasText: 'Use here' }).click();
    await waitLive(a.page, hellos);
    await seen(tab2, '.enter-main .hero p', { text: 'Drift is open in another tab.' });
    await sayInRoom(a.page, said('back in the first tab'));
    t.step('Leave in the live tab ends the other one too');
    await a.page.locator('.topbar button', { hasText: 'Leave' }).click();
    await seen(a.page, 'form.make-card .error-text', { text: 'You left the room.' });
    await seen(tab2, 'form.make-card .error-text', { text: 'You left the room.' });
  }),

  test('room: the people pane fills and empties; a person who left', [
    'PEOPLE-1', 'PEOPLE-3', 'PEOPLE-4', 'PEOPLE-6', 'PERSON-2', 'PERSON-6',
  ], async (t) => {
    const a = await t.person({ label: 'Mel' });
    const others = () => a.page.locator('#side .pcard').count();
    await until(async () => (await others()) === 0, 'an empty room', 15000);
    await seen(a.page, '#side .people .empty', { text: 'Nobody matches right now.' });
    t.step('someone joins while the pane is hidden');
    await showSide(a.page, 'Chats');
    const b = await t.person({ label: 'Nat' });
    await sayInRoom(b.page, said('nat was here'));
    await seen(a.page, '#feed .line .text', { text: said('nat was here') });
    await showSide(a.page, 'Here now');
    await seen(a.page, `[data-key="knock-${b.user.id}"]`);
    t.step('Knock from their card sheet');
    await a.page.click(`[data-key="card-${b.user.id}"]`);
    await a.page.locator('dialog[open] .actions button', { hasText: 'Knock' }).click();
    await seen(a.page, `.convo[data-peer="${b.user.id}"][data-phase="none"]`);
    await showSide(a.page, 'Here now');
    t.step('they leave: the card goes, the pane is empty, their name says they left');
    await b.page.close();
    await unseen(a.page, `[data-key="knock-${b.user.id}"]`);
    await seen(a.page, '#side .people .empty');
    const line = a.page.locator('#feed .line', { hasText: said('nat was here') });
    await line.locator('.meta button.who-name').click();
    await toastSeen(a.page, `${b.name} left.`);
  }),

  test('room: a second look before a flagged line goes out', [
    'COMPOSER-6 (fake frame)', 'COMPOSER-7 (fake frame)', 'COMPOSER-8 (fake frame)', 'COMPOSER-9 (fake frame)',
  ], async (t) => {
    const a = await t.person({ label: 'Oak' });
    const reconsider = { type: 'error', code: 'RECONSIDER', error: 'this might land badly. Send it anyway?' };
    await sayInRoom(a.page, said('a flagged line'));
    await deliverFrame(a.page, reconsider);
    await dialogOpen(a.page, 'Send this as it is?');
    await seen(a.page, 'dialog[open] .knock-quote', { text: said('a flagged line') });
    await a.page.locator('dialog[open] button', { hasText: 'Edit' }).click();
    await unseen(a.page, 'dialog[open]');
    assert(await a.page.inputValue('#room-input') === said('a flagged line'), 'Edit did not put the words back');
    await a.page.press('#room-input', 'Enter');
    await deliverFrame(a.page, reconsider);
    const before = await a.page.locator('#feed .line .text', { hasText: said('a flagged line') }).count();
    await a.page.locator('dialog[open] button', { hasText: 'Send anyway' }).click();
    await until(async () => (await a.page.locator('#feed .line .text', { hasText: said('a flagged line') }).count()) > before, 'the line sent anyway');
    t.step('a blocked word is refused out loud');
    await deliverFrame(a.page, { type: 'error', code: 'INVALID', error: 'your message contains words that are not allowed' });
    await toastSeen(a.page, 'your message contains words that are not allowed');
  }),

  test('people: halo by gender, Men and Women chips, A-Z order', [
    'PEOPLE-13', 'PEOPLE-14', 'PEOPLE-15', 'PEOPLE-16', 'CARD-2',
  ], async (t) => {
    const a = await t.person({ label: 'Una' });
    const man = await t.person({ label: 'Max', card: { gender: 'male' } });
    const woman = await t.person({ label: 'Wil', card: { gender: 'female' } });
    const pcard = (p) => `.pcard[data-person="${p.user.id}"]`;
    const chip = (group, label) => a.page.locator(`.people-controls .chips[aria-label="${group}"] .chip`, { hasText: new RegExp(`^${label}$`) });
    await cardOf(a.page, man.user.id);
    await cardOf(a.page, woman.user.id);
    t.step('the halo follows gender');
    await seen(a.page, `${pcard(man)}[data-halo="blue"]`);
    await seen(a.page, `${pcard(woman)}[data-halo="pink"]`);
    t.step('Men and Women narrow the list');
    await chip('Show', 'Men').click();
    await seen(a.page, pcard(man));
    await unseen(a.page, pcard(woman));
    await chip('Show', 'Women').click();
    await seen(a.page, pcard(woman));
    await unseen(a.page, pcard(man));
    t.step('a hidden gender leaves Women, shows under Everyone without a halo');
    await woman.api('PATCH', '/me', { hide_gender: true });
    await unseen(a.page, pcard(woman));
    await chip('Show', 'Everyone').click();
    await seen(a.page, pcard(woman));
    await until(async () => (await a.page.locator(pcard(woman)).getAttribute('data-halo')) === null, 'the halo to go with the gender');
    t.step('A-Z orders by name, and a join takes its place');
    await chip('Order', 'A-Z').click();
    const late = await t.person({ label: 'Mid' });
    await seen(a.page, pcard(late));
    const ours = [man, woman, late];
    const order = async () => (await a.page.locator('.pcard').evaluateAll((els) => els.map((el) => el.dataset.person)))
      .filter((id) => ours.some((p) => String(p.user.id) === id));
    const want = [...ours].sort((x, y) => x.name.localeCompare(y.name, undefined, { sensitivity: 'base' })).map((p) => String(p.user.id));
    await until(async () => (await order()).join() === want.join(), 'the cards to be in A-Z order');
    t.step('Longest here goes back to arrival');
    await chip('Order', 'Longest here').click();
    await until(async () => (await order()).join() === ours.map((p) => String(p.user.id)).join(), 'the cards to be in arrival order');
  }),
];
