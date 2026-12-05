// Unit tests for the checkout's option dropdowns. Run with `npm run test:unit`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { choose, dimensionsOf, firstSelection, valueLabel, valueState, variantFor } from './variantPicker.js';

const v = (id, size, colour, stock = 5) => ({ id, attributes: { size, colour }, Inventories: [{ qty: stock }] });
const shirt = {
  variantDims: [
    { key: 'size', label: 'Size', choices: ['S', 'M', 'L', 'XL'] },
    { key: 'colour', label: 'Colour', choices: [] },
  ],
  ProductVariants: [v(1, 'L', 'Blue'), v(2, 'M', 'Red', 0), v(3, 'M', 'Blue'), v(4, 'S', 'Red'), v(5, 'L', 'Red')],
};
const canAdd = (x) => x.Inventories[0].qty > 0;

test('dimensions come from variantDims, values in the shop order', () => {
  const dims = dimensionsOf(shirt);
  assert.deepEqual(dims.map((d) => d.label), ['Size', 'Colour']);
  assert.deepEqual(dims[0].values, ['S', 'M', 'L']);
  assert.deepEqual(dims[1].values, ['Blue', 'Red']);
});

test('older products: dimensions from shared attribute names', () => {
  const p = { ProductVariants: [{ id: 1, attributes: { Color: 'Red' } }, { id: 2, attributes: { Color: 'Green' } }] };
  const dims = dimensionsOf(p);
  assert.deepEqual(dims.map((d) => [d.key, d.label, d.values]), [['Color', 'Color', ['Red', 'Green']]]);
});

test('no dimensions when variants cannot be told apart', () => {
  assert.equal(dimensionsOf({ ProductVariants: [{ id: 1, attributes: {} }, { id: 2, attributes: {} }] }), null);
  assert.equal(dimensionsOf({ ProductVariants: [{ id: 1, attributes: { c: 'Red' } }, { id: 2, attributes: { c: 'Red' } }] }), null);
  assert.equal(dimensionsOf({ ProductVariants: [{ id: 1, attributes: { c: 'Red' } }, { id: 2, attributes: {} }] }), null);
  assert.equal(dimensionsOf({ ProductVariants: [{ id: 1, attributes: { c: 'Red' } }] }), null, 'one option: no choice');
});

test('starts on the first option that can be added', () => {
  const dims = dimensionsOf(shirt);
  assert.deepEqual(firstSelection(shirt, dims, canAdd), { size: 'L', colour: 'Blue' });
  const allOut = { ...shirt, ProductVariants: shirt.ProductVariants.map((x) => ({ ...x, Inventories: [{ qty: 0 }] })) };
  assert.deepEqual(firstSelection(allOut, dims, canAdd), { size: 'L', colour: 'Blue' });
});

test('changing a value keeps a real option', () => {
  const dims = dimensionsOf(shirt);
  const sel = { size: 'L', colour: 'Blue' };
  assert.deepEqual(choose(shirt, dims, sel, 'colour', 'Red', canAdd), { size: 'L', colour: 'Red' });
  // S comes only in Red: the colour follows.
  assert.deepEqual(choose(shirt, dims, sel, 'size', 'S', canAdd), { size: 'S', colour: 'Red' });
  assert.equal(variantFor(shirt, dims, { size: 'M', colour: 'Blue' }).id, 3);
  assert.equal(variantFor(shirt, dims, { size: 'S', colour: 'Blue' }), null);
});

test('value states: ok, full and other', () => {
  const dims = dimensionsOf(shirt);
  const sel = { size: 'M', colour: 'Blue' };
  assert.equal(valueState(shirt, dims, sel, 'colour', 'Blue', canAdd), 'ok');
  assert.equal(valueState(shirt, dims, sel, 'colour', 'Red', canAdd), 'full');
  assert.equal(valueState(shirt, dims, sel, 'size', 'S', canAdd), 'other');
});

test('a prefix reads before the value', () => {
  assert.equal(valueLabel({ prefix: 'UK' }, '8'), 'UK 8');
  assert.equal(valueLabel({ prefix: '' }, 'M'), 'M');
});
