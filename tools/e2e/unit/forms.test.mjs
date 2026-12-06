// The FORM machine every form follows (web/core/forms.js), as pure data:
// each listed move lands where docs/design/form-states.md says, and moves
// nobody designed are refused.

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { FORM, isFormLocked } from '../../../web/core/forms.js';

const next = (state, event) => FORM[state]?.[event] ?? null;

test('the happy path: fill in, send, done', () => {
  assert.equal(next('editing', 'send'), 'sending');
  assert.equal(next('sending', 'done'), 'done');
});

test('a wrong field stops the form before anything is sent', () => {
  assert.equal(next('editing', 'invalid'), 'invalid');
  assert.equal(next('invalid', 'invalid'), 'invalid');
  assert.equal(next('invalid', 'edit'), 'editing');
  assert.equal(next('invalid', 'send'), 'sending');
});

test('a server refusal can be fixed and sent again', () => {
  assert.equal(next('sending', 'refused'), 'refused');
  assert.equal(next('refused', 'edit'), 'editing');
  assert.equal(next('refused', 'send'), 'sending');
  assert.equal(next('refused', 'invalid'), 'invalid');
});

test('while sending, nothing but the answer moves the form', () => {
  for (const event of ['send', 'edit', 'invalid']) assert.equal(next('sending', event), null, `sending + ${event}`);
  assert.equal(isFormLocked('sending'), true);
  for (const state of ['editing', 'invalid', 'refused', 'done']) assert.equal(isFormLocked(state), false, state);
});

test('an answer with no request out is refused', () => {
  for (const state of ['editing', 'invalid', 'refused', 'done']) {
    assert.equal(next(state, 'done'), null, `${state} + done`);
    assert.equal(next(state, 'refused'), null, `${state} + refused`);
  }
});

test('every state has a way out, and every move lands on a known state', () => {
  for (const [state, moves] of Object.entries(FORM)) {
    assert.ok(Object.keys(moves).length > 0, `${state} is a dead end`);
    for (const to of Object.values(moves)) assert.ok(to in FORM, `${state} goes to unknown ${to}`);
  }
});
