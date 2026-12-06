import { test } from 'node:test';
import assert from 'node:assert/strict';
import { isOverdue, queueOrder } from '../../../web/desk/queue.js';

const at = (min) => new Date(Date.UTC(2026, 11, 6, 12, min)).toISOString();
const group = (name, ...reports) => Object.assign(reports.map(([reason, min]) => ({ reason, created_at: at(min) })), { name });

test('the most urgent reason first, then the longest waiting', () => {
  const spamOld = group('spam old', ['spam', 0]);
  const scamNew = group('scam new', ['scam', 30]);
  const mixed = group('spam + underage', ['spam', 40], ['underage', 50]);
  const nudity = group('nudity', ['nudity', 10]);
  const spamNewer = group('spam newer', ['spam', 20]);
  const order = queueOrder([spamOld, scamNew, mixed, nudity, spamNewer]).map((g) => g.name);
  assert.deepEqual(order, ['spam + underage', 'nudity', 'scam new', 'spam old', 'spam newer']);
});

test('overdue past one hour', () => {
  const g = group('g', ['spam', 0]);
  assert.equal(isOverdue(g, Date.parse(at(59))), false);
  assert.equal(isOverdue(g, Date.parse(at(61))), true);
});
