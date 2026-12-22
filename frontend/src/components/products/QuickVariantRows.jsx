import { Plus, X } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { formatCurrency } from '@/lib/format';
import { mrpWarning } from '@/lib/mrp';
import { MAX_VARIANTS } from '@/lib/variantRows';
import { autoSku, quickRow } from '@/lib/quickProduct';
import { MiniField } from './MiniField';
import { inputProps, moneyAttrs, qtyAttrs } from '@/lib/miniInputs';

// QuickVariantRows: the Add Variants section of Quick add. One card per
// variant (stacked on a phone, one line on a wide screen). A new row copies
// the prices of the row above; a SKU left empty is filled in from the
// product code, size and colour.
export default function QuickVariantRows({ rows, onChange, code, problems = {}, tax, sizes = [], colours = [] }) {
  const update = (key, patch) => onChange(rows.map((r) => (r.key === key ? { ...r, ...patch } : r)));
  const add = () => onChange([...rows, quickRow(rows[rows.length - 1])]);
  const remove = (key) => onChange(rows.filter((r) => r.key !== key));

  return (
    <div className="space-y-3">
      {sizes.length > 0 && (
        <datalist id="qa-sizes">
          {sizes.map((s) => (
            <option key={s} value={s} />
          ))}
        </datalist>
      )}
      {colours.length > 0 && (
        <datalist id="qa-colours">
          {colours.map((c) => (
            <option key={c} value={c} />
          ))}
        </datalist>
      )}
      <ol className="space-y-3" aria-label="Variants">
        {rows.map((row, i) => {
          const err = problems[row.key] || {};
          const idp = (f) => `qv-${row.key}-${f}`;
          const warn = mrpWarning({ price: row.price, mrp: row.mrp, taxRate: tax?.rate, taxType: null, pricesIncludeTax: tax?.pricesIncludeTax }, formatCurrency);
          const name = [row.size, row.colour].map((s) => s.trim()).filter(Boolean).join(' / ') || `Variant ${i + 1}`;
          return (
            <li key={row.key} className="rounded-xl border bg-card p-3">
              <div className="mb-2 flex items-center justify-between gap-2">
                <p className="truncate text-sm font-semibold">{name}</p>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="size-11 text-danger hover:text-danger disabled:text-muted-foreground sm:size-9"
                  onClick={() => remove(row.key)}
                  disabled={rows.length <= 1}
                  aria-label={rows.length <= 1 ? 'The last variant cannot be removed' : `Remove ${name}`}
                  title={rows.length <= 1 ? 'A variable product needs at least one variant' : 'Remove this variant'}
                >
                  <X className="size-5" aria-hidden="true" />
                </Button>
              </div>
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-4 xl:grid-cols-8">
                <MiniField id={idp('size')} label="Size" error={err.size}>
                  <input {...inputProps(idp('size'), err.size)} list={sizes.length ? 'qa-sizes' : undefined} value={row.size} onChange={(e) => update(row.key, { size: e.target.value })} maxLength={60} autoComplete="off" placeholder={i === 0 ? 'e.g. M' : undefined} />
                </MiniField>
                <MiniField id={idp('colour')} label="Colour" error={err.colour}>
                  <input {...inputProps(idp('colour'), err.colour)} list={colours.length ? 'qa-colours' : undefined} value={row.colour} onChange={(e) => update(row.key, { colour: e.target.value })} maxLength={60} autoComplete="off" placeholder={i === 0 ? 'e.g. Red' : undefined} />
                </MiniField>
                <MiniField id={idp('sku')} label="SKU" error={err.sku}>
                  <input {...inputProps(idp('sku'), err.sku)} value={row.sku} onChange={(e) => update(row.key, { sku: e.target.value })} maxLength={64} autoComplete="off" placeholder={autoSku(code, row)} />
                </MiniField>
                <MiniField id={idp('barcode')} label="Barcode" error={err.barcode}>
                  <input {...inputProps(idp('barcode'), err.barcode)} value={row.barcode} onChange={(e) => update(row.key, { barcode: e.target.value })} maxLength={64} autoComplete="off" placeholder="Scan or type" />
                </MiniField>
                <MiniField id={idp('cost')} label="Purchase price" error={err.cost}>
                  <input {...inputProps(idp('cost'), err.cost)} {...moneyAttrs} value={row.cost} onChange={(e) => update(row.key, { cost: e.target.value })} />
                </MiniField>
                <MiniField id={idp('price')} label="Selling price" required error={err.price}>
                  <input {...inputProps(idp('price'), err.price)} {...moneyAttrs} value={row.price} onChange={(e) => update(row.key, { price: e.target.value })} />
                </MiniField>
                <MiniField id={idp('mrp')} label="MRP" error={err.mrp} warning={warn} className={warn ? 'col-span-2 sm:col-span-4 xl:col-span-2' : undefined}>
                  <input {...inputProps(idp('mrp'), err.mrp, warn)} {...moneyAttrs} value={row.mrp} onChange={(e) => update(row.key, { mrp: e.target.value })} placeholder="Optional" />
                </MiniField>
                <MiniField id={idp('qty')} label="Opening stock" error={err.qty}>
                  <input {...inputProps(idp('qty'), err.qty)} {...qtyAttrs(false)} value={row.qty} onChange={(e) => update(row.key, { qty: e.target.value })} placeholder="0" />
                </MiniField>
              </div>
            </li>
          );
        })}
      </ol>
      <Button type="button" variant="outline" className="max-sm:h-11 max-sm:w-full" onClick={add} disabled={rows.length >= MAX_VARIANTS}>
        <Plus className="size-4" aria-hidden="true" /> Add variant
      </Button>
    </div>
  );
}
