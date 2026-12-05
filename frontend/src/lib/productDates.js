// Manufacturing and expiry date rules for the product forms; the server
// applies the same rules (backend internal/products/dates.go). Dates are
// YYYY-MM-DD strings, so text order is date order; today is the shop's
// (todayInShop).
//   - The manufacturing date may not be in the future.
//   - The expiry date must be after the manufacturing date.
//   - A new product may not be added already expired; an edit may keep a
//     past expiry date, with a warning.

// dateProblems returns { manufacturedDate, expiryDate } errors (blocking)
// and expiryWarning (an edit with a past expiry date). Empty strings mean
// no problem.
export function dateProblems({ manufacturedDate = '', expiryDate = '', today, isNew }) {
  const out = { manufacturedDate: '', expiryDate: '', expiryWarning: '' };
  if (manufacturedDate && today && manufacturedDate > today) {
    out.manufacturedDate = 'The manufacturing date cannot be in the future.';
  }
  if (expiryDate && manufacturedDate && expiryDate <= manufacturedDate) {
    out.expiryDate = 'The expiry date must be after the manufacturing date.';
  } else if (expiryDate && today && expiryDate < today) {
    if (isNew) out.expiryDate = 'The expiry date has already passed. A new product cannot be added expired.';
    else out.expiryWarning = 'This expiry date has already passed: the stock is expired.';
  }
  return out;
}

// nextDay is the day after a YYYY-MM-DD date (the earliest expiry date for
// a manufacturing date), or '' for none.
export function nextDay(date) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date || '')) return '';
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + 1);
  return d.toISOString().slice(0, 10);
}

// laterOf is the later of two YYYY-MM-DD dates ('' when both are empty).
export const laterOf = (a, b) => (a > b ? a : b) || '';
