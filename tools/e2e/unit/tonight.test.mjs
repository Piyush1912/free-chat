// Unit tests for who Tonight lists (web/room/tonight.js). Pure functions,
// so they run without a server: node --test tools/e2e/unit
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { QUIET, busyHours, hereCount, inOrder, localHour, tonightList, whereIAm } from '../../../web/room/tonight.js';

const person = (id, over = {}) => ({ id, online_since: id, country: 'GB', city: 'London', ...over });
const never = () => false;
const ids = (cards) => cards.map((c) => c.id);
const london = whereIAm([{ name: 'London' }, { name: 'United Kingdom' }], 'GB');

test('newest first, people who turn me away last', () => {
  const cards = [person(1), person(2, { knocks_from: 'members' }), person(3)];
  assert.deepEqual(ids(inOrder(cards, (c) => c.knocks_from === 'members')), [3, 1, 2]);
});

test('one place is the country alone', () => {
  assert.deepEqual(whereIAm([{ name: 'India' }], 'IN'), { city: '', countryName: 'India', country: 'IN' });
});

test('a busy city shows only the city', () => {
  const cards = Array.from({ length: QUIET }, (_, i) => person(i + 1)).concat(person(99, { city: 'Leeds' }));
  const { place, sections } = tonightList(cards, london, { isRefused: never, showHidden: false });
  assert.equal(place, 'London');
  assert.deepEqual(sections.map((s) => s.key), ['city']);
  assert.equal(sections[0].people.length, QUIET);
});

test('a quiet city adds the country below it', () => {
  const cards = [person(1), person(2, { city: 'Leeds' }), person(3, { city: 'Paris', country: 'FR' })];
  const { sections } = tonightList(cards, london, { isRefused: never, showHidden: false });
  assert.deepEqual(sections.map((s) => [s.key, ids(s.people)]), [['city', [1]], ['country', [2]]]);
});

test('nobody near shows everyone online', () => {
  const cards = [person(3, { city: 'Paris', country: 'FR' })];
  const { sections } = tonightList(cards, london, { isRefused: never, showHidden: false });
  assert.deepEqual(sections.map((s) => [s.key, s.people.length]), [['city', 0], ['all', 1]]);
});

test('"Nobody right now" is off Tonight, except for staff', () => {
  const cards = [person(1, { knocks_from: 'nobody' }), person(2)];
  const listed = (showHidden) => ids(tonightList(cards, london, { isRefused: never, showHidden }).sections[0].people);
  assert.deepEqual(listed(false), [2]);
  assert.deepEqual(listed(true), [2, 1]);
});

test('cards without a city make the country the place', () => {
  const cards = [person(1, { city: undefined }), person(2, { city: undefined, country: 'FR' })];
  const { place, sections } = tonightList(cards, london, { isRefused: never, showHidden: false });
  assert.equal(place, 'United Kingdom');
  assert.deepEqual(ids(sections[0].people), [1]);
});

test('here now counts the place and me, without the people who hid', () => {
  const cards = [person(1), person(2, { knocks_from: 'nobody' }), person(3, { city: 'Leeds' })];
  assert.equal(hereCount(cards, london, false), 2);
  assert.equal(hereCount(cards, london, true), 3);
  assert.equal(hereCount(cards, whereIAm([], ''), false), 4);
});

test('busy hours name the place and the window, or nothing', () => {
  const places = [{ id: 7, name: 'London' }, { id: 3, name: 'United Kingdom' }];
  const now = Date.UTC(2026, 11, 5, 12);
  const busy = busyHours({ place_id: 7, from_utc: 21, to_utc: 1 }, places, now, 'en-GB');
  assert.equal(busy.place, 'London');
  assert.equal(busy.from, localHour(21, now, 'en-GB'));
  assert.equal(busyHours(null, places, now), null);
  assert.equal(busyHours({ place_id: 99, from_utc: 1, to_utc: 5 }, places, now), null);
});
