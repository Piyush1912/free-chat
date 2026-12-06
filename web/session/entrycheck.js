// Drift: the checks the enter card makes before it asks the server, and
// where a server refusal belongs. Pure, so the rules are unit tested
// (tools/e2e/unit/entrycheck.test.mjs) and the card only draws them.

import { asSentence } from '../core/words.js';

const EMAIL_SHAPE = /^[^@\s]+@[^@\s]+\.[^@\s]+$/;

// NAME_SHAPE is the server's name rule (internal/user/model.go): plain
// letters, digits, dots, underscores and hyphens, 2 to 32, no spaces.
const NAME_SHAPE = /^[A-Za-z0-9._-]{2,32}$/;

// FIELD_CHECKS are the rules per field, in screen order. Each returns the
// message to show, or '' when the value is fine.
const FIELD_CHECKS = {
  name: (d) => {
    const name = d.name.trim();
    if (name.length < 2) return 'Pick a name of 2 to 32 characters.';
    if (/\s/.test(name)) return 'No spaces in a name. Try _ or . instead.';
    return NAME_SHAPE.test(name) ? '' : 'Use only letters, numbers, dots, dashes and underscores.';
  },
  age: (d) => {
    if (!String(d.age).trim()) return 'Enter your age.';
    const age = Number(d.age);
    if (!Number.isInteger(age)) return 'Enter your age in whole years.';
    if (age < 18) return 'You must be 18 or older.';
    return age > 99 ? 'Enter an age up to 99.' : '';
  },
  gender: (d) => (d.gender ? '' : 'Pick who you are.'),
  email: (d) => (!d.email.trim() ? 'Enter your email.' : EMAIL_SHAPE.test(d.email.trim()) ? '' : 'That does not look like an email.'),
  password: (d, password) => (!password ? 'Enter your password.' : password.length < 8 && d.mode === 'join' ? 'Use at least 8 characters.' : ''),
  agree: (d) => (d.agreed ? '' : 'Tick the box to agree to the Terms of Service.'),
};

// MODE_FIELDS are the fields each tab of the card shows.
const MODE_FIELDS = {
  guest: ['name', 'age', 'gender', 'agree'],
  join: ['name', 'age', 'gender', 'email', 'password', 'agree'],
  signin: ['email', 'password'],
};

// cardProblems is every field that is not ready, as { field: message }.
export function cardProblems(d, password) {
  const problems = {};
  for (const field of MODE_FIELDS[d.mode]) {
    const message = FIELD_CHECKS[field](d, password);
    if (message) problems[field] = message;
  }
  return problems;
}

// SERVER_FIELDS sends a server refusal to the field it is about; the rest
// show above the button.
const SERVER_FIELDS = [
  [/\bcode\b/i, 'code'],
  [/name/i, 'name'],
  [/18|age/i, 'age'],
  [/email|gmail/i, 'email'],
  [/password must/i, 'password'],
  [/password is too common/i, 'password'],
];

// fieldForServerError is the field a server message is about, or ''.
export function fieldForServerError(message) {
  return SERVER_FIELDS.find(([pattern]) => pattern.test(message))?.[1] ?? '';
}

// PLAIN_SERVER_WORDS rewrites the server's terse refusals for people.
const PLAIN_SERVER_WORDS = { 'invalid credentials': 'Wrong email or password.' };

// serverMessage is a server refusal as a sentence a person reads.
export function serverMessage(message) {
  const text = String(message || '').trim();
  return asSentence(PLAIN_SERVER_WORDS[text.toLowerCase()] ?? text);
}
