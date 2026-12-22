import { ExternalLink, Plus, RotateCcw, X } from 'lucide-react';
import { Link } from 'react-router-dom';
import { Button } from '@/components/ui/button';
import { formatCurrency } from '@/lib/format';
import { mrpWarning } from '@/lib/mrp';
import { fmtQty } from '@/lib/qty';
import { cn } from '@/lib/utils';
import { MAX_VARIANTS, canRemove, newRow, totalStock } from '@/lib/variantRows';
import { MiniField } from './MiniField';
import { inputProps, miniInputCls, moneyAttrs, qtyAttrs } from '@/lib/miniInputs';
import { toast } from '../../../shared/toast/store';

const rowLabel = (row, columns) => columns.map((k) => (row.attrs?.[k] || '').trim()).filter(Boolean).join(' / ');

// VariantRowsEditor: the Variants table of the Edit Product form (variable
// products). Each saved variant's Size/Colour, SKU, barcode, prices and
// low-stock alert can change; its stock is shown, never edited (Stock
// Adjustments). "+ Add variant" adds one with opening stock; × marks one
// for removal (Undo until saved), not while it has stock.
export default function VariantRowsEditor({
  productId,
  rows,
  onChange,
  columns,
  defs = {},
  stores,
  storeId,
  onStoreChange,
  fractional,
  problems = {},
  tax,
  canAdjust,
}) {
  const update = (key, patch) => onChange(rows.map((r) => (r.key === key ? { ...r, ...patch } : r)));
  const setAttr = (row, k, v) => update(row.key, { attrs: { ...row.attrs, [k]: v } });
  const setAlert = (row, v) => update(row.key, { alerts: { ...row.alerts, [storeId]: v } });
  const add = () => {
    const live = rows.filter((r) => !r.removed);
    onChange([...rows, newRow(live[live.length - 1])]);
  };
  const remove = (row) => (row.id ? update(row.key, { removed: true }) : onChange(rows.filter((r) => r.key !== row.key)));
  const live = rows.filter((r) => !r.removed).length;
  const store = stores.find((s) => String(s.id) === String(storeId));
  const labelOf = (k) => defs[k]?.label || k;

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <label htmlFor="variant-store" className="text-muted-foreground">
          Stock and alerts for
        </label>
        {stores.length > 1 ? (
          <select id="variant-store" className={cn(miniInputCls, 'w-auto max-w-full')} value={storeId} onChange={(e) => onStoreChange(e.target.value)}>
            {stores.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </select>
        ) : (
          <span id="variant-store" className="font-medium">
            {store?.name || 'No store yet'}
          </span>
        )}
      </div>

      <ul className="space-y-3" aria-label="Variants">
        {rows.map((row, i) => {
          const err = problems[row.key] || {};
          const idp = (f) => `vr-${row.key}-${f}`;
          const removable = canRemove(row, rows);
          const here = Number(row.stock?.[storeId]) || 0;
          const all = totalStock(row);
          const warn = mrpWarning({ price: row.price, mrp: row.mrp, taxRate: tax?.rate, taxType: tax?.type, pricesIncludeTax: tax?.pricesIncludeTax }, formatCurrency);
          const title = rowLabel(row, columns) || row.sku || (row.id ? `Variant ${i + 1}` : 'New variant');

          if (row.removed) {
            return (
              <li key={row.key} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-dashed bg-muted/50 px-3 py-2 text-sm">
                <span>
                  <span className="font-medium line-through">{title}</span>
                  <span className="text-muted-foreground"> will be removed when you save</span>
                </span>
                <Button type="button" variant="outline" size="sm" className="max-sm:h-11" onClick={() => update(row.key, { removed: false })}>
                  <RotateCcw className="size-4" aria-hidden="true" /> Undo
                </Button>
              </li>
            );
          }

          return (
            <li key={row.key} className={cn('rounded-xl border p-3', !row.id && 'border-primary/40 bg-primary/5')}>
              <div className="mb-2 flex flex-wrap items-start justify-between gap-2">
                <div className="min-w-0">
                  <p className="truncate text-sm font-semibold">
                    {title}
                    {!row.id && <span className="ml-2 rounded bg-primary/10 px-1.5 py-0.5 text-xs font-medium text-primary">New</span>}
                  </p>
                  {row.id && (
                    <p className="text-xs text-muted-foreground">
                      Stock: <span className={cn('font-medium tabular-nums', here <= 0 && 'text-danger-fg')}>{fmtQty(here)}</span> here
                      {stores.length > 1 && <> · {fmtQty(all)} in all stores</>}
                      {canAdjust && (
                        <>
                          {' · '}
                          <Link
                            to={`/stock-adjustments?product=${productId}&variant=${row.id}&store=${storeId}`}
                            target="_blank"
                            rel="noreferrer"
                            className="inline-flex items-center gap-0.5 text-primary hover:underline"
                          >
                            Adjust stock <ExternalLink className="size-3" aria-hidden="true" />
                            <span className="sr-only"> (opens in a new tab)</span>
                          </Link>
                        </>
                      )}
                    </p>
                  )}
                </div>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className={cn('size-11 sm:size-9', removable.ok ? 'text-danger hover:text-danger' : 'text-muted-foreground opacity-60')}
                  // Not disabled: a disabled button gets no taps or hover,
                  // so the reason could not be shown.
                  onClick={() => (removable.ok ? remove(row) : toast.error(removable.why))}
                  aria-disabled={!removable.ok || undefined}
                  title={removable.ok ? 'Remove this variant' : removable.why}
                  aria-label={removable.ok ? `Remove ${title}` : `${title} cannot be removed: ${removable.why}`}
                >
                  <X className="size-5" aria-hidden="true" />
                </Button>
              </div>

              <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                {columns.map((k) => {
                  const def = defs[k];
                  const p = inputProps(idp(`a-${k}`), err[k]);
                  return (
                    <MiniField key={k} id={p.id} label={labelOf(k)} error={err[k]}>
                      {def?.kind === 'choice' ? (
                        <select {...p} value={row.attrs?.[k] || ''} onChange={(e) => setAttr(row, k, e.target.value)}>
                          <option value="">—</option>
                          {(def.choices || []).map((c) => (
                            <option key={c} value={c}>
                              {c}
                            </option>
                          ))}
                        </select>
                      ) : (
                        <input {...p} value={row.attrs?.[k] || ''} onChange={(e) => setAttr(row, k, e.target.value)} maxLength={60} autoComplete="off" />
                      )}
                    </MiniField>
                  );
                })}
                <MiniField id={idp('sku')} label="SKU" required error={err.sku}>
                  <input {...inputProps(idp('sku'), err.sku)} value={row.sku} onChange={(e) => update(row.key, { sku: e.target.value })} maxLength={64} autoComplete="off" />
                </MiniField>
                <MiniField id={idp('bc')} label="Barcode" error={err.itemBarcode}>
                  <input {...inputProps(idp('bc'), err.itemBarcode)} value={row.itemBarcode} onChange={(e) => update(row.key, { itemBarcode: e.target.value })} maxLength={64} autoComplete="off" placeholder="Scan or type" />
                </MiniField>
                <MiniField id={idp('cost')} label="Purchase price" error={err.cost}>
                  <input {...inputProps(idp('cost'), err.cost)} {...moneyAttrs} value={row.cost} onChange={(e) => update(row.key, { cost: e.target.value })} />
                </MiniField>
                <MiniField id={idp('price')} label="Selling price" required error={err.price}>
                  <input {...inputProps(idp('price'), err.price)} {...moneyAttrs} value={row.price} onChange={(e) => update(row.key, { price: e.target.value })} />
                </MiniField>
                <MiniField id={idp('mrp')} label="MRP" error={err.mrp} warning={warn} className={warn ? 'col-span-2' : undefined}>
                  <input {...inputProps(idp('mrp'), err.mrp, warn)} {...moneyAttrs} value={row.mrp} onChange={(e) => update(row.key, { mrp: e.target.value })} placeholder="Optional" />
                </MiniField>
                <MiniField id={idp('alert')} label="Low-stock alert" error={err.alert}>
                  <input
                    {...inputProps(idp('alert'), err.alert)}
                    {...qtyAttrs(fractional)}
                    value={row.alerts?.[storeId] ?? ''}
                    onChange={(e) => setAlert(row, e.target.value)}
                    disabled={!storeId}
                    placeholder="0"
                  />
                </MiniField>
                {!row.id && (
                  <MiniField id={idp('open')} label="Opening stock" error={err.openingQty}>
                    <input
                      {...inputProps(idp('open'), err.openingQty)}
                      {...qtyAttrs(fractional)}
                      value={row.openingQty}
                      onChange={(e) => update(row.key, { openingQty: e.target.value })}
                      disabled={!storeId}
                      placeholder="0"
                    />
                  </MiniField>
                )}
              </div>
            </li>
          );
        })}
      </ul>

      <div className="flex flex-wrap items-center justify-between gap-2">
        <Button type="button" variant="outline" className="max-sm:h-11" onClick={add} disabled={live >= MAX_VARIANTS}>
          <Plus className="size-4" aria-hidden="true" /> Add variant
        </Button>
        <p className="text-xs text-muted-foreground">Stock changes go through Stock Adjustments, with a reason.</p>
      </div>
    </div>
  );
}
