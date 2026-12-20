import { test } from 'node:test';
import assert from 'node:assert/strict';
import { splitProblem, splitTotals, toPayments } from './splitPayment.js';

const row = (method, amount, extra = {}) => ({ method, name: method, amount, reference: '', received: '', ...extra });

test('two methods that add up', () => {
  const rows = [row('cash', '300'), row('upi', '300', { reference: ' txn-1 ' })];
  assert.deepEqual(splitTotals(600, rows), { paid: 600, account: 0, left: 0 });
  assert.equal(splitProblem(600, rows), '');
  assert.deepEqual(toPayments(rows), [
    { method: 'cash', amount: 300 },
    { method: 'upi', amount: 300, reference: 'txn-1' },
  ]);
});

test('paise do not drift', () => {
  assert.equal(splitTotals(0.3, [row('cash', '0.1'), row('upi', '0.2')]).left, 0);
  assert.equal(splitTotals(142.19, [row('cash', '100')]).left, 42.19);
});

test('what stops a split', () => {
  assert.match(splitProblem(600, []), /Choose/);
  assert.match(splitProblem(600, [row('cash', '')]), /Enter the cash amount/);
  assert.equal(splitProblem(600, [row('cash', '200')]), '400 is still to pay.');
  assert.equal(splitProblem(600, [row('cash', '650')]), 'The payments are 50 more than the total.');
  assert.match(splitProblem(600, [row('cash', '600', { received: '500' })]), /less than/);
  assert.match(splitProblem(600, [row('store_credit', '600')], { storeCredit: 100 }), /Only 100/);
});

test('the rest goes on account', () => {
  const rows = [row('credit', ''), row('cash', '200', { received: '500' })];
  assert.deepEqual(splitTotals(600, rows), { paid: 200, account: 400, left: 0 });
  assert.equal(splitProblem(600, rows), '');
  assert.deepEqual(toPayments(rows), [{ method: 'cash', amount: 200, tendered: 500 }, { method: 'credit' }]);
  assert.match(splitProblem(600, [row('cash', '600'), row('credit', '')]), /Nothing is left/);
});
