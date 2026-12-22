// Quick Add Product: a short form for a single product, or a variable
// product with Size / Colour variants, saved with the same
// POST /api/products as the full form (one request: all variants or none).

import { mrpBody } from './mrp.js';
import { MAX_VARIANTS } from './variantRows.js';

const BARCODE = /^[A-Za-z0-9._/+-]{1,64}$/;
const text = (v) => (v == null ? '' : String(v));
const blank = (v) => text(v).trim() === '';
const num = (v) => (blank(v) ? null : Number(v));

// newCode is a product code like the full form's Generate (SK + 6 digits).
export function newCode() {
  return `SK${Math.floor(100000 + Math.random() * 900000)}`;
}

const part = (v) =>
  text(v)
    .trim()
    .toUpperCase()
    .replace(/[^A-Z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');

// autoSku is the SKU of a variant row left without one: the product code,
// size and colour (SK482913-M-RED).
export function autoSku(code, row) {
  return [code, part(row.size), part(row.colour)].filter(Boolean).join('-').slice(0, 64);
}

let seq = 0;

// quickRow is a variant row. A row added under another copies its prices.
export function quickRow(after) {
  seq += 1;
  return {
    key: `q${Date.now().toString(36)}${seq}`,
    size: '',
    colour: '',
    sku: '',
    barcode: '',
    cost: after ? after.cost : '',
    price: after ? after.price : '',
    mrp: after ? after.mrp : '',
    qty: '',
  };
}

// emptyRow: nothing typed that tells it apart (prices alone are copied
// from the row above). Such rows are skipped when saving.
export function emptyRow(r) {
  return ['size', 'colour', 'sku', 'barcode', 'qty'].every((k) => blank(r[k]));
}

export const emptyQuick = () => ({
  type: 'single',
  name: '',
  storeId: '',
  categoryId: '',
  unitId: '',
  tax: '',
  sku: newCode(),
  barcode: '',
  generateBarcode: false,
  cost: '',
  price: '',
  mrp: '',
  qty: '',
  code: newCode(), // the start of variant SKUs
  rows: [quickRow()],
  barcodesForAll: false,
});

function checkMoney(put, field, v, required) {
  const n = num(v);
  if (n == null) {
    if (required) put(field, 'Enter the selling price.');
  } else if (!(n >= 0) || n > 99999999999999) put(field, 'Enter 0 or more.');
}

function checkStock(put, field, v, required) {
  const n = num(v);
  if (n == null) {
    if (required) put(field, 'Enter the opening stock (0 is fine).');
  } else if (!(n >= 0)) put(field, 'Enter 0 or more.');
  else if (!Number.isInteger(n)) put(field, 'Whole numbers only.');
  else if (n > 1000000000) put(field, 'That is too much.');
}

function checkBarcode(put, field, v) {
  if (!blank(v) && !BARCODE.test(text(v).trim())) put(field, 'Letters, digits and . _ / + - only (at most 64).');
}

// quickProblems checks the form before saving: { fields, rows, message }.
export function quickProblems(f) {
  const fields = {};
  const rows = {};
  const put = (k, msg) => {
    if (!fields[k]) fields[k] = msg;
  };
  const name = text(f.name).trim();
  if (!name) put('name', 'Enter the product name.');
  else if (name.length > 200) put('name', 'At most 200 characters.');
  if (!f.storeId) put('storeId', 'Choose the store.');
  const tax = num(f.tax);
  if (tax != null && !(tax >= 0 && tax <= 100)) put('tax', 'Enter a rate from 0 to 100.');

  if (f.type === 'single') {
    const sku = text(f.sku).trim();
    if (!sku) put('sku', 'Enter a SKU or press Generate.');
    else if (sku.length > 64) put('sku', 'At most 64 characters.');
    checkBarcode(put, 'barcode', f.barcode);
    checkMoney(put, 'price', f.price, true);
    checkMoney(put, 'cost', f.cost);
    checkMoney(put, 'mrp', f.mrp);
    checkStock(put, 'qty', f.qty, true);
  } else {
    const live = f.rows.filter((r) => !emptyRow(r));
    if (!live.length) put('rows', 'Add at least one variant: a size or colour and its price.');
    if (live.length > MAX_VARIANTS) put('rows', `A product can have at most ${MAX_VARIANTS} variants.`);
    const skus = new Set();
    const codes = new Set();
    const combos = new Set();
    for (const r of live) {
      const errs = {};
      const putRow = (k, msg) => {
        if (!errs[k]) errs[k] = msg;
      };
      if (blank(r.size) && blank(r.colour)) putRow('size', 'Enter a size or colour.');
      const combo = `${text(r.size).trim().toLowerCase()}\u0000${text(r.colour).trim().toLowerCase()}`;
      if (!errs.size && combos.has(combo)) putRow('size', 'Another variant has this size and colour.');
      combos.add(combo);
      const sku = (text(r.sku).trim() || autoSku(f.code, r)).toLowerCase();
      if (sku.length > 64) putRow('sku', 'At most 64 characters.');
      else if (skus.has(sku)) putRow('sku', 'Another variant has this SKU.');
      skus.add(sku);
      checkBarcode(putRow, 'barcode', r.barcode);
      const code = text(r.barcode).trim();
      if (code && !errs.barcode && codes.has(code)) putRow('barcode', 'Another variant has this barcode.');
      if (code) codes.add(code);
      checkMoney(putRow, 'price', r.price, true);
      checkMoney(putRow, 'cost', r.cost);
      checkMoney(putRow, 'mrp', r.mrp);
      checkStock(putRow, 'qty', r.qty);
      if (Object.keys(errs).length) rows[r.key] = errs;
    }
  }
  const nf = Object.keys(fields).length;
  const nr = Object.keys(rows).length;
  let message = '';
  if (nf || nr) {
    message = nr ? `Check the variants marked in red (${nr} ${nr === 1 ? 'row' : 'rows'}).` : 'Check the boxes marked in red.';
    if (nf && fields.rows) message = fields.rows;
  }
  return { fields, rows, message };
}

const stockRow = (storeId, qty) => [{ storeId: Number(storeId), qty: num(qty) ?? 0, quantityAlert: 0 }];

// quickPayload is the POST /api/products body. Fields Quick add leaves
// out are saved empty or at their default, as with the full form.
export function quickPayload(f, { canGenerateBarcode = false } = {}) {
  const body = {
    name: text(f.name).trim(),
    productType: f.type === 'variable' ? 'variable' : 'single',
    categoryId: f.categoryId ? Number(f.categoryId) : null,
    unitId: f.unitId ? Number(f.unitId) : null,
    tax: num(f.tax),
  };
  if (body.productType === 'single') {
    const itemBarcode = text(f.barcode).trim();
    body.variants = [
      {
        sku: text(f.sku).trim(),
        itemBarcode,
        price: num(f.price) ?? 0,
        cost: num(f.cost) ?? 0,
        mrp: mrpBody(f.mrp),
        weight: 0,
        attributes: {},
        inventories: stockRow(f.storeId, f.qty),
      },
    ];
    body.generateBarcode = canGenerateBarcode && !!f.generateBarcode && !itemBarcode;
    return body;
  }
  body.variants = f.rows
    .filter((r) => !emptyRow(r))
    .map((r) => {
      const attributes = {};
      if (!blank(r.size)) attributes.Size = text(r.size).trim();
      if (!blank(r.colour)) attributes.Colour = text(r.colour).trim();
      return {
        sku: text(r.sku).trim() || autoSku(f.code, r),
        itemBarcode: text(r.barcode).trim(),
        price: num(r.price) ?? 0,
        cost: num(r.cost) ?? 0,
        mrp: mrpBody(r.mrp),
        weight: 0,
        attributes,
        inventories: stockRow(f.storeId, r.qty),
      };
    });
  body.generateBarcode = canGenerateBarcode && !!f.barcodesForAll;
  return body;
}

// toVariable carries a single product's price, purchase price, MRP, stock,
// SKU and barcode into the first variant row (Single → Variable).
export function toVariable(f) {
  const first = f.rows[0] || quickRow();
  const fill = (k, v) => (blank(first[k]) ? text(v) : first[k]);
  return {
    ...f,
    type: 'variable',
    rows: [
      { ...first, price: fill('price', f.price), cost: fill('cost', f.cost), mrp: fill('mrp', f.mrp), qty: fill('qty', f.qty), barcode: fill('barcode', f.barcode) },
      ...f.rows.slice(1),
    ],
  };
}

// toSingle keeps the first variant row's prices and stock (Variable →
// Single). rowsTyped says whether rows would be lost (ask first).
export function toSingle(f) {
  const first = f.rows.find((r) => !emptyRow(r)) || f.rows[0] || {};
  const fill = (k, v) => (blank(f[k]) ? text(v) : f[k]);
  return { ...f, type: 'single', price: fill('price', first.price), cost: fill('cost', first.cost), mrp: fill('mrp', first.mrp), qty: fill('qty', first.qty), rows: [quickRow()] };
}

export function rowsTyped(f) {
  return f.rows.some((r) => !emptyRow(r));
}

// typedAnything: the form holds something worth asking about before it is
// left (the pre-filled codes do not count).
export function typedAnything(f) {
  return ['name', 'barcode', 'cost', 'price', 'mrp', 'qty', 'tax', 'categoryId', 'unitId'].some((k) => !blank(f[k])) || rowsTyped(f);
}
