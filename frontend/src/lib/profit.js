// Helpers for the Profit & loss report (GET /api/reports/profit) and the
// shop's expenses. Pure functions: tested in profit.test.js.

const pad = (n) => String(n).padStart(2, '0');
const day = (y, m, d) => {
  const t = new Date(Date.UTC(y, m, d, 12));
  return `${t.getUTCFullYear()}-${pad(t.getUTCMonth() + 1)}-${pad(t.getUTCDate())}`;
};

// periodPresets are the quick choices for a date range, from today
// (YYYY-MM-DD in the shop's time zone). The financial year starts on
// 1 April (India).
export function periodPresets(today) {
  const [y, m, d] = today.split('-').map(Number);
  const mi = m - 1;
  const fyStart = mi >= 3 ? y : y - 1;
  return [
    { value: 'today', label: 'Today', from: today, to: today },
    { value: 'month', label: 'This month', from: day(y, mi, 1), to: today },
    { value: 'last-month', label: 'Last month', from: day(y, mi - 1, 1), to: day(y, mi, 0) },
    { value: '30d', label: 'Last 30 days', from: day(y, mi, d - 29), to: today },
    { value: 'fy', label: 'This financial year', from: day(fyStart, 3, 1), to: today },
  ];
}

// presetOf is the preset matching a range, or '' (custom).
export function presetOf(presets, from, to) {
  return presets.find((p) => p.from === from && p.to === to)?.value || '';
}

// EXPENSE_CATEGORIES are offered when adding an expense; any other text
// is allowed too.
export const EXPENSE_CATEGORIES = [
  'Rent',
  'Salaries & wages',
  'Electricity',
  'Water',
  'Internet & phone',
  'Transport & delivery',
  'Repairs & maintenance',
  'Marketing',
  'Packaging',
  'Bank & card charges',
  'Software & subscriptions',
  'Taxes & fees',
  'Office supplies',
  'Other',
];

// categoryChoices: the usual categories, then the shop's own ones, once each.
export function categoryChoices(used = []) {
  const seen = new Set();
  const out = [];
  for (const c of [...EXPENSE_CATEGORIES, ...used]) {
    const k = String(c || '').trim();
    if (k && !seen.has(k.toLowerCase())) {
      seen.add(k.toLowerCase());
      out.push(k);
    }
  }
  return out;
}

const n = (v) => Number(v) || 0;

// SORTS are the orders a breakdown can take.
export const SORTS = [
  { value: 'revenue', label: 'Highest revenue' },
  { value: 'profit', label: 'Highest profit' },
  { value: 'loss', label: 'Lowest profit first' },
  { value: 'margin', label: 'Highest margin' },
  { value: 'qty', label: 'Most sold' },
  { value: 'name', label: 'Name A–Z' },
];

// sortRows returns a sorted copy (rows without a margin last for margin).
export function sortRows(rows, by) {
  const out = [...rows];
  const cmp = {
    revenue: (a, b) => n(b.revenue) - n(a.revenue),
    profit: (a, b) => n(b.profit) - n(a.profit),
    loss: (a, b) => n(a.profit) - n(b.profit),
    margin: (a, b) => (a.margin == null) - (b.margin == null) || n(b.margin) - n(a.margin),
    qty: (a, b) => n(b.netQty) - n(a.netQty),
    name: (a, b) => String(a.name).localeCompare(String(b.name)),
  }[by];
  return cmp ? out.sort((a, b) => cmp(a, b) || String(a.name).localeCompare(String(b.name))) : out;
}

// filterRows keeps rows whose name, option, SKU or category contains q.
export function filterRows(rows, q) {
  const s = String(q || '')
    .trim()
    .toLowerCase();
  if (!s) return rows;
  return rows.filter((r) => `${r.name} ${r.variant || ''} ${r.sku || ''} ${r.category || ''}`.toLowerCase().includes(s));
}

// marginText: "58.5 %" or "—" without revenue.
export function marginText(m) {
  return m == null ? '—' : `${n(m).toFixed(1)} %`;
}

// sign: 1 profit, -1 loss, 0 nothing.
export function sign(v) {
  const x = n(v);
  return x > 0.004 ? 1 : x < -0.004 ? -1 : 0;
}

// profitClass colours a profit: green, red, or plain at zero. The minus
// sign carries the meaning too.
export const profitClass = (v) => (sign(v) > 0 ? 'text-success' : sign(v) < 0 ? 'text-danger' : '');

// expenseBody is what POST/PUT /api/expenses take from the form.
export function expenseBody(f) {
  return {
    date: f.date,
    category: String(f.category || '').trim(),
    amount: Number(f.amount),
    storeId: f.storeId ? Number(f.storeId) : null,
    note: String(f.note || '').trim(),
  };
}
