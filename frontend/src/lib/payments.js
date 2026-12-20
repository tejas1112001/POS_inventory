import { formatDate } from './format';

// Payment methods are the shop's own (Settings, Payments; usePaymentMethods).
// A payment carries the name it was taken under (methodName); these labels
// are for payments from before that and for the two methods the till adds
// itself. "credit" is the part of a sale put on the customer's account.
export const METHOD_LABELS = {
  cash: 'Cash',
  upi: 'UPI',
  card: 'Card',
  credit: 'On account',
  cheque: 'Cheque',
  deposit: 'Bank deposit',
  points: 'Points',
  exchange: 'Exchange',
  store_credit: 'Store credit',
};

// Methods that can pay dues later or the difference of an exchange: all
// but on account and points.
export const takesMoney = (m) => m.code !== 'credit' && m.code !== 'points';

const fromCode = (m) => (m ? m.charAt(0).toUpperCase() + m.slice(1).replace(/_/g, ' ') : '');
export const methodLabel = (m, name) => name || METHOD_LABELS[m] || fromCode(m || '');

// saleMethodsLabel names how a sale was paid ("Cash + UPI"). Sales without
// payment rows have only the old text ("cash+upi", or free text).
export function saleMethodsLabel(sale, label = methodLabel) {
  const rows = (sale?.payments || []).filter((p) => Number(p.amount) > 0);
  const names = rows.length ? rows.map((p) => label(p.method, p.methodName)) : (sale?.payment_method || '').split('+').map((m) => label(m.trim()));
  return [...new Set(names.filter(Boolean))].join(' + ');
}

// Industry P1 item 2 (D3, Q4): payments are recorded by the cashier and
// never verified by a bank or provider in this release. Every method, the
// shop's own included, except cash (and the on-account part and points,
// which are not money taken) is labelled "(recorded)".
export const isRecorded = (m) => !!m && m !== 'cash' && m !== 'credit' && m !== 'points';
export const RECORDED_HINT = 'Recorded by the cashier, not verified by a bank or payment provider.';
export const RECORDED_LEGEND = 'Payments are recorded by the cashier and are not verified by a bank or payment provider.';
export const paymentLabel = (m, name) => `${methodLabel(m, name)}${isRecorded(m) ? ' (recorded)' : ''}`;

// newIdempotencyKey for one-off money actions (collect a payment).
export function newKey() {
  if (globalThis.crypto?.randomUUID) return globalThis.crypto.randomUUID();
  return `${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

// formatDay shows a calendar day (YYYY-MM-DD, such as a due date) without
// moving it across midnight in the shop's time zone.
export function formatDay(day) {
  return day ? formatDate(`${day}T12:00:00Z`) : '';
}

// addDays returns YYYY-MM-DD n days after a YYYY-MM-DD day.
export function addDays(day, n) {
  const d = new Date(`${day}T12:00:00Z`);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}

// accountFor says whether a customer can buy on account at the till:
// { onAccount: {name, owes, limit} } or { accountProblem } with the reason.
// The server checks the permission and the limit again.
export function accountFor(customer, { canCredit, walkInId }) {
  if (!customer || String(customer.id) === String(walkInId)) return { onAccount: null, accountProblem: 'Choose a named customer to sell on credit (not Walk-in).' };
  if (!canCredit) return { onAccount: null, accountProblem: "Selling on credit needs the 'Sell on credit' permission. Ask the owner." };
  return {
    onAccount: { name: customer.name, owes: Number(customer.due) || 0, limit: customer.creditLimit == null ? null : Number(customer.creditLimit) },
    accountProblem: '',
  };
}
