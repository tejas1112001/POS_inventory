import { useCallback, useEffect, useMemo, useState } from 'react';
import { Pencil, Plus, Trash2 } from 'lucide-react';
import { FormSheet, SelectField, TextAreaField, TextField } from '@/components/kit/Form';
import { useConfirm } from '@/components/feedback/ConfirmDialog';
import { InlineAlert } from '@/components/feedback/InlineAlert';
import { Button } from '@/components/ui/button';
import { usePermission } from '@/context/PermissionContext';
import { formatCurrency, formatDate, todayInShop } from '@/lib/format';
import { categoryChoices, expenseBody } from '@/lib/profit';
import { api } from '@/services/api';
import { toast } from '../../../shared/toast/store';

const n = (v) => Number(v) || 0;

// ExpensesList: the shop's expenses in the report's period and store, with
// add, edit and delete for users with expenses:manage. onChanged reloads
// the report (its expense figures).
export default function ExpensesList({ from, to, storeId, stores, onChanged }) {
  const { hasPermission } = usePermission();
  const canManage = hasPermission('expenses', 'manage');
  const confirm = useConfirm();
  const [rows, setRows] = useState(null);
  const [error, setError] = useState('');
  const [editing, setEditing] = useState(null); // null closed, {} new, row to edit

  const qs = new URLSearchParams(Object.entries({ startDate: from, endDate: to, storeId }).filter(([, v]) => v)).toString();
  const load = useCallback(() => {
    setError('');
    api
      .get(`/api/expenses${qs ? `?${qs}` : ''}`, { quiet: true })
      .then((d) => setRows(d || []))
      .catch((err) => setError(err.message || 'Could not load the expenses.'));
  }, [qs]);
  useEffect(load, [load]);

  const total = useMemo(() => (rows || []).reduce((s, r) => s + n(r.amount), 0), [rows]);
  const cats = useMemo(() => categoryChoices((rows || []).map((r) => r.category)), [rows]);
  const storeOptions = [{ value: '', label: 'Whole shop (all stores)' }, ...stores.map((s) => ({ value: String(s.id), label: s.name }))];

  const save = async (values) => {
    const body = expenseBody(values);
    if (editing?.id) {
      await api.put(`/api/expenses/${editing.id}`, body, { quiet: true });
      toast.success('Expense saved.');
    } else {
      await api.post('/api/expenses', body, { quiet: true });
      toast.success('Expense added.');
    }
    load();
    onChanged?.();
  };

  const remove = async (r) => {
    const ok = await confirm({
      title: 'Delete this expense?',
      body: `${r.category}, ${formatCurrency(r.amount)} on ${formatDate(r.date)}. It is taken out of the profit & loss report.`,
      confirmLabel: 'Delete',
      destructive: true,
    });
    if (!ok) return;
    try {
      await api.delete(`/api/expenses/${r.id}`, { quiet: true });
      toast.success('Expense deleted.');
      load();
      onChanged?.();
    } catch (err) {
      toast.error(err.message || 'Could not delete the expense.');
    }
  };

  const defaults = editing?.id
    ? { date: editing.date, category: editing.category, amount: String(editing.amount), storeId: editing.storeId ? String(editing.storeId) : '', note: editing.note || '' }
    : { date: todayInShop(), category: '', amount: '', storeId: storeId || '', note: '' };

  const actions = (r) =>
    canManage && (
      <div className="flex shrink-0 gap-1">
        <Button type="button" variant="ghost" size="icon" className="size-9" aria-label={`Edit ${r.category} expense`} onClick={() => setEditing(r)}>
          <Pencil className="size-4" aria-hidden="true" />
        </Button>
        <Button type="button" variant="ghost" size="icon" className="size-9 text-danger hover:text-danger" aria-label={`Delete ${r.category} expense`} onClick={() => remove(r)}>
          <Trash2 className="size-4" aria-hidden="true" />
        </Button>
      </div>
    );

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-sm text-muted-foreground">
          Rent, salaries, electricity and other running costs. They are taken off the gross profit.
          {storeId ? ' Expenses of the whole shop show under All stores.' : ''}
        </p>
        {canManage && (
          <Button type="button" className="max-sm:h-11 max-sm:w-full" onClick={() => setEditing({})}>
            <Plus className="size-4" aria-hidden="true" /> Add expense
          </Button>
        )}
      </div>
      {error && <InlineAlert>{error}</InlineAlert>}
      {!rows && !error && <p className="py-8 text-center text-sm text-muted-foreground">Loading…</p>}
      {rows && rows.length === 0 && (
        <p className="rounded-xl border border-dashed py-10 text-center text-sm text-muted-foreground">No expenses in this period{canManage ? '. Add the first one.' : '.'}</p>
      )}
      {rows && rows.length > 0 && (
        <>
          <div className="hidden overflow-x-auto rounded-xl border md:block">
            <table className="w-full min-w-[40rem] text-sm">
              <thead className="bg-muted text-left text-xs font-semibold text-muted-foreground">
                <tr>
                  <th scope="col" className="px-3 py-2.5">Date</th>
                  <th scope="col" className="px-3 py-2.5">Category</th>
                  <th scope="col" className="px-3 py-2.5">Store</th>
                  <th scope="col" className="px-3 py-2.5">Note</th>
                  <th scope="col" className="px-3 py-2.5 text-right">Amount</th>
                  {canManage && (
                    <th scope="col" className="w-24 px-3 py-2.5">
                      <span className="sr-only">Actions</span>
                    </th>
                  )}
                </tr>
              </thead>
              <tbody className="divide-y">
                {rows.map((r) => (
                  <tr key={r.id} className="hover:bg-muted/40">
                    <td className="whitespace-nowrap px-3 py-2">{formatDate(r.date)}</td>
                    <td className="px-3 py-2 font-medium">{r.category}</td>
                    <td className="px-3 py-2 text-muted-foreground">{r.storeName || 'Whole shop'}</td>
                    <td className="max-w-[16rem] truncate px-3 py-2 text-muted-foreground" title={r.note}>
                      {r.note || '—'}
                    </td>
                    <td className="px-3 py-2 text-right font-semibold tabular-nums">{formatCurrency(r.amount)}</td>
                    {canManage && <td className="px-3 py-1">{actions(r)}</td>}
                  </tr>
                ))}
              </tbody>
              <tfoot className="border-t-2 bg-muted/60 font-semibold">
                <tr>
                  <td className="px-3 py-2.5" colSpan={4}>
                    Total <span className="font-normal text-muted-foreground">({rows.length})</span>
                  </td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{formatCurrency(total)}</td>
                  {canManage && <td />}
                </tr>
              </tfoot>
            </table>
          </div>
          <ul className="space-y-2 md:hidden">
            {rows.map((r) => (
              <li key={r.id} className="flex items-start gap-3 rounded-xl border bg-card p-3">
                <div className="min-w-0 flex-1">
                  <div className="flex items-baseline justify-between gap-2">
                    <p className="truncate font-semibold">{r.category}</p>
                    <p className="shrink-0 font-bold tabular-nums">{formatCurrency(r.amount)}</p>
                  </div>
                  <p className="text-xs text-muted-foreground">
                    {formatDate(r.date)} · {r.storeName || 'Whole shop'}
                  </p>
                  {r.note && <p className="mt-1 line-clamp-2 text-xs text-muted-foreground">{r.note}</p>}
                </div>
                {actions(r)}
              </li>
            ))}
            <li className="flex items-center justify-between rounded-xl bg-muted/70 px-3 py-2.5 text-sm font-semibold">
              <span>
                Total <span className="font-normal text-muted-foreground">({rows.length})</span>
              </span>
              <span className="tabular-nums">{formatCurrency(total)}</span>
            </li>
          </ul>
        </>
      )}

      <FormSheet
        open={!!editing}
        onOpenChange={(o) => !o && setEditing(null)}
        title={editing?.id ? 'Edit expense' : 'Add expense'}
        description="Money spent on running the shop, not on goods for sale (those are purchases)."
        defaultValues={defaults}
        onSubmit={save}
        submitLabel={editing?.id ? 'Save' : 'Add expense'}
      >
        <TextField name="date" label="Date" type="date" required />
        <TextField name="amount" label="Amount" type="number" inputMode="decimal" step="0.01" min="0.01" required rules={{ min: { value: 0.01, message: 'Enter an amount above zero.' } }} />
        <TextField name="category" label="Category" required wide list="expense-categories" maxLength={60} autoComplete="off" hint="Pick one or type your own." />
        <datalist id="expense-categories">
          {cats.map((c) => (
            <option key={c} value={c} />
          ))}
        </datalist>
        {stores.length > 1 && <SelectField name="storeId" label="Store" wide options={storeOptions} />}
        <TextAreaField name="note" label="Note" rows={2} />
      </FormSheet>
    </div>
  );
}
