// Rows of the Edit Product form's Variants table (variable products), and
// the variants a save sends. Stock of an existing variant is never sent:
// it changes only through Stock Adjustments, so a sale made while the form
// is open is never undone. A new variant may start with opening stock.

import { mrpBody } from './mrp.js';

const BARCODE = /^[A-Za-z0-9._/+-]{1,64}$/;
export const MAX_VARIANTS = 200; // the server's limit

const text = (v) => (v == null ? '' : String(v));
const blank = (v) => text(v).trim() === '';
const num = (v) => (blank(v) ? null : Number(v));
const isSize = (k) => /^size$/i.test(k);
const isColour = (k) => /^colou?r$/i.test(k);

// attrColumns are the attribute columns of the table: the product's variant
// dimensions when it has them (attributes module), else the names its
// variants already use, kept as they are ("Color" stays "Color"), with
// Size and Colour added when missing. Size comes first, then Colour.
export function attrColumns(product) {
  const dims = product?.variantDims || [];
  if (dims.length) return [...dims];
  const keys = [];
  for (const v of product?.ProductVariants || []) {
    for (const k of Object.keys(v.attributes || {})) if (!keys.includes(k)) keys.push(k);
  }
  if (!keys.some(isSize)) keys.push('Size');
  if (!keys.some(isColour)) keys.push('Colour');
  // Size first, then Colour, then the rest as they come (the server sends
  // attribute names in alphabetical order).
  const rank = (k) => (isSize(k) ? 0 : isColour(k) ? 1 : 2);
  return keys.map((k, i) => [k, i]).sort((a, b) => rank(a[0]) - rank(b[0]) || a[1] - b[1]).map(([k]) => k);
}

const storeKey = (inv) => String(inv.store_id ?? inv.storeId ?? '');

// rowsFromProduct makes one row per saved variant.
export function rowsFromProduct(product) {
  return (product?.ProductVariants || []).map((v) => {
    const stock = {};
    const alerts = {};
    for (const inv of v.Inventories || []) {
      stock[storeKey(inv)] = Number(inv.qty) || 0;
      alerts[storeKey(inv)] = text(inv.quantityAlert ?? 0);
    }
    return {
      key: `v${v.id}`,
      id: v.id,
      sku: text(v.sku),
      itemBarcode: text(v.itemBarcode),
      price: text(v.price),
      cost: text(v.cost),
      mrp: text(v.mrp),
      attrs: Object.fromEntries(Object.entries(v.attributes || {}).map(([k, x]) => [k, text(x)])),
      stock,
      alerts,
      savedAlerts: { ...alerts },
      // Sent back as they are (left out, the server would clear them).
      weight: v.weight ?? 0,
      expiryDate: v.expiryDate || null,
      manufacturedDate: v.manufacturedDate || null,
      aboveMrp: !!v.aboveMrp,
      removed: false,
    };
  });
}

let seq = 0;

// newRow is an added variant. It copies the prices of the row it follows,
// so usually only the Size and Colour need typing.
export function newRow(after) {
  seq += 1;
  return {
    key: `n${Date.now().toString(36)}${seq}`,
    id: null,
    sku: '',
    itemBarcode: '',
    price: after ? after.price : '',
    cost: after ? after.cost : '',
    mrp: after ? after.mrp : '',
    attrs: {},
    stock: {},
    alerts: {},
    savedAlerts: {},
    openingQty: '',
    weight: 0,
    expiryDate: null,
    manufacturedDate: null,
    aboveMrp: false,
    removed: false,
  };
}

// totalStock is a row's stock in every store.
export function totalStock(row) {
  return Object.values(row.stock || {}).reduce((a, q) => a + (Number(q) || 0), 0);
}

// canRemove says whether a row may be marked for removal, and why not.
export function canRemove(row, rows) {
  if (row.id && totalStock(row) > 0) return { ok: false, why: 'It still has stock. Move its stock to 0 in Stock Adjustments first.' };
  if (rows.filter((r) => !r.removed).length <= 1) return { ok: false, why: 'A product needs at least one variant.' };
  return { ok: true, why: '' };
}

const attrsOut = (attrs) =>
  Object.fromEntries(
    Object.entries(attrs || {})
      .map(([k, v]) => [k, text(v).trim()])
      .filter(([, v]) => v !== '')
  );

const comboKey = (row, columns) => columns.map((k) => text(row.attrs?.[k]).trim().toLowerCase()).join('\u0000');

