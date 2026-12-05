// Unit tests for the product date rules. Run with `npm run test:unit`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { dateProblems, laterOf, nextDay } from './productDates.js';

const today = '2026-12-05';

test('manufacturing date may not be in the future', () => {
  assert.match(dateProblems({ manufacturedDate: '2026-12-06', today, isNew: true }).manufacturedDate, /future/);
  assert.equal(dateProblems({ manufacturedDate: today, today, isNew: true }).manufacturedDate, '');
});

test('expiry must be after the manufacturing date', () => {
  assert.match(dateProblems({ manufacturedDate: '2026-01-10', expiryDate: '2026-01-10', today, isNew: false }).expiryDate, /after the manufacturing/);
  assert.match(dateProblems({ manufacturedDate: '2026-01-10', expiryDate: '2026-01-09', today, isNew: false }).expiryDate, /after the manufacturing/);
  assert.equal(dateProblems({ manufacturedDate: '2026-01-10', expiryDate: '2027-01-10', today, isNew: true }).expiryDate, '');
});

test('past expiry: refused for a new product, a warning on an edit', () => {
  const add = dateProblems({ expiryDate: '2026-12-04', today, isNew: true });
  assert.match(add.expiryDate, /already passed/);
  assert.equal(add.expiryWarning, '');
  const edit = dateProblems({ expiryDate: '2026-12-04', today, isNew: false });
  assert.equal(edit.expiryDate, '');
  assert.match(edit.expiryWarning, /already passed/);
  assert.equal(dateProblems({ expiryDate: today, today, isNew: true }).expiryDate, '', 'expiring today is not expired yet');
});

test('no dates, no problems', () => {
  assert.deepEqual(dateProblems({ today, isNew: true }), { manufacturedDate: '', expiryDate: '', expiryWarning: '' });
});

test('nextDay and laterOf', () => {
  assert.equal(nextDay('2026-12-31'), '2027-01-01');
  assert.equal(nextDay('2028-02-28'), '2028-02-29');
  assert.equal(nextDay(''), '');
  assert.equal(laterOf('2026-01-02', '2026-01-01'), '2026-01-02');
  assert.equal(laterOf('', today), today);
  assert.equal(laterOf('', ''), '');
});
