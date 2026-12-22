import { useCallback, useEffect, useMemo, useState } from 'react';
import { AlertTriangle, Coins, PackageOpen, PiggyBank, Receipt, TrendingUp } from 'lucide-react';
import ReportTabs from '@/components/layout/ReportTabs';
import ListPageShell from '@/components/layout/ListPageShell';
import { InlineAlert } from '@/components/feedback/InlineAlert';
import IconTile from '@/components/kit/IconTile';
import Panel from '@/components/kit/Panel';
import SegmentedControl from '@/components/kit/SegmentedControl';
import TabBar from '@/components/kit/TabBar';
import ReportSelect from '@/components/reports/ReportSelect';
import { ReportActions } from '@/components/reports/ReportToolbar';
import ProfitBreakdown from '@/components/reports/ProfitBreakdown';
import ExpensesList from '@/components/reports/ExpensesList';
import { DropdownRangeDatePicker } from '@/components/ui/dropdown-range-date-picker';
import { usePermission } from '@/context/PermissionContext';
import { formatCurrency, formatDate, todayInShop } from '@/lib/format';
import { fmtQty } from '@/lib/qty';
import { marginText, periodPresets, presetOf, profitClass } from '@/lib/profit';
import { cn } from '@/lib/utils';
import { api } from '@/services/api';

const n = (v) => Number(v) || 0;

