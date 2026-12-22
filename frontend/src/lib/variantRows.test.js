import test from 'node:test';
import assert from 'node:assert/strict';
import { alertOnlyInventories, attrColumns, canRemove, newRow, rowsFromProduct, rowsProblems, variantsPayload } from './variantRows.js';

const product = {
  productType: 'variable',
  ProductVariants: [
    { id: 11, sku: 'TS-M-RED', itemBarcode: '890001', price: 499, cost: 250, mrp: 599, weight: 0, attributes: { Color: 'Red', Size: 'M' },
      Inventories: [{ store_id: 1, qty: 5, quantityAlert: 2 }, { store_id: 2, qty: 0, quantityAlert: 0 }] },
    { id: 12, sku: 'TS-L-RED', itemBarcode: null, price: 499, cost: 250, mrp: null, weight: 0, attributes: { Color: 'Red', Size: 'L' },
      Inventories: [{ store_id: 1, qty: 0, quantityAlert: 1 }] },
  ],
};

test('columns: the names the variants use, Size/Colour added only when missing', () => {
  assert.deepEqual(attrColumns(product), ['Size', 'Color']);
  assert.deepEqual(attrColumns({ ProductVariants: [{ attributes: { Colour: 'Red', Size: 'M' } }] }), ['Size', 'Colour']);
  assert.deepEqual(attrColumns({ ProductVariants: [{ attributes: { Material: 'Silk' } }] }), ['Size', 'Colour', 'Material']);
  assert.deepEqual(attrColumns({ ProductVariants: [] }), ['Size', 'Colour']);
  assert.deepEqual(attrColumns({ variantDims: ['size', 'colour'], ProductVariants: [{ attributes: { size: 'M' } }] }), ['size', 'colour']);
});

test('existing variants never send stock: an unchanged save sends no stock rows at all', () => {
  const rows = rowsFromProduct(product);
  const out = variantsPayload(rows, '1');
  assert.equal(out.length, 2);
  for (const v of out) {
    assert.deepEqual(v.inventories, []);
    assert.equal('qty' in v, false);
  }
  assert.equal(out[0].id, 11);
  assert.deepEqual(out[0].attributes, { Color: 'Red', Size: 'M' });
  assert.equal(out[1].mrp, null);
});

test('a changed alert is sent without qty, so the server keeps the stock', () => {
  const rows = rowsFromProduct(product);
  rows[0].alerts['1'] = '4';
  const out = variantsPayload(rows, '1');
  assert.deepEqual(out[0].inventories, [{ storeId: 1, quantityAlert: 4 }]);
});

test('edits to price, purchase price, SKU, barcode and size/colour are sent', () => {
  const rows = rowsFromProduct(product);
  Object.assign(rows[1], { sku: ' TS-L-MAROON ', itemBarcode: '890002', price: '549', cost: '260', mrp: '649' });
  rows[1].attrs.Color = 'Maroon';
  rows[1].attrs.Size = '';
  const v = variantsPayload(rows, '1')[1];
  assert.equal(v.sku, 'TS-L-MAROON');
  assert.equal(v.itemBarcode, '890002');
  assert.equal(v.price, 549);
  assert.equal(v.cost, 260);
  assert.equal(v.mrp, 649);
  assert.deepEqual(v.attributes, { Color: 'Maroon' }, 'a cleared value is left out');
});

test('a new variant sends its opening stock for the chosen store; removed rows are left out', () => {
  const rows = rowsFromProduct(product);
  const added = newRow(rows[1]);
  assert.equal(added.price, '499', 'prices copied from the row above');
  Object.assign(added, { sku: 'TS-XL-RED', openingQty: '6', attrs: { Color: 'Red', Size: 'XL' } });
  rows[1].removed = true;
  const out = variantsPayload([...rows, added], '2');
  assert.deepEqual(out.map((v) => v.sku), ['TS-M-RED', 'TS-XL-RED']);
  assert.equal(out[1].id, undefined);
  assert.deepEqual(out[1].inventories, [{ storeId: 2, qty: 6, quantityAlert: 0 }]);
});

test('a variant with stock, or the last one, cannot be removed', () => {
  const rows = rowsFromProduct(product);
  assert.equal(canRemove(rows[0], rows).ok, false);
  assert.match(canRemove(rows[0], rows).why, /Stock Adjustments/);
  assert.equal(canRemove(rows[1], rows).ok, true);
  rows[1].removed = true;
  const only = [{ ...rows[1], removed: false }];
  assert.equal(canRemove(only[0], only).ok, false);
});

test('problems: duplicate SKU, barcode and size/colour, missing price, part stock', () => {
  const columns = attrColumns(product);
  const rows = rowsFromProduct(product);
  const a = Object.assign(newRow(rows[1]), { sku: 'ts-m-red', itemBarcode: '890001', attrs: { Color: 'Red', Size: 'M' }, price: '', openingQty: '1.5' });
  const p = rowsProblems([...rows, a], { columns, storeId: '1' });
  assert.equal(p.byRow[a.key].sku, 'Another variant has this SKU.');
  assert.equal(p.byRow[a.key].itemBarcode, 'Another variant has this barcode.');
  assert.equal(p.byRow[a.key].Size, 'Another variant has the same values.');
  assert.equal(p.byRow[a.key].price, 'Enter the selling price.');
  assert.equal(p.byRow[a.key].openingQty, 'Whole numbers only.');
  assert.match(p.message, /1 row/);
  assert.equal(rowsProblems([...rows, a], { columns, storeId: '1', fractional: true }).byRow[a.key].openingQty, undefined);
});

test('a new variant needs a size or colour; saved rows are fine as they are', () => {
  const columns = attrColumns(product);
  const rows = rowsFromProduct(product);
  const a = Object.assign(newRow(), { sku: 'X', price: '1' });
  assert.equal(rowsProblems([...rows, a], { columns, storeId: '1' }).byRow[a.key].Size, 'Enter a Size or Color.');
  assert.equal(rowsProblems(rows, { columns, storeId: '1' }).message, '');
});

test('single product: only a changed alert is sent, never the stock', () => {
  assert.deepEqual(alertOnlyInventories('1', '2', '2'), []);
  assert.deepEqual(alertOnlyInventories('1', '', '2'), []);
  assert.deepEqual(alertOnlyInventories('', '3', '2'), []);
  assert.deepEqual(alertOnlyInventories('1', '3', '2'), [{ storeId: 1, quantityAlert: 3 }]);
});
