// Choosing a product's option at the checkout with one dropdown per
// dimension (Size, Colour) instead of a list of every combination.
//
// dimensionsOf finds the dimensions: the product's variantDims from the
// server (attribute key, label, choices, prefix), or else the attribute
// names its variants share (older products: "Color: Red"). It returns null
// when the variants cannot be told apart that way (a missing value, two
// variants with the same values, no attributes): the checkout then shows
// one dropdown of all the options.

const text = (v) => (typeof v === 'string' || typeof v === 'number' ? String(v).trim() : '');

export function dimensionsOf(product) {
  const variants = product?.ProductVariants || [];
  if (variants.length < 2) return null;
  let dims = (product.variantDims || []).filter((d) => d && d.key).map((d) => ({ key: d.key, label: d.label || d.key, choices: d.choices || [], prefix: d.prefix || '' }));
  if (!dims.length) {
    const keys = [];
    for (const v of variants) for (const k of Object.keys(v.attributes || {})) if (text(v.attributes[k]) && !keys.includes(k)) keys.push(k);
    dims = keys.map((k) => ({ key: k, label: k, choices: [], prefix: '' }));
  }
  if (!dims.length) return null;
  const seen = new Set();
  for (const v of variants) {
    const vals = dims.map((d) => text(v.attributes?.[d.key]));
    if (vals.some((x) => !x)) return null;
    const id = JSON.stringify(vals);
    if (seen.has(id)) return null;
    seen.add(id);
  }
  // Each dimension's values: in the shop's choice order, then as found.
  return dims.map((d) => {
    const found = [];
    for (const v of variants) {
      const x = text(v.attributes?.[d.key]);
      if (!found.includes(x)) found.push(x);
    }
    const order = (x) => {
      const i = d.choices.indexOf(x);
      return i < 0 ? d.choices.length + found.indexOf(x) : i;
    };
    return { ...d, values: found.sort((a, b) => order(a) - order(b)) };
  });
}

// valueLabel is how a value reads: "UK 8" for a footwear size.
export const valueLabel = (dim, value) => (dim.prefix ? `${dim.prefix} ${value}` : value);

// variantFor is the variant with exactly the chosen values, or null.
export function variantFor(product, dims, selection) {
  return (product?.ProductVariants || []).find((v) => dims.every((d) => text(v.attributes?.[d.key]) === selection[d.key])) || null;
}

const selectionOf = (dims, v) => Object.fromEntries(dims.map((d) => [d.key, text(v.attributes?.[d.key])]));

// firstSelection starts on the first option that can still be added
// (canAdd(variant)), or on the first option.
export function firstSelection(product, dims, canAdd) {
  const variants = product?.ProductVariants || [];
  const v = variants.find(canAdd) || variants[0];
  return v ? selectionOf(dims, v) : {};
}

// choose changes one dimension. When the other values do not exist with
// it, they move to the closest option that does (one that can be added
// first), so the selection is always a real option.
export function choose(product, dims, selection, key, value, canAdd) {
  const next = { ...selection, [key]: value };
  if (variantFor(product, dims, next)) return next;
  const withValue = (product?.ProductVariants || []).filter((v) => text(v.attributes?.[key]) === value);
  const score = (v) => dims.filter((d) => d.key !== key && text(v.attributes?.[d.key]) === selection[d.key]).length;
  const best = withValue.slice().sort((a, b) => Number(canAdd(b)) - Number(canAdd(a)) || score(b) - score(a))[0];
  return best ? selectionOf(dims, best) : next;
}

// valueState says how a value of one dimension reads with the other
// values chosen: 'ok', 'full' (that option cannot be added: out of stock
// or all of it in the cart) or 'other' (no such option with the other
// values; choosing it moves them).
export function valueState(product, dims, selection, key, value, canAdd) {
  const v = variantFor(product, dims, { ...selection, [key]: value });
  if (!v) return 'other';
  return canAdd(v) ? 'ok' : 'full';
}
