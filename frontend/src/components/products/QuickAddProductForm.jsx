import { useEffect, useMemo, useRef, useState } from 'react';
import { Link, NavLink, useNavigate } from 'react-router-dom';
import { Check, Layers, Loader2, Package, PlusCircle } from 'lucide-react';
import { Button } from '@/components/ui/button';
import ChoiceButton from '@/components/kit/ChoiceButton';
import { FormBody, FormCard } from '@/components/forms/FormPageLayout';
import QuickAddDialog from '@/components/forms/QuickAddDialog';
import { InlineAlert } from '@/components/feedback/InlineAlert';
import { useConfirm } from '@/components/feedback/ConfirmDialog';
import { usePermission } from '@/context/PermissionContext';
import { useModules } from '@/hooks/useModules';
import { useShopSettings } from '@/hooks/useShopSettings';
import { formatCurrency } from '@/lib/format';
import { mrpWarning } from '@/lib/mrp';
import { emptyQuick, newCode, quickPayload, quickProblems, rowsTyped, toSingle, toVariable, typedAnything } from '@/lib/quickProduct';
import { categoryConfig, unitConfig } from '@/pages/recordConfigs';
import { api } from '@/services/api';
import { loadLists } from '@/services/lists';
import { cn } from '@/lib/utils';
import { uploadProductPictures } from '@/services/productImages';
import { forgetUploads } from '@/lib/productImages';
import ProductImagesField from './ProductImagesField';
import QuickVariantRows from './QuickVariantRows';
import { MiniField } from './MiniField';
import { inputProps, miniInputCls, moneyAttrs, qtyAttrs } from '@/lib/miniInputs';
import { toast } from '../../../shared/toast/store';

const byName = (a, b) => String(a.name).localeCompare(String(b.name));

// Shop attribute lists that look like sizes or colours give suggestions.
const isSize = (d) => /size/i.test(`${d.key} ${d.label}`);
const isColour = (d) => /colou?r/i.test(`${d.key} ${d.label}`);
const choicesOf = (defs, test) => [...new Set(defs.filter((d) => d.kind === 'choice' && test(d)).flatMap((d) => d.choices || []))];

// The server's names for the boxes of a single product's one variant.
const SINGLE_FIELD = { sku: 'sku', itemBarcode: 'barcode', price: 'price', cost: 'cost', mrp: 'mrp', 'inventories[0].qty': 'qty' };
const ROW_FIELD = { ...SINGLE_FIELD, attributes: 'size' };

// Enter moves to the next box (a barcode scanner ends with Enter too);
// Save is pressed on purpose.
function enterToNext(e) {
  const t = e.target;
  if (e.key !== 'Enter' || t.tagName !== 'INPUT' || ['checkbox', 'radio', 'submit', 'button'].includes(t.type)) return;
  e.preventDefault();
  const boxes = [...e.currentTarget.querySelectorAll('input:not([type=checkbox]):not([type=file]):not([disabled]), select:not([disabled])')];
  boxes[boxes.indexOf(t) + 1]?.focus();
}

