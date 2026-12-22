import test from 'node:test';
import assert from 'node:assert/strict';
import { autoSku, emptyQuick, emptyRow, quickPayload, quickProblems, quickRow, toSingle, toVariable, typedAnything } from './quickProduct.js';

const single = (over = {}) => ({ ...emptyQuick(), name: ' Assam Tea 250g ', storeId: '3', sku: 'TEA-250', price: '180', cost: '120', mrp: '190', qty: '24', ...over });

test('single: the same body the full form sends, one variant with opening stock', () => {
  const body = quickPayload(single({ categoryId: '7', tax: '5', barcode: ' 8901234567890 ' }));
  assert.equal(body.name, 'Assam Tea 250g');
  assert.equal(body.productType, 'single');
  assert.equal(body.categoryId, 7);
  assert.equal(body.unitId, null);
  assert.equal(body.tax, 5);
  assert.deepEqual(body.variants, [
    { sku: 'TEA-250', itemBarcode: '8901234567890', price: 180, cost: 120, mrp: 190, weight: 0, attributes: {},
      inventories: [{ storeId: 3, qty: 24, quantityAlert: 0 }] },
  ]);
  assert.equal(body.generateBarcode, false);
});

test('single: no MRP is sent as null, no tax as null (the shop default), blank purchase price as 0', () => {
  const body = quickPayload(single({ mrp: '', cost: '', tax: '' }));
  assert.equal(body.variants[0].mrp, null);
  assert.equal(body.variants[0].cost, 0);
  assert.equal(body.tax, null);
});

test('single: Generate asks the server for a barcode only with the module and no typed code', () => {
  assert.equal(quickPayload(single({ generateBarcode: true }), { canGenerateBarcode: true }).generateBarcode, true);
  assert.equal(quickPayload(single({ generateBarcode: true }), { canGenerateBarcode: false }).generateBarcode, false);
  assert.equal(quickPayload(single({ generateBarcode: true, barcode: '123' }), { canGenerateBarcode: true }).generateBarcode, false);
});

test('single: required boxes and limits', () => {
  const p = quickProblems({ ...emptyQuick(), sku: '' });
  assert.deepEqual(Object.keys(p.fields).sort(), ['name', 'price', 'qty', 'sku', 'storeId']);
  assert.equal(quickProblems(single({ qty: '0' })).message, '', '0 stock is fine');
  assert.equal(quickProblems(single({ qty: '1.5' })).fields.qty, 'Whole numbers only.');
  assert.equal(quickProblems(single({ price: '-1' })).fields.price, 'Enter 0 or more.');
  assert.equal(quickProblems(single({ tax: '120' })).fields.tax, 'Enter a rate from 0 to 100.');
  assert.match(quickProblems(single({ barcode: '<b>' })).fields.barcode, /Letters/);
});

const variable = () => {
  const f = { ...emptyQuick(), type: 'variable', name: 'Cotton Kurta', storeId: '3', code: 'SK482913' };
  const a = Object.assign(f.rows[0], { size: 'M', colour: 'Red', price: '499', cost: '250', mrp: '599', qty: '5' });
  const b = Object.assign(quickRow(a), { size: 'L', colour: 'Red' });
  const c = Object.assign(quickRow(b), { size: 'XL', colour: 'dark blue', sku: 'KURTA-XL-DB', barcode: '890001', qty: '2' });
  f.rows = [a, b, c, quickRow(c)];
  return f;
};

test('a new row copies the prices of the row above, but an untouched row is skipped', () => {
  const f = variable();
  assert.equal(f.rows[1].price, '499');
  assert.equal(f.rows[1].mrp, '599');
  assert.equal(emptyRow(f.rows[3]), true);
});

test('variable: one variant per filled row, Size/Colour saved, SKU filled in, stock to the store', () => {
  const body = quickPayload(variable());
  assert.equal(body.productType, 'variable');
  assert.equal(body.variants.length, 3);
  assert.deepEqual(body.variants.map((v) => v.sku), ['SK482913-M-RED', 'SK482913-L-RED', 'KURTA-XL-DB']);
  assert.deepEqual(body.variants[2].attributes, { Size: 'XL', Colour: 'dark blue' });
  assert.deepEqual(body.variants.map((v) => v.inventories[0].qty), [5, 0, 2]);
  assert.deepEqual(body.variants[0].inventories, [{ storeId: 3, qty: 5, quantityAlert: 0 }]);
  assert.equal(body.variants[1].cost, 250);
  assert.equal(body.variants[2].itemBarcode, '890001');
});

test('variable: one size or colour is enough; the SKU skips the missing one', () => {
  assert.equal(autoSku('SK1', { size: '', colour: 'Sky Blue' }), 'SK1-SKY-BLUE');
  assert.equal(autoSku('SK1', { size: '42', colour: '' }), 'SK1-42');
});

test('variable: duplicates and missing values are marked on their row', () => {
  const f = variable();
  Object.assign(f.rows[1], { size: 'm', colour: 'red' });
  Object.assign(f.rows[2], { barcode: '890001', size: '', colour: '', price: '' });
  f.rows.push(Object.assign(quickRow(f.rows[0]), { size: 'S', barcode: '890001', sku: 'kurta-xl-db' }));
  const p = quickProblems(f);
  assert.equal(p.rows[f.rows[1].key].size, 'Another variant has this size and colour.');
  assert.equal(p.rows[f.rows[2].key].size, 'Enter a size or colour.');
  assert.equal(p.rows[f.rows[2].key].price, 'Enter the selling price.');
  const last = p.rows[f.rows[4].key];
  assert.equal(last.sku, 'Another variant has this SKU.');
  assert.equal(last.barcode, 'Another variant has this barcode.');
  assert.match(p.message, /3 rows/);
});

test('variable: at least one filled row', () => {
  const f = { ...emptyQuick(), type: 'variable', name: 'X', storeId: '1' };
  assert.match(quickProblems(f).message, /at least one variant/);
});

test('switching type carries the price and stock across', () => {
  const v = toVariable(single());
  assert.equal(v.type, 'variable');
  assert.equal(v.rows[0].price, '180');
  assert.equal(v.rows[0].qty, '24');
  const s = toSingle({ ...variable(), price: '', qty: '' });
  assert.equal(s.type, 'single');
  assert.equal(s.price, '499');
  assert.equal(s.qty, '5');
  assert.equal(s.rows.length, 1);
});

test('only typed values count as unsaved work, not the pre-filled codes', () => {
  assert.equal(typedAnything(emptyQuick()), false);
  assert.equal(typedAnything({ ...emptyQuick(), name: 'Tea' }), true);
});
