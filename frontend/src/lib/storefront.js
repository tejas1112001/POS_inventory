// Options, tile colours and store names on the public storefront.

// optionText names a variant by its values ("M / Blue"), or by its SKU.
export function optionText(variant) {
  const values = Object.values(variant?.attributes || {}).filter((v) => (typeof v === 'string' && v.trim()) || typeof v === 'number');
  return values.length ? values.join(' / ') : variant?.sku || '';
}

// optionLabel makes an attribute key readable: "sleeve_length" → "Sleeve length".
export function optionLabel(key) {
  const s = String(key).replace(/[_-]+/g, ' ').trim();
  return s ? s[0].toUpperCase() + s.slice(1) : '';
}

// toneOf picks one of n tile colours from a text, always the same one.
export function toneOf(text, n) {
  let h = 0;
  for (const c of String(text || '')) h = (h * 31 + c.codePointAt(0)) >>> 0;
  return h % n;
}

// shortStoreName drops the business name from the front of a store's name,
// which the header already shows: "Minto Mart Koramangala" → "Koramangala".
export function shortStoreName(storeName, businessName) {
  const rest = storeName.toLowerCase().startsWith(`${businessName.toLowerCase()} `) ? storeName.slice(businessName.length + 1) : '';
  return rest.replace(/^[\s,–-]+/, '') || storeName;
}
