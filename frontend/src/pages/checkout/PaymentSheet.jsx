import { useEffect, useRef, useState } from 'react';
import { Calculator, CheckCircle2, Gift, Loader2, NotebookPen, Split, X } from 'lucide-react';
import { InlineAlert } from '@/components/feedback/InlineAlert';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { currencySymbol, formatCurrency, todayInShop } from '@/lib/format';
import { addDays } from '@/lib/payments';
import { splitProblem, splitTotals, toPayments } from '@/lib/splitPayment';
import { cn } from '@/lib/utils';
import TotalCard from '@/components/kit/TotalCard';
import ChoiceButton from '@/components/kit/ChoiceButton';
import QuickButton from '@/components/kit/QuickButton';
import { methodIcon } from '@/components/pos/methodIcons';
import { usePaymentMethods } from '@/hooks/usePaymentMethods';
import { parseAmount } from './useCheckout';
import { api } from '@/services/api';

// Store credit (industry P1 item 9, A22): offered by the till itself, for a
// named customer with a balance.
const STORE_CREDIT = { code: 'store_credit', name: 'Store credit', icon: 'gift', askReference: false };
const NOTES = [50, 100, 200, 500, 2000];
const digits = (v) => v.replace(/[^0-9.]/g, '');

let rowSeq = 0;

