// How a test is declared and what it gets to work with.
//
//   export default [
//     test('report a room message', ['REPORT-1', 'REPORT-5'], async (t) => { ... }),
//   ];
//
// covers lists the plan's move ids (docs/test-plan.md) the test walks. An
// id may say how it was reached: 'DESK-4 (fake server)' or
// 'SESSION-2 (fake frame)'. opts.bug names a known open bug: the test
// asserts the right behaviour and is expected to fail until it is fixed.
// opts.background runs the test beside the others, for one that mostly
// waits (a letter takes a minute or two to arrive).

import { createPerson } from './browser.mjs';
import { apiFor, createBot, enterWithToken, showSide, signUpGuest, signUpMember, uniqueName } from './drift.mjs';

export function test(name, covers, run, opts = {}) {
  return {
    name, covers: covers.map(parseCover), run, timeout: opts.timeout ?? 60000, bug: opts.bug ?? null, background: !!opts.background,
  };
}

function parseCover(text) {
  const m = /^([A-Z]+-\d+)(?:\s+\((.+)\))?$/.exec(text);
  if (!m) throw new Error(`bad coverage id "${text}"`);
  return { id: m[1], via: m[2] || null };
}

// Each person gets their own /24, since sign-up limits count per network.
const RUN_OCTET = 20 + Math.floor(Math.random() * 200);
let personCount = 0;
const nextIP = () => {
  personCount++;
  return `10.${(RUN_OCTET + (personCount >> 8)) % 256}.${personCount % 256}.7`;
};

// createTestContext is the t a test receives. Everyone it makes is closed
// when the test ends, and their console errors fail the test.
export function createTestContext({ browser, base }) {
  const people = [];
  const bots = [];
  const steps = [];
  const t = {
    base,
    people,
    step(text) { steps.push(text); },
    steps,
    // person makes a test user. kind: 'visitor' (no card yet), 'guest' or
    // 'member'. enter: false makes the card but leaves the page blank.
    // tab is the tab to stand on once in: most tests talk in the Lounge,
    // so that is where they start; the app itself opens on Tonight.
    async person({ label, kind = 'guest', phone = false, card = {}, enter = true, tab = 'Lounge' } = {}) {
      const name = card.name ?? uniqueName(label.toLowerCase().replace(/[^a-z]/g, '').slice(0, 10) || 'p');
      const p = await createPerson(browser, { base, ip: nextIP(), label: `${label}(${name})`, phone });
      people.push(p);
      p.name = name;
      p.api = apiFor(base, p.ip);
      if (kind === 'visitor') return p;
      const made = kind === 'member'
        ? await signUpMember(base, p.ip, { ...card, name })
        : await signUpGuest(base, p.ip, { ...card, name });
      p.user = made.user;
      p.token = made.token;
      p.email = made.email;
      p.password = made.password;
      p.api = apiFor(base, p.ip, made.token);
      if (enter) {
        await enterWithToken(p.page, p.token);
        if (tab !== 'Tonight') await showSide(p.page, tab);
      }
      return p;
    },
    // bot makes a guest with a socket but no browser (see createBot).
    async bot(label) {
      const b = await createBot(base, nextIP(), uniqueName(label));
      bots.push(b);
      return b;
    },
    async closeAll() {
      for (const b of bots) b.close();
      for (const p of people) await p.close();
    },
    errors: () => people.flatMap((p) => p.errors),
  };
  return t;
}
