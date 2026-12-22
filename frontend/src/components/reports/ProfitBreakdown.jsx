import { useMemo, useState } from 'react';
import SearchBox from '@/components/kit/SearchBox';
import ReportSelect from '@/components/reports/ReportSelect';
import { Button } from '@/components/ui/button';
import { formatCurrency } from '@/lib/format';
import { fmtQty } from '@/lib/qty';
import { SORTS, filterRows, marginText, profitClass, sortRows } from '@/lib/profit';
import { cn } from '@/lib/utils';

const PAGE = 25;
const n = (v) => Number(v) || 0;

function NoCostBadge({ className }) {
  return (
    <span className={cn('inline-flex shrink-0 items-center rounded-full bg-warning-bg px-2 py-0.5 text-[11px] font-semibold text-warning-fg', className)} title="No cost price: its cost counts as zero">
      No cost price
    </span>
  );
}

// sub is the grey line under a row's name.
function sub(kind, r) {
  if (kind === 'category') return `${r.items || 0} product${r.items === 1 ? '' : 's'}`;
  if (kind === 'variant') return [r.variant, r.sku, r.category].filter(Boolean).join(' · ');
  return r.category;
}

// ProfitBreakdown: one breakdown of the report (categories, products or
// options) with search, sort and "Show more". A table from 768 px, cards
// on phones. Totals are those of the rows that match the search.
export default function ProfitBreakdown({ kind, rows, loading }) {
  const [q, setQ] = useState('');
  const [by, setBy] = useState('revenue');
  const [shown, setShown] = useState(PAGE);

  const list = useMemo(() => sortRows(filterRows(rows || [], q), by), [rows, q, by]);
  const totals = useMemo(
    () => list.reduce((t, r) => ({ revenue: t.revenue + n(r.revenue), cost: t.cost + n(r.cost), profit: t.profit + n(r.profit), qty: t.qty + n(r.netQty) }), { revenue: 0, cost: 0, profit: 0, qty: 0 }),
    [list]
  );
  const page = list.slice(0, shown);
  const placeholder = kind === 'category' ? 'Search categories…' : kind === 'variant' ? 'Search product, option or SKU…' : 'Search products or categories…';
  const totalMargin = totals.revenue > 0 ? (totals.profit * 100) / totals.revenue : null;

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <SearchBox
          size="sm"
          value={q}
          onChange={(v) => {
            setQ(v);
            setShown(PAGE);
          }}
          placeholder={placeholder}
          label={placeholder}
          className="min-w-0 flex-1 sm:max-w-xs"
        />
        <ReportSelect id={`pl-sort-${kind}`} label="Sort" value={by} onChange={setBy} options={SORTS} className="sm:ml-auto" />
      </div>

      {loading && !rows ? (
        <p className="py-8 text-center text-sm text-muted-foreground">Loading…</p>
      ) : list.length === 0 ? (
        <p className="rounded-xl border border-dashed py-10 text-center text-sm text-muted-foreground">
          {q ? 'Nothing matches your search.' : 'Nothing was sold in this period.'}
        </p>
      ) : (
        <>
          {/* Tables from 768 px. */}
          <div className="hidden overflow-x-auto rounded-xl border md:block">
            <table className="w-full min-w-[52rem] text-sm">
              <thead className="bg-muted text-xs font-semibold text-muted-foreground">
                <tr>
                  <th scope="col" className="px-3 py-2.5 text-left">
                    {kind === 'category' ? 'Category' : kind === 'variant' ? 'Product option' : 'Product'}
                  </th>
                  <th scope="col" className="px-3 py-2.5 text-right">Sold</th>
                  <th scope="col" className="px-3 py-2.5 text-right">Avg selling price</th>
                  <th scope="col" className="px-3 py-2.5 text-right">Avg purchase price</th>
                  <th scope="col" className="px-3 py-2.5 text-right">Revenue</th>
                  <th scope="col" className="px-3 py-2.5 text-right">Cost</th>
                  <th scope="col" className="px-3 py-2.5 text-right">Profit</th>
                  <th scope="col" className="px-3 py-2.5 text-right">Margin</th>
                </tr>
              </thead>
              <tbody className="divide-y">
                {page.map((r) => (
                  <tr key={r.key} className="hover:bg-muted/40">
                    <td className="max-w-[18rem] px-3 py-2.5">
                      <div className="flex items-center">
                        <span className="truncate font-medium">{r.name || '—'}</span>
                        {r.noCost && <NoCostBadge className="ml-1.5" />}
                      </div>
                      {sub(kind, r) && <div className="truncate text-xs text-muted-foreground">{sub(kind, r)}</div>}
                    </td>
                    <td className="px-3 py-2.5 text-right tabular-nums">
                      {fmtQty(r.netQty)}
                      {n(r.returnedQty) > 0 && <div className="text-xs text-muted-foreground">{fmtQty(r.returnedQty)} returned</div>}
                    </td>
                    <td className="px-3 py-2.5 text-right tabular-nums">{formatCurrency(r.avgPrice)}</td>
                    <td className="px-3 py-2.5 text-right tabular-nums">{formatCurrency(r.avgCost)}</td>
                    <td className="px-3 py-2.5 text-right tabular-nums">{formatCurrency(r.revenue)}</td>
                    <td className="px-3 py-2.5 text-right tabular-nums">{formatCurrency(r.cost)}</td>
                    <td className={cn('px-3 py-2.5 text-right font-semibold tabular-nums', profitClass(r.profit))}>{formatCurrency(r.profit)}</td>
                    <td className={cn('px-3 py-2.5 text-right tabular-nums', profitClass(r.profit))}>{marginText(r.margin)}</td>
                  </tr>
                ))}
              </tbody>
              <tfoot className="border-t-2 bg-muted/60 font-semibold">
                <tr>
                  <td className="px-3 py-2.5">
                    Total <span className="font-normal text-muted-foreground">({list.length})</span>
                  </td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{fmtQty(totals.qty)}</td>
                  <td colSpan={2} />
                  <td className="px-3 py-2.5 text-right tabular-nums">{formatCurrency(totals.revenue)}</td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{formatCurrency(totals.cost)}</td>
                  <td className={cn('px-3 py-2.5 text-right tabular-nums', profitClass(totals.profit))}>{formatCurrency(totals.profit)}</td>
                  <td className={cn('px-3 py-2.5 text-right tabular-nums', profitClass(totals.profit))}>{marginText(totalMargin)}</td>
                </tr>
              </tfoot>
            </table>
          </div>

          {/* Cards on phones. */}
          <ul className="space-y-2 md:hidden">
            {page.map((r) => (
              <li key={r.key} className="rounded-xl border bg-card p-3">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <p className="line-clamp-2 font-semibold leading-snug">{r.name || '—'}</p>
                    {sub(kind, r) && <p className="truncate text-xs text-muted-foreground">{sub(kind, r)}</p>}
                    {r.noCost && (
                      <div className="mt-1">
                        <NoCostBadge />
                      </div>
                    )}
                  </div>
                  <div className="shrink-0 text-right">
                    <p className={cn('text-base font-bold tabular-nums', profitClass(r.profit))}>{formatCurrency(r.profit)}</p>
                    <p className={cn('text-xs tabular-nums', profitClass(r.profit) || 'text-muted-foreground')}>{marginText(r.margin)} margin</p>
                  </div>
                </div>
                <dl className="mt-3 grid grid-cols-3 gap-x-2 gap-y-2 border-t pt-2.5 text-xs">
                  <div>
                    <dt className="text-muted-foreground">Sold</dt>
                    <dd className="font-medium tabular-nums">
                      {fmtQty(r.netQty)}
                      {n(r.returnedQty) > 0 && <span className="text-muted-foreground"> ({fmtQty(r.returnedQty)} ret.)</span>}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-muted-foreground">Avg sell</dt>
                    <dd className="font-medium tabular-nums">{formatCurrency(r.avgPrice)}</dd>
                  </div>
                  <div>
                    <dt className="text-muted-foreground">Avg cost</dt>
                    <dd className="font-medium tabular-nums">{formatCurrency(r.avgCost)}</dd>
                  </div>
                  <div>
                    <dt className="text-muted-foreground">Revenue</dt>
                    <dd className="font-medium tabular-nums">{formatCurrency(r.revenue)}</dd>
                  </div>
                  <div>
                    <dt className="text-muted-foreground">Cost</dt>
                    <dd className="font-medium tabular-nums">{formatCurrency(r.cost)}</dd>
                  </div>
                </dl>
              </li>
            ))}
            <li className="flex items-center justify-between rounded-xl bg-muted/70 px-3 py-2.5 text-sm font-semibold">
              <span>
                Total profit <span className="font-normal text-muted-foreground">({list.length})</span>
              </span>
              <span className={cn('tabular-nums', profitClass(totals.profit))}>{formatCurrency(totals.profit)}</span>
            </li>
          </ul>

          {list.length > shown && (
            <div className="flex justify-center">
              <Button type="button" variant="outline" className="max-sm:h-11 max-sm:w-full" onClick={() => setShown((s) => s + PAGE)}>
                Show more ({list.length - shown} left)
              </Button>
            </div>
          )}
        </>
      )}
    </div>
  );
}