// QuickAddProductForm: the short Add Product form, for a single product or
// a variable product with Size / Colour variants. It saves with the same
// POST /api/products as the full form; what it leaves out is saved empty
// or at its default and can be filled in later with Edit.
export default function QuickAddProductForm({ onDirtyChange }) {
  const navigate = useNavigate();
  const confirm = useConfirm();
  const { hasPermission } = usePermission();
  const { hasModule } = useModules();
  const { settings } = useShopSettings();
  const canGenerateBarcode = hasModule('barcode_labels');
  const [form, setForm] = useState(emptyQuick);
  const [stores, setStores] = useState([]);
  const [categories, setCategories] = useState([]);
  const [units, setUnits] = useState([]);
  const [defs, setDefs] = useState([]);
  const [tried, setTried] = useState(false);
  const [serverErrs, setServerErrs] = useState({ fields: {}, rows: {} });
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  const [pictures, setPictures] = useState([]);
  const [preparing, setPreparing] = useState(false);
  const [last, setLast] = useState(null);
  const [quickAdd, setQuickAdd] = useState(null);
  const nameRef = useRef(null);

  useEffect(() => {
    let active = true;
    loadLists(['/api/stores', '/api/categories', '/api/units']).then(([s, c, u]) => {
      if (!active) return;
      setStores(s);
      setCategories(c);
      setUnits(u);
      if (s.length === 1) setForm((f) => ({ ...f, storeId: f.storeId || String(s[0].id) }));
    });
    return () => {
      active = false;
    };
  }, []);

  const withAttributes = hasModule('product_attributes') && hasPermission('attributes', 'view');
  useEffect(() => {
    if (!withAttributes) return;
    api
      .get('/api/attributes', { quiet: true })
      .then((d) => setDefs((d || []).filter((x) => x.status === 'Active')))
      .catch(() => {});
  }, [withAttributes]);
  const sizes = useMemo(() => choicesOf(defs, isSize), [defs]);
  const colours = useMemo(() => choicesOf(defs, isColour), [defs]);

  const dirty = typedAnything(form) || pictures.length > 0;
  useEffect(() => {
    onDirtyChange?.(dirty);
  }, [dirty, onDirtyChange]);

  const set = (patch) => {
    setNotice(''); // a server message is about what was sent, not what is typed now
    setForm((f) => ({ ...f, ...patch }));
  };
  const live = tried ? quickProblems(form) : { fields: {}, rows: {} };
  const fieldErr = { ...serverErrs.fields, ...live.fields };
  const rowErr = { ...serverErrs.rows };
  for (const [k, e] of Object.entries(live.rows)) rowErr[k] = { ...(rowErr[k] || {}), ...e };
  const tax = { rate: form.tax, pricesIncludeTax: settings?.pricesIncludeTax };
  const singleWarn = mrpWarning({ price: form.price, mrp: form.mrp, taxRate: form.tax, taxType: null, pricesIncludeTax: settings?.pricesIncludeTax }, formatCurrency);

  const chooseType = async (type) => {
    if (type === form.type) return;
    if (type === 'variable') {
      setForm(toVariable);
    } else {
      if (
        rowsTyped(form) &&
        !(await confirm({
          title: 'Change to a single product?',
          body: 'The variant rows you typed will be cleared. The first row’s prices and stock are kept.',
          confirmLabel: 'Change',
        }))
      )
        return;
      setForm(toSingle);
    }
    setServerErrs({ fields: {}, rows: {} });
  };

  const showServerErrors = (err) => {
    const fields = {};
    const rows = {};
    const liveRows = form.rows.filter((r) => !['size', 'colour', 'sku', 'barcode', 'qty'].every((k) => !String(r[k]).trim()));
    for (const [k, msg] of Object.entries(err?.fields || {})) {
      const m = /^variants\[(\d+)\]\.(.+)$/.exec(k);
      if (!m) {
        fields[k] = msg;
      } else if (form.type === 'single') {
        fields[SINGLE_FIELD[m[2]] || m[2]] = msg;
      } else if (liveRows[Number(m[1])]) {
        const key = liveRows[Number(m[1])].key;
        rows[key] = { ...(rows[key] || {}), [ROW_FIELD[m[2]] || m[2]]: msg };
      }
    }
    // A clash with another product: the one SKU or barcode of a single product.
    if (err?.status === 409 && form.type === 'single') {
      if (/SKU/.test(err.message)) fields.sku = err.message;
      else if (/barcode/i.test(err.message)) fields.barcode = err.message;
    }
    setServerErrs({ fields, rows });
  };

  const save = async (again) => {
    if (busy || preparing) return;
    setTried(true);
    setNotice('');
    setServerErrs({ fields: {}, rows: {} });
    const check = quickProblems(form);
    if (check.message) {
      // Shown from the live check below, so it goes once the boxes are fixed.
      requestAnimationFrame(() => document.querySelector('#quick-add [aria-invalid="true"]')?.focus());
      return;
    }
    setBusy(true);
    try {
      const body = quickPayload(form, { canGenerateBarcode });
      if (pictures.length) body.images = await uploadProductPictures(pictures);
      const created = await api.post('/api/products', body, { quiet: true });
      toast.success(`"${created.name}" added.`);
      if (!again) {
        onDirtyChange?.(false);
        navigate(`/products/${created.id}`);
        return;
      }
      setLast({ id: created.id, name: created.name, variants: created.ProductVariants?.length || 1 });
      setForm((f) => ({ ...emptyQuick(), type: f.type, storeId: f.storeId, categoryId: f.categoryId }));
      setPictures([]);
      setTried(false);
      requestAnimationFrame(() => nameRef.current?.focus());
    } catch (err) {
      if (err?.fields?.images) forgetUploads(pictures);
      showServerErrors(err);
      setNotice(err?.fields?.images || err?.message || 'The product could not be saved. Try again.');
    } finally {
      setBusy(false);
    }
  };

  const ip = (name) => inputProps(`qa-${name}`, fieldErr[name]);

  return (
    <>
      <form
        id="quick-add"
        className="flex min-h-0 flex-1 flex-col"
        noValidate
        onKeyDown={enterToNext}
        onSubmit={(e) => {
          e.preventDefault();
          save(false);
        }}
      >
        <FormCard>
          <FormBody className="space-y-4">
            {last && (
              <InlineAlert kind="success" onClose={() => setLast(null)}>
                “{last.name}” added{last.variants > 1 ? ` with ${last.variants} variants` : ''}.{' '}
                <Link to={`/products/${last.id}`} className="font-semibold underline">
                  Open it
                </Link>
              </InlineAlert>
            )}

            <div role="radiogroup" aria-label="Product type" className="grid grid-cols-2 gap-2 sm:max-w-md">
              <ChoiceButton selected={form.type === 'single'} icon={Package} onClick={() => chooseType('single')}>
                Single product
              </ChoiceButton>
              <ChoiceButton selected={form.type === 'variable'} icon={Layers} onClick={() => chooseType('variable')}>
                Variable product
              </ChoiceButton>
            </div>

            <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
              <MiniField id="qa-name" label="Product name" required error={fieldErr.name} className="col-span-2">
                <input {...ip('name')} ref={nameRef} value={form.name} onChange={(e) => set({ name: e.target.value })} maxLength={200} autoComplete="off" placeholder="e.g. Cotton Kurta" autoFocus />
              </MiniField>
              {stores.length !== 1 && (
                <MiniField id="qa-storeId" label="Store" required error={fieldErr.storeId} className="col-span-2 sm:col-span-1">
                  <select {...ip('storeId')} value={form.storeId} onChange={(e) => set({ storeId: e.target.value })}>
                    <option value="">Select</option>
                    {stores.map((s) => (
                      <option key={s.id} value={s.id}>
                        {s.name}
                      </option>
                    ))}
                  </select>
                </MiniField>
              )}
              <PickWithAdd
                id="qa-categoryId"
                label="Category"
                value={form.categoryId}
                onChange={(v) => set({ categoryId: v })}
                items={categories}
                onAdd={hasPermission('categories', 'create') ? () => setQuickAdd('category') : null}
              />
              <PickWithAdd
                id="qa-unitId"
                label="Unit"
                value={form.unitId}
                onChange={(v) => set({ unitId: v })}
                items={units}
                onAdd={hasPermission('units', 'create') ? () => setQuickAdd('unit') : null}
              />
              <MiniField id="qa-tax" label="Tax %" error={fieldErr.tax}>
                <input {...ip('tax')} {...moneyAttrs} value={form.tax} onChange={(e) => set({ tax: e.target.value })} placeholder="Shop default" />
              </MiniField>
            </div>

            {form.type === 'single' ? (
              <div className="grid grid-cols-2 gap-3 lg:grid-cols-3">
                <MiniField id="qa-sku" label="SKU" required error={fieldErr.sku} className="col-span-2 lg:col-span-1">
                  <div className="flex gap-1">
                    <input {...ip('sku')} value={form.sku} onChange={(e) => set({ sku: e.target.value })} maxLength={64} autoComplete="off" />
                    <Button type="button" variant="outline" className="h-11 shrink-0 px-3 sm:h-9" onClick={() => set({ sku: newCode() })}>
                      New
                    </Button>
                  </div>
                </MiniField>
                <MiniField id="qa-barcode" label="Barcode" error={fieldErr.barcode} className="col-span-2 lg:col-span-1">
                  <div className="flex gap-1">
                    <input
                      {...ip('barcode')}
                      value={form.barcode}
                      onChange={(e) => set({ barcode: e.target.value, generateBarcode: e.target.value ? false : form.generateBarcode })}
                      maxLength={64}
                      autoComplete="off"
                      placeholder={form.generateBarcode ? 'Given when you save' : 'Scan or type'}
                    />
                    {canGenerateBarcode && (
                      <Button
                        type="button"
                        variant="outline"
                        className={cn('h-11 shrink-0 px-3 sm:h-9', form.generateBarcode && 'border-primary bg-primary/10 text-primary')}
                        aria-pressed={form.generateBarcode}
                        onClick={() => set({ barcode: '', generateBarcode: !form.generateBarcode })}
                      >
                        {form.generateBarcode && <Check className="size-4" aria-hidden="true" />}
                        Generate
                      </Button>
                    )}
                  </div>
                </MiniField>
                <MiniField id="qa-cost" label="Purchase price" error={fieldErr.cost}>
                  <input {...ip('cost')} {...moneyAttrs} value={form.cost} onChange={(e) => set({ cost: e.target.value })} />
                </MiniField>
                <MiniField id="qa-price" label="Selling price" required error={fieldErr.price}>
                  <input {...ip('price')} {...moneyAttrs} value={form.price} onChange={(e) => set({ price: e.target.value })} />
                </MiniField>
                <MiniField id="qa-mrp" label="MRP" error={fieldErr.mrp} warning={singleWarn} className={singleWarn ? 'col-span-2 lg:col-span-1' : undefined}>
                  <input {...inputProps('qa-mrp', fieldErr.mrp, singleWarn)} {...moneyAttrs} value={form.mrp} onChange={(e) => set({ mrp: e.target.value })} placeholder="Optional" />
                </MiniField>
                <MiniField id="qa-qty" label="Opening stock" required error={fieldErr.qty}>
                  <input {...ip('qty')} {...qtyAttrs(false)} value={form.qty} onChange={(e) => set({ qty: e.target.value })} placeholder="0" />
                </MiniField>
              </div>
            ) : (
              <section aria-labelledby="qa-variants-h" className="space-y-2">
                <div className="flex flex-wrap items-baseline justify-between gap-2">
                  <h3 id="qa-variants-h" className="text-sm font-semibold">
                    Variants
                  </h3>
                  <p className="text-xs text-muted-foreground">Fill a size or colour and the price. Rows left empty are skipped.</p>
                </div>
                <QuickVariantRows rows={form.rows} onChange={(rows) => set({ rows })} code={form.code} problems={rowErr} tax={tax} sizes={sizes} colours={colours} />
                {canGenerateBarcode && (
                  <label className="flex items-start gap-2 text-sm">
                    <input type="checkbox" className="mt-0.5 size-4 accent-[var(--primary)]" checked={form.barcodesForAll} onChange={(e) => set({ barcodesForAll: e.target.checked })} />
                    <span>
                      Give every variant without a barcode a new in-store barcode
                      <span className="block text-xs text-muted-foreground">Assigned when you save, so codes never clash.</span>
                    </span>
                  </label>
                )}
              </section>
            )}

            <ProductImagesField id="qa-images" label="Pictures (optional)" items={pictures} onChange={setPictures} onBusy={setPreparing} disabled={busy} />

            <p className="text-xs text-muted-foreground">
              Description, brand, supplier, HSN, discount and the other details can be added later with Edit, or use the full form.
            </p>
            {(notice || live.message) && <InlineAlert kind="error">{notice || live.message}</InlineAlert>}
          </FormBody>

          <div className="sticky bottom-0 z-10 flex flex-wrap items-center justify-end gap-2 border-t bg-card/95 px-3 py-2.5 backdrop-blur-sm sm:px-4">
            <Button variant="outline" asChild className="max-sm:h-11">
              <NavLink to="/products">Cancel</NavLink>
            </Button>
            <Button type="button" variant="outline" className="max-sm:h-11" disabled={busy || preparing || !hasPermission('products', 'create')} onClick={() => save(true)}>
              <span className="sm:hidden">Save + next</span>
              <span className="max-sm:hidden">Save &amp; add another</span>
            </Button>
            <Button type="submit" className="max-sm:h-11" disabled={busy || preparing || !hasPermission('products', 'create')}>
              {busy && <Loader2 className="size-4 animate-spin" aria-hidden="true" />}
              Save
            </Button>
          </div>
        </FormCard>
      </form>

      {/* Outside the <form>: see QuickAddDialog. */}
      {quickAdd && (
        <QuickAddDialog
          config={quickAdd === 'category' ? categoryConfig : unitConfig}
          open
          onOpenChange={(o) => !o && setQuickAdd(null)}
          onCreated={(rec) => {
            if (quickAdd === 'category') {
              setCategories((l) => [...l, rec].sort(byName));
              set({ categoryId: String(rec.id) });
            } else {
              setUnits((l) => [...l, rec].sort(byName));
              set({ unitId: String(rec.id) });
            }
          }}
        />
      )}
    </>
  );
}

// PickWithAdd: a dropdown with "+ Add New" (a quick-add popup) by its label.
function PickWithAdd({ id, label, value, onChange, items, onAdd }) {
  return (
    <div className="min-w-0">
      <div className="mb-1 flex items-center justify-between gap-1">
        <label htmlFor={id} className="block text-xs font-medium text-muted-foreground">
          {label}
        </label>
        {onAdd && (
          <button type="button" onClick={onAdd} className="-my-2 flex min-h-8 items-center gap-0.5 text-xs font-medium text-primary hover:underline" aria-label={`Add new ${label.toLowerCase()}`}>
            <PlusCircle className="size-3.5" aria-hidden="true" /> New
          </button>
        )}
      </div>
      <select id={id} className={cn(miniInputCls)} value={value} onChange={(e) => onChange(e.target.value)}>
        <option value="">None</option>
        {items.map((it) => (
          <option key={it.id} value={it.id}>
            {it.name}
          </option>
        ))}
      </select>
    </div>
  );
}
