// Unit tests for the storefront's options and names. Run with `npm run test:unit`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { optionLabel, optionText, shortStoreName, toneOf } from './storefront.js';

test('option names', () => {
  assert.equal(optionText({ attributes: { size: 'M', colour: 'Blue' }, sku: 'X' }), 'M / Blue');
  assert.equal(optionText({ attributes: {}, sku: 'X' }), 'X');
  assert.equal(optionLabel('sleeve_length'), 'Sleeve length');
});

test('a text always gets the same tile colour', () => {
  assert.equal(toneOf('First Aid', 5), toneOf('First Aid', 5));
  assert.ok(toneOf('', 5) < 5);
});

test('store names drop the business name the header already shows', () => {
  assert.equal(shortStoreName('Minto Mart Koramangala', 'Minto Mart'), 'Koramangala');
  assert.equal(shortStoreName('Minto Mart - Pune', 'minto mart'), 'Pune');
  assert.equal(shortStoreName('Main Store', 'Minto Mart'), 'Main Store');
  assert.equal(shortStoreName('Minto Mart', 'Minto Mart'), 'Minto Mart');
  assert.equal(shortStoreName('Minto Martin Road', 'Minto Mart'), 'Minto Martin Road');
});