// rowsProblems checks the rows as the server would, before saving.
// It returns { byRow: { [row.key]: { field: message } }, message }.
export function rowsProblems(rows, { columns = [], fractional = false, storeId = '' } = {}) {
  const byRow = {};
  const put = (row, field, msg) => {
    byRow[row.key] = byRow[row.key] || {};
    if (!byRow[row.key][field]) byRow[row.key][field] = msg;
  };
  const live = rows.filter((r) => !r.removed);
  if (!live.length) return { byRow, message: 'A product needs at least one variant.' };
  if (live.length > MAX_VARIANTS) return { byRow, message: `A product can have at most ${MAX_VARIANTS} variants.` };
  const skus = new Map();
  const codes = new Map();
  const combos = new Map();
  for (const r of live) {
    const sku = text(r.sku).trim();
    if (!sku) put(r, 'sku', 'Enter a SKU.');
    else if (sku.length > 64) put(r, 'sku', 'At most 64 characters.');
    else if (skus.has(sku.toLowerCase())) put(r, 'sku', 'Another variant has this SKU.');
    else skus.set(sku.toLowerCase(), r.key);

    const code = text(r.itemBarcode).trim();
    if (code && !BARCODE.test(code)) put(r, 'itemBarcode', 'Letters, digits and . _ / + - only (at most 64).');
    else if (code && codes.has(code)) put(r, 'itemBarcode', 'Another variant has this barcode.');
    else if (code) codes.set(code, r.key);

    const price = num(r.price);
    if (price == null) put(r, 'price', 'Enter the selling price.');
    else if (!(price >= 0)) put(r, 'price', 'Enter 0 or more.');
    for (const f of ['cost', 'mrp']) {
      const v = num(r[f]);
      if (v != null && !(v >= 0)) put(r, f, 'Enter 0 or more.');
    }

    if (!r.id && columns.length && columns.every((k) => blank(r.attrs?.[k]))) put(r, columns[0], `Enter a ${columns.join(' or ')}.`);
    if (columns.some((k) => !blank(r.attrs?.[k]))) {
      const c = comboKey(r, columns);
      if (combos.has(c)) put(r, columns[0], 'Another variant has the same values.');
      else combos.set(c, r.key);
    }

    const alert = num(r.alerts?.[storeId]);
    if (alert != null && !(alert >= 0)) put(r, 'alert', 'Enter 0 or more.');
    if (!r.id) {
      const q = num(r.openingQty);
      if (q != null && !(q >= 0)) put(r, 'openingQty', 'Enter 0 or more.');
      else if (q != null && !fractional && !Number.isInteger(q)) put(r, 'openingQty', 'Whole numbers only.');
      else if (q != null && Math.round(q * 1000) !== q * 1000) put(r, 'openingQty', 'At most 3 decimals.');
      else if (q && !storeId) put(r, 'openingQty', 'Choose the store first.');
    }
  }
  const n = Object.keys(byRow).length;
  return { byRow, message: n ? `Check the variants marked in red (${n} ${n === 1 ? 'row' : 'rows'}).` : '' };
}

// variantsPayload is the variants of PUT /api/products/{id}. Removed rows
// are left out (the server hides them, refused while they hold stock).
// Existing rows send no stock: only a changed alert, without qty, which the
// server reads as "keep the stock". New rows send their opening stock for
// the chosen store.
export function variantsPayload(rows, storeId) {
  return rows
    .filter((r) => !r.removed)
    .map((r) => {
      const out = {
        sku: text(r.sku).trim(),
        itemBarcode: text(r.itemBarcode).trim(),
        price: num(r.price) ?? 0,
        cost: num(r.cost) ?? 0,
        mrp: mrpBody(r.mrp),
        weight: r.weight ?? 0,
        attributes: attrsOut(r.attrs),
        expiryDate: r.expiryDate || null,
        manufacturedDate: r.manufacturedDate || null,
      };
      if (r.id) {
        out.id = r.id;
        out.inventories = Object.entries(r.alerts || {})
          .filter(([sid, a]) => sid && !blank(a) && text(a) !== text(r.savedAlerts?.[sid]))
          .map(([sid, a]) => ({ storeId: Number(sid), quantityAlert: Number(a) }));
        return out;
      }
      out.inventories = storeId
        ? [{ storeId: Number(storeId), qty: num(r.openingQty) ?? 0, quantityAlert: num(r.alerts?.[storeId]) ?? 0 }]
        : [];
      return out;
    });
}

// alertOnlyInventories is the stock part of a single product's save: the
// chosen store's alert when it changed, without qty (the stock is kept).
export function alertOnlyInventories(storeId, alert, savedAlert) {
  if (!storeId || blank(alert) || text(alert) === text(savedAlert)) return [];
  return [{ storeId: Number(storeId), quantityAlert: Number(alert) }];
}
