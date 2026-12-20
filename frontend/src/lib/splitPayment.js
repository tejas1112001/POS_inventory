// Split payment (Finalize sale): a sale's total divided over rows of
// { method, name, amount, reference, received }. Amounts and received are
// the typed text. The "credit" row has no amount of its own: it takes what
// the other rows leave, on the customer's account. Sums are in paise, so
// 0.1 + 0.2 is 0.3.

const paise = (v) => Math.round((Number(v) || 0) * 100);
const isAccount = (r) => r.method === 'credit';

// splitTotals adds the rows up. left is what still has to be paid (below 0:
// too much); account is what goes on the customer's account.
export function splitTotals(total, rows) {
  const paid = rows.filter((r) => !isAccount(r)).reduce((s, r) => s + paise(r.amount), 0);
  const open = paise(total) - paid;
  const account = rows.some(isAccount) ? Math.max(open, 0) : 0;
  return { paid: paid / 100, account: account / 100, left: (open - account) / 100 };
}

// splitProblem is why the rows cannot be taken yet ('' = they can).
// storeCredit is the customer's balance; money formats an amount.
export function splitProblem(total, rows, { storeCredit = 0, money = String } = {}) {
  if (rows.length === 0) return 'Choose the payment methods.';
  for (const r of rows) {
    if (isAccount(r)) continue;
    if (!(paise(r.amount) > 0)) return `Enter the ${r.name} amount, or remove it.`;
    if (r.received && paise(r.received) < paise(r.amount)) return `The cash received is less than the ${r.name} amount.`;
  }
  const used = rows.filter((r) => r.method === 'store_credit').reduce((s, r) => s + paise(r.amount), 0);
  if (used > paise(storeCredit)) return `Only ${money(storeCredit)} of store credit is left.`;
  const { left, account } = splitTotals(total, rows);
  if (left > 0) return `${money(left)} is still to pay.`;
  if (left < 0) return `The payments are ${money(-left)} more than the total.`;
  if (rows.some(isAccount) && account === 0) return 'Nothing is left to put on account. Remove that row.';
  return '';
}

// toPayments is payments[] of POST /api/sales. The on-account row goes last
// without an amount: the server works it out.
export function toPayments(rows) {
  const out = rows
    .filter((r) => !isAccount(r))
    .map((r) => ({
      method: r.method,
      amount: paise(r.amount) / 100,
      ...(r.received ? { tendered: paise(r.received) / 100 } : {}),
      ...(r.reference?.trim() ? { reference: r.reference.trim() } : {}),
    }));
  if (rows.some(isAccount)) out.push({ method: 'credit' });
  return out;
}
