// The enter card's own checks and where server refusals go
// (web/session/entrycheck.js).

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { cardProblems, fieldForServerError, serverMessage } from '../../../web/session/entrycheck.js';

const guest = (over) => ({ mode: 'guest', name: 'Nova_12', age: '25', gender: 'female', email: '', agreed: true, ...over });

test('a filled guest card has no problems', () => {
  assert.deepEqual(cardProblems(guest(), ''), {});
});

test('an empty guest card names every missing field, in screen order', () => {
  const problems = cardProblems(guest({ name: ' ', age: '', gender: '', agreed: false }), '');
  assert.deepEqual(Object.keys(problems), ['name', 'age', 'gender', 'agree']);
});

test('a name is 2 to 32 letters, numbers, dots, dashes or underscores, no spaces', () => {
  for (const ok of ['ab', 'Nova_12', 'ravi.k-99', 'x'.repeat(32), '  padded  ']) assert.equal(cardProblems(guest({ name: ok })).name, undefined, ok);
  assert.equal(cardProblems(guest({ name: 'a' })).name, 'Pick a name of 2 to 32 characters.');
  assert.equal(cardProblems(guest({ name: 'Nova 12' })).name, 'No spaces in a name. Try _ or . instead.');
  for (const bad of ['ravi@home', 'राहुल', 'x'.repeat(33), 'a!']) assert.equal(cardProblems(guest({ name: bad })).name, 'Use only letters, numbers, dots, dashes and underscores.', bad);
});

test('age must be a whole number from 18 to 99', () => {
  assert.equal(cardProblems(guest({ age: '17' })).age, 'You must be 18 or older.');
  assert.equal(cardProblems(guest({ age: '120' })).age, 'Enter an age up to 99.');
  assert.equal(cardProblems(guest({ age: '20.5' })).age, 'Enter your age in whole years.');
  assert.equal(cardProblems(guest({ age: '18' })).age, undefined);
});

test('a new account needs an email and a password of 8 or more', () => {
  const join = guest({ mode: 'join', email: 'nova' });
  assert.deepEqual(cardProblems(join, 'short'), { email: 'That does not look like an email.', password: 'Use at least 8 characters.' });
  assert.deepEqual(cardProblems({ ...join, email: 'nova@gmail.com' }, 'long enough'), {});
});

test('sign in checks only email and password, and any length of password', () => {
  assert.deepEqual(cardProblems({ mode: 'signin', email: '', name: '', age: '', gender: '', agreed: false }, ''), { email: 'Enter your email.', password: 'Enter your password.' });
  assert.deepEqual(cardProblems({ mode: 'signin', email: 'a@gmail.com' }, 'x'), {});
});

test('server refusals go under the field they are about', () => {
  assert.equal(fieldForServerError('name must be 2-32 letters or numbers'), 'name');
  assert.equal(fieldForServerError('you must be 18 or older'), 'age');
  assert.equal(fieldForServerError('that code is wrong or already used; wait for the next one'), 'code');
  assert.equal(fieldForServerError('use an email from Gmail, Outlook, Yahoo, iCloud or AOL'), 'email');
  assert.equal(fieldForServerError('email already registered'), 'email');
  assert.equal(fieldForServerError('password must be 8-72 bytes'), 'password');
  assert.equal(fieldForServerError('invalid credentials'), '');
  assert.equal(fieldForServerError('too many sign-in attempts, try again in a few minutes'), '');
});

test('server words read as plain sentences', () => {
  assert.equal(serverMessage('invalid credentials'), 'Wrong email or password.');
  assert.equal(serverMessage('you must be 18 or older'), 'You must be 18 or older.');
});
