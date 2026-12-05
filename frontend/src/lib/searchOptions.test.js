// Unit tests for the SearchSelect search. Run with `npm run test:unit`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { matchOptions } from './searchOptions.js';

const uqcs = [
  { value: '', label: 'Not set (OTH)', keywords: 'none other' },
  { value: 'BOX', label: 'BOX · Box' },
  { value: 'KGS', label: 'KGS · Kilograms' },
  { value: 'GMS', label: 'GMS · Grammes' },
  { value: 'NOS', label: 'NOS · Numbers' },
  { value: 'PAC', label: 'PAC · Packs' },
];

test('empty search keeps every option in order', () => {
  assert.deepEqual(matchOptions(uqcs, '  '), uqcs);
});

test('search by code or by unit name, ignoring case', () => {
  assert.deepEqual(matchOptions(uqcs, 'kg').map((o) => o.value), ['KGS']);
  assert.deepEqual(matchOptions(uqcs, 'kilo').map((o) => o.value), ['KGS']);
  assert.deepEqual(matchOptions(uqcs, 'box').map((o) => o.value), ['BOX']);
  assert.deepEqual(matchOptions(uqcs, 'other').map((o) => o.value), ['']);
  assert.deepEqual(matchOptions(uqcs, 'xyz'), []);
});

test('codes starting with the text come first', () => {
  const list = [{ value: 'XAB', label: 'XAB · Pac thing' }, { value: 'PAC', label: 'PAC · Packs' }];
  assert.deepEqual(matchOptions(list, 'pac').map((o) => o.value), ['PAC', 'XAB']);
});

test('every word must match', () => {
  assert.deepEqual(matchOptions(uqcs, 'kgs kilo').map((o) => o.value), ['KGS']);
  assert.deepEqual(matchOptions(uqcs, 'kgs box'), []);
});
