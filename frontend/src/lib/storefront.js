// Prices and options on the public storefront. Products come from
// GET /api/public/shop/{slug}/products: finalPrice is the first variant
// after the product's discount; the other variants get the same discount
// here (the same rule as finalPrice in backend/internal/shop/products.go).

const num = (v) => Number(v) || 0;
const round2 = (n) => Math.round((n + Number.EPSILON) * 100) / 100;

// variantPrice is what one variant costs after the discount.
export function variantPrice(product, variant) {
  const first = product.variants?.[0];
  if (!variant || variant.id === first?.id) return num(product.finalPrice);
  const base = num(variant.price);
  const off = num(product.discountValue);
  if (!product.hasDiscount || off <= 0) return base;
  if (product.discountType === 'Percentage') return Math.max(0, round2(base - (base * off) / 100));
  if (product.discountType === 'Fixed') return Math.max(0, round2(base - off));
  return base;
}

// wasPrice is the price before the product's discount, to show crossed
// out. null: no discount. Never the MRP: it can be printed for a pack (a
// strip of 15) while the price is for one tablet, and the public API does
// not send the pack size, so comparing them would invent a discount.
export function wasPrice(product, variant) {
  if (!product.hasDiscount) return null;
  const v = variant || product.variants?.[0];
  const full = num(v?.price ?? product.price);
  return full > variantPrice(product, v) ? full : null;
}

// percentOff is rounded down, so it never promises more than it gives.
export function percentOff(was, now) {
  return was > 0 && was > now ? Math.floor(((was - now) / was) * 100) : 0;
}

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
