// Unit tests for the storefront's prices and options. Run with `npm run test:unit`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { optionLabel, optionText, percentOff, shortStoreName, toneOf, variantPrice, wasPrice } from './storefront.js';

const product = (over = {}) => ({
  price: 500, finalPrice: 500, mrp: 600, hasDiscount: false, discountType: null, discountValue: 0, taxType: 'Inclusive',
  variants: [
    { id: 1, price: 500, mrp: 600, sku: 'A', attributes: { size: 'M', colour: 'Blue' } },
    { id: 2, price: 450, mrp: 600, sku: 'B', attributes: { size: 'S', colour: 'Blue' } },
  ],
  ...over,
});

test('no discount: each variant has its own price', () => {
  const p = product();
  assert.equal(variantPrice(p, p.variants[0]), 500);
  assert.equal(variantPrice(p, p.variants[1]), 450);
  assert.equal(variantPrice(p), 500);
});

test('the discount applies to every variant, never below zero', () => {
  const pct = product({ hasDiscount: true, discountType: 'Percentage', discountValue: 10, finalPrice: 450 });
  assert.equal(variantPrice(pct, pct.variants[0]), 450);
  assert.equal(variantPrice(pct, pct.variants[1]), 405);
  const fixed = product({ hasDiscount: true, discountType: 'Fixed', discountValue: 480, finalPrice: 20 });
  assert.equal(variantPrice(fixed, fixed.variants[1]), 0);
});

test('crossed-out price: only the price before a real discount', () => {
  const off = product({ hasDiscount: true, discountType: 'Fixed', discountValue: 50, finalPrice: 450 });
  assert.equal(wasPrice(off), 500);
  assert.equal(wasPrice(off, off.variants[1]), 450);
});

test('the MRP is never a discount: it can be for a whole strip', () => {
  const vitaminC = product({ price: 1.66, finalPrice: 1.66, mrp: 25, variants: [{ id: 1, price: 1.66, mrp: 25 }] });
  assert.equal(wasPrice(vitaminC), null);
});

test('percent off is rounded down', () => {
  assert.equal(percentOff(599, 499), 16);
  assert.equal(percentOff(null, 499), 0);
  assert.equal(percentOff(499, 499), 0);
});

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