// PaymentSheet ("Finalize sale") is the payment window of both tills. Pick
// one of the shop's payment methods and press Process Payment: the sale is
// paid in full with it. Two things are there only when asked for:
//  - "Calculate change" (cash): the cash received and the change to give
//  - "Split payment": a row with its own amount per method and the balance
//
// Credit puts the sale (or, in a split, what the other rows leave) on the
// customer's account. onAccount describes that customer; without it
// accountProblem says why credit cannot be used. The server checks the
// credit limit; its answer is shown here and the window stays open.
// Pressing Process Payment again reuses the same sale key (never charged
// twice). creditCustomer (a named customer's id) offers their store credit.
export default function PaymentSheet({ open, onClose, total, customerEmail = '', onPay, onAccount = null, accountProblem = '', creditCustomer = null }) {
  const { active, reload } = usePaymentMethods();
  const [creditLeft, setCreditLeft] = useState(0);
  const [picked, setPicked] = useState('');
  const [reference, setReference] = useState('');
  const [received, setReceived] = useState(null); // null: change not asked for
  const [split, setSplit] = useState(false);
  const [rows, setRows] = useState([]); // split: {id, method, name, icon, askReference, amount, reference, received}
  const [dueDate, setDueDate] = useState('');
  const [email, setEmail] = useState(customerEmail);
  const [notesOpen, setNotesOpen] = useState(false);
  const [paymentNote, setPaymentNote] = useState('');
  const [saleNote, setSaleNote] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const tilesRef = useRef(null);
  const focusRow = useRef(null); // the split row whose amount gets the focus

  useEffect(() => {
    if (!open) return;
    reload();
    setPicked('');
    setReference('');
    setReceived(null);
    setSplit(false);
    setRows([]);
    setDueDate(addDays(todayInShop(), 30));
    setError('');
    setEmail(customerEmail);
  }, [open, customerEmail, reload]);

  useEffect(() => {
    setCreditLeft(0);
    if (!open || !creditCustomer) return undefined;
    let live = true;
    api
      .get(`/api/customers/${creditCustomer}/store-credit`, { quiet: true })
      .then((r) => live && setCreditLeft(Number(r.balance) || 0))
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [open, creditCustomer]);

  const tiles = creditLeft > 0 ? [...active, STORE_CREDIT] : active;
  const method = tiles.find((m) => m.code === picked) || tiles[0];
  const type = method.code;
  const change = parseAmount(received ?? '') - total;
  const totals = splitTotals(total, rows);
  const problem = split ? splitProblem(total, rows, { storeCredit: creditLeft, money: formatCurrency }) : '';
  const onCredit = split ? totals.account : type === 'credit' ? total : 0;

  const newRow = (m, amount) => {
    const id = ++rowSeq;
    focusRow.current = id;
    return { id, method: m.code, name: m.name, icon: m.icon, askReference: m.askReference, amount: amount > 0 ? String(amount) : '', reference: '', received: null };
  };

  const pick = (m) => {
    setError('');
    if (m.code === 'credit' && !onAccount) {
      setError(accountProblem || 'Choose a named customer to sell on credit.');
      return;
    }
    if (!split) {
      setPicked(m.code);
      setReference('');
      setReceived(null);
      return;
    }
    if ((m.code === 'credit' || m.code === 'store_credit') && rows.some((r) => r.method === m.code)) return;
    // A new row starts with what is left to pay.
    const left = Math.max(totals.left, 0);
    setRows((rs) => [...rs, newRow(m, m.code === 'store_credit' ? Math.min(left, creditLeft) : left)]);
  };

  const startSplit = () => {
    setError('');
    setSplit(true);
    const first = type === 'credit' ? active.find((m) => m.code !== 'credit') : method;
    setRows([newRow(first, type === 'store_credit' ? Math.min(total, creditLeft) : 0)]);
  };

  const stopSplit = () => {
    setError('');
    setSplit(false);
    setRows([]);
  };

  const setRow = (id, patch) => {
    setError('');
    setRows((rs) => rs.map((r) => (r.id === id ? { ...r, ...patch } : r)));
  };

  // single is the whole total by the chosen method, as payments[].
  const single = () => {
    if (!(total > 0)) return [];
    if (type === 'credit') return [{ method: 'credit' }];
    if (type === 'store_credit' && creditLeft < total) throw new Error(`Only ${formatCurrency(creditLeft)} of store credit is left. Use Split payment for the rest.`);
    const cash = type === 'cash' && received ? parseAmount(received) : null;
    if (cash !== null && change < -0.004) throw new Error(`${formatCurrency(-change)} is still to pay. Use Split payment to take the rest another way.`);
    return [{ method: type, amount: total, ...(cash !== null ? { tendered: cash } : {}), ...(reference.trim() ? { reference: reference.trim() } : {}) }];
  };

  const submit = async (e) => {
    e?.preventDefault();
    if (busy) return;
    let payments;
    try {
      if (problem) throw new Error(problem);
      payments = split ? toPayments(rows) : single();
      if (onCredit > 0 && !/^\d{4}-\d{2}-\d{2}$/.test(dueDate)) throw new Error('Choose the date the credit is due.');
      if (email.trim() && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())) throw new Error('Enter a valid email address, or leave it empty.');
    } catch (err) {
      setError(err.message);
      return;
    }
    setBusy(true);
    setError('');
    try {
      await onPay({ payments, ...(onCredit > 0 ? { dueDate } : {}), paymentNote, saleNote, receiptEmail: email.trim() });
    } catch (err) {
      setError(err.message || 'The sale could not be saved.');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={(o) => !o && !busy && onClose()}>
      <DialogContent
        sheet
        className="sm:max-w-xl"
        onOpenAutoFocus={(e) => {
          // On the method, not the button: a stray Enter from a scanner must not finish the sale.
          e.preventDefault();
          tilesRef.current?.querySelector('button')?.focus();
        }}
      >
        <form
          onSubmit={submit}
          onKeyDown={(e) => {
            if (!e.repeat && (e.key === 'F10' || (e.key === 'Enter' && (e.ctrlKey || e.metaKey)))) submit(e);
          }}
          noValidate
          className="grid gap-4"
        >
          <DialogHeader>
            <DialogTitle>Finalize sale</DialogTitle>
            <DialogDescription className="sr-only">Payment method, split payment and the receipt email.</DialogDescription>
          </DialogHeader>

          <TotalCard label="Total to pay" value={formatCurrency(total)} large />

          <div className="min-w-0">
            <div className="mb-1.5 flex min-h-9 items-center justify-between gap-2">
              <span className="text-sm font-medium">{split ? 'Add a payment' : 'Payment method'}</span>
              <Button type="button" variant="outline" size="sm" onClick={split ? stopSplit : startSplit} disabled={busy || !(total > 0)} aria-pressed={split}>
                {split ? <X className="size-4" aria-hidden="true" /> : <Split className="size-4" aria-hidden="true" />}
                {split ? 'Cancel split' : 'Split payment'}
              </Button>
            </div>
            <div ref={tilesRef} className="grid grid-cols-3 gap-2 sm:grid-cols-4" role={split ? 'group' : 'radiogroup'} aria-label={split ? 'Add a payment' : 'Payment method'}>
              {tiles.map((m) => (
                <ChoiceButton
                  key={m.code}
                  {...(split ? { role: undefined, 'aria-checked': undefined } : {})}
                  selected={!split && type === m.code}
                  icon={m.code === 'store_credit' ? Gift : methodIcon(m.icon)}
                  onClick={() => pick(m)}
                  className={cn('min-h-14 min-w-0 px-1.5 text-center leading-tight break-words', m.code === 'credit' && !onAccount && 'opacity-50')}
                >
                  {m.name}
                </ChoiceButton>
              ))}
            </div>
          </div>

          {split ? (
            <div className="space-y-2">
              <ul className="divide-y rounded-xl border bg-card" aria-label="Payments">
                {rows.map((r) => (
                  <SplitRow key={r.id} row={r} account={totals.account} focusRow={focusRow} onChange={(patch) => setRow(r.id, patch)} onRemove={() => setRows((rs) => rs.filter((x) => x.id !== r.id))} />
                ))}
                {rows.length === 0 && <li className="px-3 py-4 text-center text-sm text-muted-foreground">Choose a payment method above.</li>}
              </ul>
              <div
                className={cn('flex items-center justify-between rounded-xl border px-4 py-2.5', totals.left === 0 ? 'border-success/40 bg-success-bg' : 'border-warning/40 bg-warning-bg')}
                role="status"
              >
                <span className="text-sm font-medium">{totals.left < 0 ? 'Too much by' : 'Remaining balance'}</span>
                <span className="text-xl font-bold tabular-nums">{formatCurrency(Math.abs(totals.left))}</span>
              </div>
              {problem && totals.left === 0 && <p className="text-sm text-warning-fg">{problem}</p>}
            </div>
          ) : (
            <>
              {type === 'cash' &&
                total > 0 &&
                (received === null ? (
                  <button type="button" onClick={() => setReceived('')} className="inline-flex min-h-10 items-center gap-1.5 justify-self-start text-sm font-medium text-primary hover:underline">
                    <Calculator className="size-4" aria-hidden="true" /> Calculate change
                  </button>
                ) : (
                  <CashReceived total={total} value={received} change={change} onChange={setReceived} onClose={() => setReceived(null)} />
                ))}
              {method.askReference && (
                <label className="block space-y-1.5 text-sm font-medium">
                  <span>
                    {method.name} reference <span className="font-normal text-muted-foreground">(optional)</span>
                  </span>
                  <Input value={reference} maxLength={100} autoComplete="off" onChange={(e) => setReference(e.target.value)} className="h-11" />
                </label>
              )}
              {type === 'store_credit' && <p className="text-sm text-muted-foreground">Store credit available: {formatCurrency(creditLeft)}</p>}
            </>
          )}

          {onCredit > 0 && onAccount && <AccountNote customer={onAccount} amount={onCredit} dueDate={dueDate} onDueDate={setDueDate} />}

          <div className="space-y-1.5">
            <label htmlFor="pay-email" className="text-sm font-medium">
              Email the receipt to <span className="font-normal text-muted-foreground">(optional)</span>
            </label>
            <Input id="pay-email" type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="customer@example.com" autoComplete="off" className="h-11" />
          </div>

          {notesOpen ? (
            <div className="grid gap-3 sm:grid-cols-2">
              <div className="space-y-1.5">
                <label htmlFor="pay-note" className="text-sm font-medium">Payment note</label>
                <textarea id="pay-note" rows={2} maxLength={1000} value={paymentNote} onChange={(e) => setPaymentNote(e.target.value)} className="w-full rounded-lg border border-input bg-card px-3 py-2 text-sm" />
              </div>
              <div className="space-y-1.5">
                <label htmlFor="sale-note" className="text-sm font-medium">Sale note</label>
                <textarea id="sale-note" rows={2} maxLength={1000} value={saleNote} onChange={(e) => setSaleNote(e.target.value)} className="w-full rounded-lg border border-input bg-card px-3 py-2 text-sm" />
              </div>
            </div>
          ) : (
            <button type="button" onClick={() => setNotesOpen(true)} className="inline-flex min-h-10 items-center gap-1.5 justify-self-start text-sm font-medium text-primary hover:underline">
              <NotebookPen className="size-4" aria-hidden="true" /> Add note
            </button>
          )}

          <DialogFooter className="flex-col sm:flex-col">
            {error && <InlineAlert>{error}</InlineAlert>}
            <div className="flex justify-end gap-2 max-sm:[&>*]:flex-1">
              <Button type="button" variant="outline" className="h-11 sm:min-w-28" onClick={onClose} disabled={busy}>
                Cancel
              </Button>
              <Button type="submit" className="h-11 font-bold sm:min-w-52" disabled={busy || !!problem}>
                {busy ? <Loader2 className="size-4 animate-spin" aria-hidden="true" /> : <CheckCircle2 className="size-4" aria-hidden="true" />}
                Process Payment
              </Button>
            </div>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

// CashReceived: shown only when the cashier asks for the change.
function CashReceived({ total, value, change, onChange, onClose }) {
  return (
    <div className="space-y-2 rounded-xl border bg-muted/40 p-3">
      <div className="flex items-center justify-between gap-2">
        <label htmlFor="pay-received" className="text-sm font-medium">
          Cash received
        </label>
        <button type="button" onClick={onClose} aria-label="Hide cash received" className="rounded-md p-1.5 text-muted-foreground hover:bg-accent">
          <X className="size-4" aria-hidden="true" />
        </button>
      </div>
      <Input
        id="pay-received"
        autoFocus
        inputMode="decimal"
        autoComplete="off"
        placeholder="0.00"
        value={value}
        onChange={(e) => onChange(digits(e.target.value))}
        className="h-12 text-right text-xl font-semibold tabular-nums"
      />
      <div className="grid grid-cols-3 gap-2 sm:grid-cols-6" role="group" aria-label="Quick cash">
        <QuickButton onClick={() => onChange(total.toFixed(2))}>Exact</QuickButton>
        {NOTES.map((n) => (
          <QuickButton key={n} onClick={() => onChange(String(n))}>
            {currencySymbol()}
            {n}
          </QuickButton>
        ))}
      </div>
      {value !== '' && (
        <div className={cn('flex items-center justify-between rounded-lg border px-4 py-2.5', change < -0.004 ? 'border-warning/40 bg-warning-bg' : 'bg-card')} aria-live="polite">
          <span className="text-sm font-medium">{change < -0.004 ? 'Still to pay' : 'Change to give'}</span>
          <span className="text-2xl font-bold tabular-nums">{formatCurrency(Math.abs(change))}</span>
        </div>
      )}
    </div>
  );
}

// SplitRow: one payment of a split. The on-account row has no amount to
// type: it takes what the others leave.
function SplitRow({ row, account, focusRow, onChange, onRemove }) {
  const Icon = row.method === 'store_credit' ? Gift : methodIcon(row.icon);
  const input = useRef(null);
  useEffect(() => {
    if (focusRow.current !== row.id) return;
    focusRow.current = null;
    input.current?.focus();
    input.current?.select();
  }, [focusRow, row.id]);
  const cash = row.method === 'cash';
  const back = parseAmount(row.received ?? '') - parseAmount(row.amount);
  return (
    <li className="space-y-2 px-3 py-2.5">
      <div className="flex items-center gap-2">
        <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
        <span className="min-w-0 flex-1 truncate text-sm font-medium">{row.name}</span>
        {row.method === 'credit' ? (
          <span className="px-3 text-base font-semibold tabular-nums">{formatCurrency(account)}</span>
        ) : (
          <Input
            ref={input}
            aria-label={`${row.name} amount`}
            inputMode="decimal"
            autoComplete="off"
            placeholder="0.00"
            value={row.amount}
            onChange={(e) => onChange({ amount: digits(e.target.value) })}
            className="h-11 w-32 text-right text-base font-semibold tabular-nums"
          />
        )}
        <button type="button" onClick={onRemove} aria-label={`Remove ${row.name} payment`} className="rounded-md p-2 text-muted-foreground hover:bg-accent">
          <X className="size-4" aria-hidden="true" />
        </button>
      </div>
      {row.askReference && (
        <Input aria-label={`${row.name} reference`} placeholder="Reference (optional)" maxLength={100} autoComplete="off" value={row.reference} onChange={(e) => onChange({ reference: e.target.value })} className="h-10" />
      )}
      {cash && row.received === null && (
        <button type="button" onClick={() => onChange({ received: '' })} className="inline-flex min-h-8 items-center gap-1.5 text-xs font-medium text-primary hover:underline">
          <Calculator className="size-3.5" aria-hidden="true" /> Calculate change
        </button>
      )}
      {cash && row.received !== null && (
        <div className="flex items-center gap-2 text-sm">
          <Input
            autoFocus
            aria-label="Cash received"
            inputMode="decimal"
            autoComplete="off"
            placeholder="Cash received"
            value={row.received}
            onChange={(e) => onChange({ received: digits(e.target.value) })}
            className="h-10 w-36 text-right tabular-nums"
          />
          {row.received !== '' && back >= 0 && (
            <span aria-live="polite">
              Change <strong className="tabular-nums">{formatCurrency(back)}</strong>
            </span>
          )}
        </div>
      )}
    </li>
  );
}

// AccountNote: what goes on the customer's account and when it is due. The
// room under the limit is from the customer list, so it only warns: the
// server decides.
function AccountNote({ customer, amount, dueDate, onDueDate }) {
  const room = customer.limit == null ? 0 : Math.max(customer.limit - customer.owes, 0);
  return (
    <div className="space-y-2 rounded-xl border bg-card px-3 py-2.5 text-sm">
      <p>
        <strong className="tabular-nums">{formatCurrency(amount)}</strong> goes on {customer.name}&apos;s account.
        {customer.owes > 0 && <span className="text-muted-foreground"> Already owes {formatCurrency(customer.owes)}.</span>}
      </p>
      {amount > room + 0.004 && (
        <p className="text-warning-fg">
          {customer.limit == null ? 'This customer has no credit limit, so the sale will be refused. Set one on the customer’s page.' : `Only ${formatCurrency(room)} is left of the ${formatCurrency(customer.limit)} credit limit.`}
        </p>
      )}
      <div className="flex items-center gap-2">
        <label htmlFor="pay-due">Due by</label>
        <Input id="pay-due" type="date" value={dueDate} min={todayInShop()} onChange={(e) => onDueDate(e.target.value)} className="h-10 w-44" />
      </div>
    </div>
  );
}
