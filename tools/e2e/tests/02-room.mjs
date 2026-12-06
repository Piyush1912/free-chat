// The room: lines, the feed while reading back, @mentions, the limits on
// sending, a dropped socket, and a second tab.

import { assert, clearToasts, never, seen, toastSeen, unseen, until } from '../lib/check.mjs';
import {
  cardOf, deliverFrame, dialogOpen, dropSocket, fakeSocketDown, helloCount, leaveDrift, said, sayInRoom, sendRaw, showSide,
  signUpGuest, waitLive,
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
    'MENTION-7', 'MENTION-8', 'PEOPLE-7', 'PERSON-1', 'PERSON-7', 'SCREEN-7', 'ROOM-1', 'ROOM-12',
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
    t.step('the Lounge is the main room, words only');
    await seen(a.page, '#room-head', { text: 'Lounge' });
    for (const sel of ['.pane.main .share-btn', '.pane.main input[type=file]', '.pane.main .voice-btn']) {
      assert(!(await a.page.locator(sel).count()), `the Lounge composer has ${sel}`);
    }
    t.step('a person sheet opens from their card and closes on Escape');
    await cardOf(b.page, a.user.id);
    await b.page.click(`[data-key="card-${a.user.id}"]`);
    await dialogOpen(b.page, a.name);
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
    await fakeSocketDown(a.page);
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

  test('room: a tab back in view checks its socket; a dead one reconnects', ['CONN-18', 'CONN-19'], async (t) => {
    const a = await t.person({ label: 'Ivo' });
    // setHidden fakes the tab going out of view and back, as a phone does
    // when the screen locks.
    const setHidden = (hidden) => a.page.evaluate((h) => {
      Object.defineProperty(document, 'hidden', { configurable: true, get: () => h });
      document.dispatchEvent(new Event('visibilitychange'));
    }, hidden);
    const hellos = await helloCount(a.page);
    t.step('a live socket answers: no reconnect');
    await setHidden(true);
    await setHidden(false);
    await never(async () => (await helloCount(a.page)) !== hellos, 'a live socket reconnected', 6500);
    t.step('a socket that died without closing (frames go nowhere) is closed and replaced');
    await setHidden(true);
    await a.page.evaluate(() => {
      const ws = window.__e2e.sockets.at(-1);
      ws.send = () => {}; // nothing reaches the server, as on a dead network path
    });
    await setHidden(false);
    await waitLive(a.page, hellos);
    await sayInRoom(a.page, said('back after the screen lock'));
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
    await leaveDrift(a.page);
    await seen(a.page, 'form.make-card .error-text', { text: 'You left the room.' });
    await unseen(a.page, bar);
  }),

  test('room: Leave right after a drop stops the retries', ['CONN-9'], async (t) => {
    const a = await t.person({ label: 'Mo' });
    a.expectHttpError('/ws');
    for (const path of ['/me', '/auth/logout', '/auth/challenge', '/avatar/']) a.expectHttpError(path);
    await a.ctx.setOffline(true);
    await dropSocket(a.page);
    await leaveDrift(a.page);
    await seen(a.page, 'form.make-card .error-text', { text: 'You left the room.' });
    const sockets = await a.page.evaluate(() => window.__e2e.sockets.length);
    await never(async () => (await a.page.evaluate(() => window.__e2e.sockets.length)) > sockets, 'a retry after Leave', 1500);
    await never(() => a.page.locator('#offline').count(), 'the offline bar after Leave', 300);
  }),

  test('room: a message typed while the socket is down is kept', ['COMPOSER-3'], async (t) => {
    const a = await t.person({ label: 'Ivy' });
    await fakeSocketDown(a.page);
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
    await leaveDrift(a.page);
    await seen(a.page, 'form.make-card .error-text', { text: 'You left the room.' });
    await seen(tab2, 'form.make-card .error-text', { text: 'You left the room.' });
  }),

  test('room: Tonight fills and empties; a person who left', [
    'PEOPLE-1', 'PEOPLE-3', 'PEOPLE-4', 'PEOPLE-6', 'PEOPLE-18', 'PERSON-2', 'PERSON-6',
  ], async (t) => {
    const a = await t.person({ label: 'Mel', tab: 'Tonight' });
    const others = () => a.page.locator('#side .pcard').count();
    await until(async () => (await others()) === 0, 'an empty room', 15000);
    await seen(a.page, '.people.tonight .empty', { text: 'Nobody else is up right now.' });
    await seen(a.page, '#here-count', { text: '1 here now' });
    t.step('someone joins while Tonight is hidden');
    await showSide(a.page, 'Chats');
    const b = await t.person({ label: 'Nat' });
    await sayInRoom(b.page, said('nat was here'));
    await showSide(a.page, 'Tonight');
    await seen(a.page, `[data-key="knock-${b.user.id}"]`);
    await seen(a.page, '#here-count', { text: '2 here now' });
    t.step('Knock from their card sheet');
    await a.page.click(`[data-key="card-${b.user.id}"]`);
    await a.page.locator('dialog[open] .btn.primary', { hasText: 'Knock' }).click();
    await seen(a.page, `.convo[data-peer="${b.user.id}"][data-phase="none"]`);
    await showSide(a.page, 'Tonight');
    t.step('they leave: the card goes, Tonight is empty, their name says they left');
    await b.page.close();
    await unseen(a.page, `[data-key="knock-${b.user.id}"]`);
    await seen(a.page, '.people.tonight .empty');
    await showSide(a.page, 'Lounge');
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

  test('people: newest first; women only; "Nobody right now" leaves Tonight', [
    'PEOPLE-2', 'PEOPLE-5', 'PEOPLE-10', 'PEOPLE-13', 'REACH-7', 'PERSON-9',
  ], async (t) => {
    const a = await t.person({ label: 'Una', card: { gender: 'male' }, tab: 'Tonight' });
    const w1 = await t.person({ label: 'Wil', card: { gender: 'female' }, tab: 'Tonight' });
    const w2 = await t.person({ label: 'Wyn', card: { gender: 'female' } });
    const pcard = (p) => `.pcard[data-person="${p.user.id}"]`;
    await seen(a.page, pcard(w2));
    t.step('the newest is first');
    const order = async () => (await a.page.locator('.pcard').evaluateAll((els) => els.map((el) => el.dataset.person)))
      .filter((id) => id === String(w1.user.id) || id === String(w2.user.id));
    await until(async () => (await order()).join() === [w2.user.id, w1.user.id].join(), 'the newest card first');
    t.step('only women: off for a man with the reason, on for a woman');
    await w2.api('PATCH', '/me', { knocks_from: 'women' });
    await seen(a.page, `[data-key="knock-${w2.user.id}"][disabled]`, { text: 'Takes knocks from women' });
    await seen(w1.page, `[data-key="knock-${w2.user.id}"]:not([disabled])`, { text: 'Knock' });
    await a.page.click(`[data-key="card-${w2.user.id}"]`);
    await seen(a.page, 'dialog[open] button[disabled]', { text: 'Takes knocks from women' });
    await a.page.keyboard.press('Escape');
    t.step('the server refuses a man\'s knock anyway');
    await sendRaw(a.page, { type: 'dm', to: w2.user.id, content: 'hello there' });
    await toastSeen(a.page, 'they only take knocks from women');
    t.step('"Nobody right now" takes her off Tonight');
    await w1.api('PATCH', '/me', { knocks_from: 'nobody' });
    await unseen(a.page, pcard(w1));
    await w1.api('PATCH', '/me', { knocks_from: 'anyone' });
    await seen(a.page, pcard(w1));
  }),
];