// Kpi: a headline figure. Not StatCard: on a phone two of these sit side by
// side, so the icon goes above the label and the amount never gets cut.
function Kpi({ icon, tone, label, value, hint, valueClass }) {
  return (
    <div className="flex min-w-0 flex-col gap-1.5 rounded-2xl border bg-card bg-card-gradient p-3 shadow-xs sm:p-4">
      <div className="flex items-center gap-2">
        <IconTile icon={icon} tone={tone} size="sm" />
        <p className="min-w-0 text-xs font-medium leading-tight text-muted-foreground sm:text-sm">{label}</p>
      </div>
      <p className={cn('break-words text-lg font-extrabold tracking-tight text-navy tabular-nums sm:text-2xl', valueClass)}>{value}</p>
      {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
    </div>
  );
}

// Line: one line of the statement.
function Line({ label, value, strong, total, minus, hint, className }) {
  return (
    <div className={cn('flex items-baseline justify-between gap-3 py-2', strong && 'font-semibold', total && 'rounded-lg bg-muted/70 px-3', className)}>
      <span className="min-w-0">
        {label}
        {hint && <span className="block text-xs font-normal text-muted-foreground">{hint}</span>}
      </span>
      <span className={cn('shrink-0 tabular-nums', minus && n(value) !== 0 && 'text-muted-foreground')}>
        {minus && n(value) !== 0 ? '− ' : ''}
        {formatCurrency(value)}
      </span>
    </div>
  );
}

const BREAKDOWNS = [
  { key: 'category', label: 'By category' },
  { key: 'product', label: 'By product' },
  { key: 'variant', label: 'By option' },
];

// ProfitLoss (docs/PROFIT_LOSS_REPORT.md): Reports → Profit & loss. The
// server works the figures out from sales, returns, the cost price of what
// was sold, stock losses and expenses; this page shows them for a period
// and store, with the breakdowns and the expenses list.
export default function ProfitLoss() {
  const { hasPermission } = usePermission();
  const today = todayInShop();
  const presets = useMemo(() => periodPresets(today), [today]);
  const [range, setRange] = useState(() => ({ from: presets[1].from, to: presets[1].to }));
  const [storeId, setStoreId] = useState('all');
  const [stores, setStores] = useState([]);
  const [data, setData] = useState(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const [tab, setTab] = useState('category');
  const [reload, setReload] = useState(0);

  useEffect(() => {
    api
      .get('/api/stores', { quiet: true })
      .then((s) => setStores(s || []))
      .catch(() => {});
  }, []);

  const store = storeId === 'all' ? '' : storeId;
  const qs = useMemo(() => {
    const q = new URLSearchParams();
    if (range.from) q.set('startDate', range.from);
    if (range.to) q.set('endDate', range.to);
    if (store) q.set('storeId', store);
    return q.toString();
  }, [range, store]);

  useEffect(() => {
    let live = true;
    setLoading(true);
    setError('');
    api
      .get(`/api/reports/profit?${qs}`, { quiet: true })
      .then((d) => live && setData(d))
      .catch((e) => live && setError(e.message || 'The profit & loss report could not be loaded.'))
      .finally(() => live && setLoading(false));
    return () => {
      live = false;
    };
  }, [qs, reload]);
  const refresh = useCallback(() => setReload((x) => x + 1), []);

  const s = data?.summary;
  const l = data?.losses;
  const preset = presetOf(presets, range.from, range.to);
  const canExpenses = hasPermission('expenses', 'view');
  const tabs = [...BREAKDOWNS, ...(canExpenses ? [{ key: 'expenses', label: 'Expenses' }] : [])];
  const exportView = tab === 'expenses' ? 'category' : tab;
  const v = (x) => (loading && !data ? '…' : formatCurrency(x));
  const periodText = range.from && range.to ? (range.from === range.to ? formatDate(range.from) : `${formatDate(range.from)} – ${formatDate(range.to)}`) : 'All dates';
  const expenseMax = Math.max(1, ...(data?.expenses || []).map((g) => n(g.amount)));

  return (
    <ListPageShell scroll>
      <ReportTabs />
      <div className="space-y-4">
        {/* Filters and exports. */}
        <div className="flex flex-col gap-2 lg:flex-row lg:flex-wrap lg:items-center">
          <SegmentedControl
            label="Period"
            options={presets.map((p) => ({ value: p.value, label: p.label }))}
            value={preset}
            onChange={(val) => {
              const p = presets.find((x) => x.value === val);
              if (p) setRange({ from: p.from, to: p.to });
            }}
          />
          <div className="flex flex-wrap items-center gap-2">
            <DropdownRangeDatePicker
              placeholder="Pick dates"
              clearable={false}
              className="h-10 text-[13px] max-sm:flex-1 sm:h-9"
              value={range}
              max={today}
              onChange={({ from, to }) => setRange({ from, to })}
            />
            {stores.length > 1 && (
              <ReportSelect
                id="pl-store"
                label="Store"
                value={storeId}
                onChange={setStoreId}
                options={[{ value: 'all', label: 'All stores' }, ...stores.map((x) => ({ value: String(x.id), label: x.name }))]}
              />
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2 max-sm:[&>*]:flex-1 lg:ml-auto sm:[&>*]:h-9 sm:[&>*]:text-[13px]">
            <ReportActions server={{ path: '/api/reports/profit/export', qs: `?${qs}&view=${exportView}`, name: 'profit-loss' }} disabled={!data} />
          </div>
        </div>

        {error && <InlineAlert>{error}</InlineAlert>}
        {(data?.warnings || []).map((w) => (
          <InlineAlert key={w} kind="warning">
            {w}
          </InlineAlert>
        ))}

        {/* Headline figures. */}
        <section aria-label="Summary" className="grid grid-cols-2 gap-3 lg:grid-cols-3 2xl:grid-cols-6">
          <Kpi icon={Coins} tone="teal" label="Total sales" value={v(s?.netSales)} hint={s ? `${s.orders} order${s.orders === 1 ? '' : 's'} · after returns, without GST` : null} />
          <Kpi icon={PackageOpen} tone="amber" label="Purchase cost of items sold" value={v(s?.cogs)} hint={s ? `${fmtQty(s.itemsSold)} items sold` : null} />
          <Kpi icon={TrendingUp} tone="deep" label="Gross profit" value={v(s?.grossProfit)} valueClass={profitClass(s?.grossProfit)} hint={s ? `${marginText(s.grossMargin)} margin` : null} />
          <Kpi icon={Receipt} tone="muted" label="Expenses" value={v(s?.expenses)} hint={data ? `${data.expenses.length} categor${data.expenses.length === 1 ? 'y' : 'ies'}` : null} />
          <Kpi icon={AlertTriangle} tone="warn" label="Stock losses" value={v(s?.stockLosses)} hint="Write-offs, shortages, at cost" />
          <Kpi
            icon={PiggyBank}
            tone={s && n(s.netProfit) < 0 ? 'danger' : 'brand'}
            label={s && n(s.netProfit) < 0 ? 'Net loss' : 'Net profit'}
            value={v(s?.netProfit)}
            valueClass={profitClass(s?.netProfit)}
            hint={s ? `${marginText(s.netMargin)} of sales` : null}
          />
        </section>

        {s && (
          <div className="grid gap-4 lg:grid-cols-5">
            {/* The statement. */}
            <Panel title="Profit & loss statement" id="pl-statement" description={`${periodText} · amounts without GST`} className="lg:col-span-3">
              <div className="divide-y text-sm">
                <Line label="Sales" value={s.grossSales} />
                <Line label="Returns" value={s.returns} minus />
                <Line label="Net sales" value={s.netSales} strong total />
                <Line label="Purchase cost of the items sold" value={s.cogs} minus hint="At each product's cost price" />
                <Line label="Gross profit" value={s.grossProfit} strong total className={profitClass(s.grossProfit)} />
                {n(s.shipping) !== 0 && <Line label="Delivery charges collected" value={s.shipping} />}
                <Line label="Stock losses" value={s.stockLosses} minus />
                <Line label="Expenses" value={s.expenses} minus />
                <div className={cn('flex items-baseline justify-between gap-3 rounded-xl border-2 px-3 py-3 text-base font-bold', n(s.netProfit) < 0 ? 'border-danger/40 bg-danger-bg' : 'border-success/40 bg-success-bg')}>
                  <span>{n(s.netProfit) < 0 ? 'Net loss' : 'Net profit'}</span>
                  <span className={cn('tabular-nums', profitClass(s.netProfit))}>{formatCurrency(s.netProfit)}</span>
                </div>
              </div>
              <p className="mt-3 text-xs text-muted-foreground">
                Costs use each product&apos;s cost price as it is now, or the batch cost for products that track batches. Keep cost prices up to date
                for a true profit.
              </p>
            </Panel>

            <div className="grid content-start gap-4 lg:col-span-2">
              <Panel title="Expenses" id="pl-expenses" description={s.expenses > 0 ? `${formatCurrency(s.expenses)} in this period` : 'None in this period'}>
                {data.expenses.length === 0 ? (
                  <p className="text-sm text-muted-foreground">{canExpenses ? 'Add rent, salaries and other costs under the Expenses tab below.' : 'No expenses recorded.'}</p>
                ) : (
                  <ul className="space-y-2.5">
                    {data.expenses.map((g) => (
                      <li key={g.category}>
                        <div className="flex items-baseline justify-between gap-2 text-sm">
                          <span className="min-w-0 truncate">{g.category}</span>
                          <span className="shrink-0 font-semibold tabular-nums">{formatCurrency(g.amount)}</span>
                        </div>
                        <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-muted" aria-hidden="true">
                          <div className="h-full rounded-full bg-primary/70" style={{ width: `${(n(g.amount) * 100) / expenseMax}%` }} />
                        </div>
                      </li>
                    ))}
                  </ul>
                )}
              </Panel>
              <Panel title="Stock losses" id="pl-losses" description="At cost price">
                <div className="divide-y text-sm">
                  <Line label="Write-offs" value={l.writeOffs} hint="Expired, damaged, recalled, other" />
                  <Line label="Stock taken out by adjustments" value={l.adjustments} />
                  <Line label="Stock count shortages" value={l.countShortages} />
                </div>
                {(n(l.adjustmentsAdded) > 0 || n(l.countSurplus) > 0 || n(l.returnedToSupplier) > 0) && (
                  <p className="mt-2 text-xs text-muted-foreground">
                    Not counted as a gain or loss: {formatCurrency(l.adjustmentsAdded)} added by adjustments, {formatCurrency(l.countSurplus)} found by counts,{' '}
                    {formatCurrency(l.returnedToSupplier)} returned to suppliers.
                  </p>
                )}
              </Panel>
              <Panel title="For reference" id="pl-reference" description="Not part of the profit">
                <div className="divide-y text-sm">
                  <Line label="Purchases made" value={s.purchases} hint="Goods bought; profit counts only what was sold" />
                  <Line label="GST collected" value={s.taxCollected} hint="Owed to the government, less returns" />
                </div>
              </Panel>
            </div>
          </div>
        )}

        {/* Breakdowns and expenses. */}
        <section className="rounded-2xl border bg-card p-3 shadow-xs sm:p-4" aria-label="Details">
          <TabBar label="Profit details" tabs={tabs} value={tab} onChange={setTab} className="mb-3" />
          {tab === 'category' && <ProfitBreakdown kind="category" rows={data?.categories} loading={loading} />}
          {tab === 'product' && <ProfitBreakdown kind="product" rows={data?.products} loading={loading} />}
          {tab === 'variant' && <ProfitBreakdown kind="variant" rows={data?.variants} loading={loading} />}
          {tab === 'expenses' && canExpenses && <ExpensesList from={range.from} to={range.to} storeId={store} stores={stores} onChanged={refresh} />}
        </section>
      </div>
    </ListPageShell>
  );
}
