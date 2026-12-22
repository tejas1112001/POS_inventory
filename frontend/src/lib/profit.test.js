// Unit tests for the Profit & loss helpers. Run with `npm run test:unit`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { categoryChoices, expenseBody, filterRows, marginText, periodPresets, presetOf, sign, sortRows } from './profit.js';

test('period presets follow the calendar and the April financial year', () => {
  const p = Object.fromEntries(periodPresets('2026-12-21').map((x) => [x.value, [x.from, x.to]]));
  assert.deepEqual(p.today, ['2026-12-21', '2026-12-21']);
  assert.deepEqual(p.month, ['2026-12-01', '2026-12-21']);
  assert.deepEqual(p['last-month'], ['2026-11-01', '2026-11-30']);
  assert.deepEqual(p['30d'], ['2026-11-22', '2026-12-21']);
  assert.deepEqual(p.fy, ['2026-04-01', '2026-12-21']);
  const jan = Object.fromEntries(periodPresets('2027-01-05').map((x) => [x.value, [x.from, x.to]]));
  assert.deepEqual(jan['last-month'], ['2026-12-01', '2026-12-31'], 'crosses the year');
  assert.deepEqual(jan.fy, ['2026-04-01', '2027-01-05'], 'January belongs to the year that began in April');
  const mar = Object.fromEntries(periodPresets('2028-03-01').map((x) => [x.value, [x.from, x.to]]));
  assert.deepEqual(mar['last-month'], ['2028-02-01', '2028-02-29'], 'leap year');
});

test('presetOf names the matching preset or none', () => {
  const ps = periodPresets('2026-12-21');
  assert.equal(presetOf(ps, '2026-12-01', '2026-12-21'), 'month');
  assert.equal(presetOf(ps, '2026-12-02', '2026-12-21'), '');
});

test('expense categories: usual ones first, own ones once', () => {
  const c = categoryChoices(['rent', 'Tea & snacks', ' Tea & snacks ', '']);
  assert.equal(c[0], 'Rent');
  assert.equal(c.filter((x) => x.toLowerCase() === 'rent').length, 1);
  assert.equal(c.filter((x) => x === 'Tea & snacks').length, 1);
});

test('breakdown rows sort and filter', () => {
  const rows = [
    { name: 'Bread', revenue: '100', profit: '20', margin: '20', netQty: '10', sku: 'BR-1', category: 'Bakery' },
    { name: 'Apples', revenue: '300', profit: '-5', margin: '-1.7', netQty: '3', sku: 'AP-1', category: 'Fruit' },
    { name: 'Cake', revenue: '0', profit: '0', margin: null, netQty: '0', sku: 'CK-1', category: 'Bakery' },
  ];
  assert.deepEqual(sortRows(rows, 'revenue').map((r) => r.name), ['Apples', 'Bread', 'Cake']);
  assert.deepEqual(sortRows(rows, 'profit').map((r) => r.name), ['Bread', 'Cake', 'Apples']);
  assert.deepEqual(sortRows(rows, 'loss').map((r) => r.name), ['Apples', 'Cake', 'Bread']);
  assert.deepEqual(sortRows(rows, 'margin').map((r) => r.name), ['Bread', 'Apples', 'Cake'], 'no margin last');
  assert.deepEqual(sortRows(rows, 'name').map((r) => r.name), ['Apples', 'Bread', 'Cake']);
  assert.equal(rows[0].name, 'Bread', 'the input is not changed');
  assert.deepEqual(filterRows(rows, 'bakery').map((r) => r.name), ['Bread', 'Cake']);
  assert.deepEqual(filterRows(rows, ' ap-1 ').map((r) => r.name), ['Apples']);
  assert.equal(filterRows(rows, '').length, 3);
});

test('margin and sign texts', () => {
  assert.equal(marginText(null), '—');
  assert.equal(marginText('58.5'), '58.5 %');
  assert.equal(sign('0.001'), 0);
  assert.equal(sign('-3'), -1);
  assert.equal(sign(12), 1);
});

test('expense body from the form', () => {
  assert.deepEqual(expenseBody({ date: '2026-12-21', category: ' Rent ', amount: '1500.5', storeId: '', note: ' Dec ' }), {
    date: '2026-12-21',
    category: 'Rent',
    amount: 1500.5,
    storeId: null,
    note: 'Dec',
  });
  assert.equal(expenseBody({ storeId: '3' }).storeId, 3);
});
