import TabBar from '@/components/kit/TabBar';
import Pagination from '@/components/kit/Pagination';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { Loader2, Minus, Plus } from 'lucide-react';
import { SectionCard } from '@/components/shared/section-card';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Field, Notice, SelectField, TextArea, TextField } from '@/components/settings/FormKit';
import { fieldCls } from '@/components/settings/formUtils';
import { usePermission } from '@/context/PermissionContext';
import { api } from '@/services/api';
import { formatDateTime } from '@/lib/format';
import { newIdempotencyKey } from '@/lib/checkout';
import { cn } from '@/lib/utils';
import { fmtQty } from '@/lib/qty';

const PAGE = 50;
const REASONS = ['Stock count correction', 'Damaged', 'Expired', 'Lost or stolen', 'Returned to supplier', 'Found', 'Other'];

// list reads a paginated list: {data, pagination} or a bare array.
async function fetchPage(path, page) {
  const sep = path.includes('?') ? '&' : '?';
  const res = await api.get(`${path}${sep}page=${page}&limit=${PAGE}`, { quiet: true });
  if (Array.isArray(res)) return { rows: res, total: res.length };
  return { rows: res?.data || [], total: res?.pagination?.total ?? 0 };
}

const variantName = (v) => {
  const attrs = v?.attributes && typeof v.attributes === 'object' ? Object.values(v.attributes).filter(Boolean).join(' / ') : '';
  return attrs || v?.sku || '';
};

// StockAdjustments records stock corrections (POST /api/stock-adjustments:
// one store, one variant, add or remove, with a reason) and shows them,
// and the stock ledger of every change (GET /api/stock-movements).
export default function StockAdjustments() {
  const { hasPermission } = usePermission();
  const canCreate = hasPermission('stock_adjustments', 'create');
  const canHistory = hasPermission('inventory', 'view');
  const [tab, setTab] = useState('adjustments');
  const [stores, setStores] = useState([]);
  const [storeId, setStoreId] = useState('');
  const [open, setOpen] = useState(false);
  const [reload, setReload] = useState(0);
  // ?product=&variant=&store= (Edit Product's "Adjust stock") opens a new
  // adjustment with them chosen.
  const [params, setParams] = useSearchParams();
  const [preset, setPreset] = useState(null);
  useEffect(() => {
    const product = params.get('product');
    if (!product || !canCreate) return;
    setPreset({ productId: product, variantId: params.get('variant') || '', storeId: params.get('store') || '' });
    setOpen(true);
    setParams({}, { replace: true });
  }, [params, setParams, canCreate]);

  useEffect(() => {
    api.get('/api/stores', { quiet: true }).then((s) => setStores(s || [])).catch(() => {});
  }, []);

  const storeName = useCallback((id) => stores.find((s) => s.id === id)?.name || '', [stores]);

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <TabBar
          label="Stock changes"
          tabs={[{ key: 'adjustments', label: 'Adjustments' }, canHistory && { key: 'history', label: 'Stock history' }].filter(Boolean)}
          value={tab}
          onChange={setTab}
          className="max-sm:w-[calc(100%+1.5rem)]"
        />
        <div className="flex items-center gap-2 max-sm:w-full">
          <select className={cn(fieldCls, 'w-48 max-sm:flex-1')} value={storeId} onChange={(e) => setStoreId(e.target.value)} aria-label="Store">
            <option value="">All stores</option>
            {stores.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </select>
          {canCreate && (
            <Button onClick={() => setOpen(true)}>
              <Plus className="size-4" /> New adjustment
            </Button>
          )}
        </div>
      </div>

      {tab === 'adjustments' ? (
        <AdjustmentList storeId={storeId} storeName={storeName} reload={reload} />
      ) : (
        <HistoryList storeId={storeId} storeName={storeName} reload={reload} />
      )}

      {open && (
        <AdjustmentDialog
          stores={stores}
          defaultStore={storeId || (stores.length === 1 ? String(stores[0].id) : '')}
          preset={preset}
          onClose={() => {
            setOpen(false);
            setPreset(null);
          }}
          onSaved={() => {
            setOpen(false);
            setPreset(null);
            setReload((n) => n + 1);
          }}
        />
      )}
    </div>
  );
}

function usePaged(path, deps) {
  const [page, setPage] = useState(1);
  const [state, setState] = useState({ rows: [], total: 0, loading: true, error: '' });
  useEffect(() => setPage(1), deps); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    let active = true;
    setState((s) => ({ ...s, loading: true }));
    fetchPage(path, page)
      .then((r) => active && setState({ ...r, loading: false, error: '' }))
      .catch((err) => active && setState({ rows: [], total: 0, loading: false, error: err.message }));
    return () => {
      active = false;
    };
  }, [path, page, ...deps]); // eslint-disable-line react-hooks/exhaustive-deps
  return { ...state, page, setPage, pages: Math.max(1, Math.ceil(state.total / PAGE)) };
}

// Pager: the shared Pagination (50 rows per page from the server).
function Pager({ page, total, setPage }) {
  if (!total) return null;
  return <Pagination label="Stock changes" total={total} page={page} size={PAGE} onPage={setPage} className="mt-3 rounded-lg border" />;
}

function Table({ head, children, loading, error, empty }) {
  if (error) return <Notice notice={{ kind: 'error', text: error }} />;
  return (
    <div className="overflow-x-auto">
      <table className="w-full min-w-[640px] text-sm">
        <thead>
          <tr className="border-b text-left text-xs text-muted-foreground">
            {head.map((h, i) => (
              <th key={h || i} className={cn('whitespace-nowrap px-2 py-2 font-medium', i >= head.length - 3 && 'text-right')}>
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="divide-y">{children}</tbody>
      </table>
      {loading && <p className="py-6 text-center text-sm text-muted-foreground">Loading...</p>}
      {!loading && empty && <p className="py-6 text-center text-sm text-muted-foreground">Nothing here yet.</p>}
    </div>
  );
}

function AdjustmentList({ storeId, storeName, reload }) {
  const path = storeId ? `/api/stock-adjustments?storeId=${storeId}` : '/api/stock-adjustments';
  const { rows, total, loading, error, page, setPage } = usePaged(path, [storeId, reload]);
  return (
    <SectionCard>
      <div className="pt-4">
        <Table head={['Date', 'Product', 'Store', 'Reason', 'By', 'Change', 'Stock after', '']} loading={loading} error={error} empty={rows.length === 0}>
          {rows.map((a) => (
            <tr key={a.id}>
              <td className="whitespace-nowrap px-2 py-2">{formatDateTime(a.createdAt)}</td>
              <td className="px-2 py-2">
                <div className="font-medium">{a.Variant?.Product?.name}</div>
                <div className="text-xs text-muted-foreground">{[variantName(a.Variant), a.Variant?.sku].filter(Boolean).filter((x, i, l) => l.indexOf(x) === i).join(' · ')}</div>
              </td>
              <td className="px-2 py-2">{a.Store?.name || storeName(a.store_id)}</td>
              <td className="px-2 py-2">
                {a.reason}
                {a.note && <div className="text-xs text-muted-foreground">{a.note}</div>}
              </td>
              <td className="px-2 py-2">{a.creator?.name}</td>
              <td className={cn('px-2 py-2 text-right font-semibold', a.type === 'Addition' ? 'text-emerald-700' : 'text-red-700')}>
                {a.type === 'Addition' ? '+' : '−'}
                {fmtQty(a.quantity)}
              </td>
              <td className="px-2 py-2 text-right">{a.qtyAfter}</td>
              <td />
            </tr>
          ))}
        </Table>
        <Pager page={page} total={total} setPage={setPage} />
      </div>
    </SectionCard>
  );
}

// Ledger reasons in plain words; anything else is shown as stored.
const REASON = {
  sale: 'Sale',
  sale_void: 'Sale voided',
  sale_edit: 'Sale edited',
  return: 'Return',
  purchase_receive: 'Purchase received',
  adjustment: 'Adjustment',
  import: 'Import',
  opening: 'Opening stock',
  manual_set: 'Set by hand',
  product_edit: 'Product edited',
  stock_count: 'Stock count',
};

function HistoryList({ storeId, storeName, reload }) {
  const path = storeId ? `/api/stock-movements?storeId=${storeId}` : '/api/stock-movements';
  const { rows, total, loading, error, page, setPage } = usePaged(path, [storeId, reload]);
  return (
    <SectionCard>
      <div className="pt-4">
        <Table head={['Date', 'Product', 'Store', 'Reason', '', 'Change', 'Stock after', '']} loading={loading} error={error} empty={rows.length === 0}>
          {rows.map((m) => (
            <tr key={m.id}>
              <td className="whitespace-nowrap px-2 py-2">{formatDateTime(m.createdAt)}</td>
              <td className="px-2 py-2">
                <div className="font-medium">{m.productName}</div>
                <div className="text-xs text-muted-foreground">{m.sku}</div>
              </td>
              <td className="px-2 py-2">{storeName(m.storeId)}</td>
              <td className="px-2 py-2">{REASON[String(m.reason).toLowerCase()] || m.reason}</td>
              <td />
              <td className={cn('px-2 py-2 text-right font-semibold', m.delta >= 0 ? 'text-emerald-700' : 'text-red-700')}>
                {m.delta > 0 ? `+${fmtQty(m.delta)}` : m.delta < 0 ? `−${fmtQty(-m.delta)}` : '0'}
              </td>
              <td className="px-2 py-2 text-right">{m.qtyAfter}</td>
              <td />
            </tr>
          ))}
        </Table>
        <Pager page={page} total={total} setPage={setPage} />
      </div>
    </SectionCard>
  );
}

function AdjustmentDialog({ stores, defaultStore, preset, onClose, onSaved }) {
  const [products, setProducts] = useState([]);
  const [form, setForm] = useState({
    storeId: preset?.storeId || defaultStore,
    productId: preset?.productId || '',
    variantId: preset?.variantId || '',
    type: 'Subtraction',
    quantity: '1',
    reason: REASONS[0],
    other: '',
    note: '',
  });
  const [fields, setFields] = useState({});
  const [notice, setNotice] = useState(null);
  const [busy, setBusy] = useState(false);
  const key = useRef(newIdempotencyKey());

  useEffect(() => {
    api
      .get('/api/products', { quiet: true })
      .then(async (p) => {
        const list = p || [];
        // A preset product beyond the first page of the list is loaded on its own.
        if (preset?.productId && !list.some((x) => String(x.id) === String(preset.productId))) {
          const one = await api.get(`/api/products/${preset.productId}`, { quiet: true }).catch(() => null);
          if (one) list.unshift(one);
        }
        setProducts(list);
      })
      .catch((err) => setNotice({ kind: 'error', text: err.message }));
  }, [preset?.productId]);

  const set = (k) => (v) => {
    key.current = newIdempotencyKey(); // a changed request is a new one
    setForm((f) => ({ ...f, [k]: v }));
  };
  const product = products.find((p) => String(p.id) === String(form.productId));
  const variants = useMemo(() => product?.ProductVariants || [], [product]);
  const variant = variants.find((v) => String(v.id) === String(form.variantId));
  const onHand = variant ? (variant.Inventories || []).find((i) => String(i.store_id) === String(form.storeId))?.qty ?? 0 : null;
  const qty = Number(form.quantity) || 0;
  const after = onHand === null ? null : form.type === 'Addition' ? onHand + qty : onHand - qty;

  const pickProduct = (id) => {
    const vs = products.find((p) => String(p.id) === String(id))?.ProductVariants || [];
    setForm((f) => ({ ...f, productId: id, variantId: vs.length === 1 ? String(vs[0].id) : '' }));
  };

  const save = async (e) => {
    e.preventDefault();
    setNotice(null);
    setFields({});
    const reason = form.reason === 'Other' ? form.other.trim() : form.reason;
    if (!form.storeId || !form.variantId || !(qty > 0) || !reason) {
      setNotice({ kind: 'error', text: 'Choose a store and a product, a quantity above 0 and a reason.' });
      return;
    }
    setBusy(true);
    try {
      await api.post(
        '/api/stock-adjustments',
        { storeId: Number(form.storeId), productId: Number(form.productId), variantId: Number(form.variantId), type: form.type, quantity: qty, reason, note: form.note || undefined },
        { headers: { 'Idempotency-Key': key.current }, quiet: true }
      );
      onSaved();
    } catch (err) {
      setFields(err.fields || {});
      setNotice({ kind: 'error', text: err.code === 'INSUFFICIENT_STOCK' ? 'There is not that much in stock to remove.' : err.message });
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>New stock adjustment</DialogTitle>
        </DialogHeader>
        <form onSubmit={save} className="space-y-4" noValidate>
          <div className="grid gap-4 sm:grid-cols-2">
            <SelectField id="adj-store" label="Store" value={form.storeId} onChange={set('storeId')} error={fields.storeId}
              options={[{ value: '', label: 'Select store' }, ...stores.map((s) => ({ value: String(s.id), label: s.name }))]} />
            <SelectField id="adj-product" label="Product" value={form.productId} onChange={pickProduct} error={fields.productId}
              options={[{ value: '', label: 'Select product' }, ...products.map((p) => ({ value: String(p.id), label: p.name }))]} />
            {variants.length > 1 && (
              <SelectField id="adj-variant" label="Variant" value={form.variantId} onChange={set('variantId')} error={fields.variantId}
                options={[{ value: '', label: 'Select variant' }, ...variants.map((v) => ({ value: String(v.id), label: [variantName(v), v.sku].filter(Boolean).join(' · ') }))]} />
            )}
          </div>

          <Field label="Change">
            <div className="flex gap-2">
              <Button type="button" variant={form.type === 'Subtraction' ? 'default' : 'outline'} onClick={() => set('type')('Subtraction')}>
                <Minus className="size-4" /> Remove
              </Button>
              <Button type="button" variant={form.type === 'Addition' ? 'default' : 'outline'} onClick={() => set('type')('Addition')}>
                <Plus className="size-4" /> Add
              </Button>
              <input type="number" min="0" step="any" inputMode="decimal" className={cn(fieldCls, 'w-28')} value={form.quantity} onChange={(e) => set('quantity')(e.target.value)} aria-label="Quantity" />
            </div>
            {fields.quantity && <p className="text-xs text-destructive">{fields.quantity}</p>}
          </Field>
          {onHand !== null && form.storeId && (
            <p className={cn('text-sm', after < 0 && 'text-destructive')}>
              In stock now: <strong>{onHand}</strong>. After this: <strong>{after}</strong>
              {after < 0 && ' (not possible)'}
            </p>
          )}

          <div className="grid gap-4 sm:grid-cols-2">
            <SelectField id="adj-reason" label="Reason" value={form.reason} onChange={set('reason')} error={fields.reason} options={REASONS.map((r) => ({ value: r, label: r }))} />
            {form.reason === 'Other' && <TextField id="adj-other" label="Other reason" value={form.other} onChange={set('other')} maxLength={200} />}
          </div>
          <TextArea id="adj-note" label="Note (optional)" value={form.note} onChange={set('note')} error={fields.note} rows={2} maxLength={500} />

          <Notice notice={notice} />
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={busy || after < 0}>
              {busy && <Loader2 className="size-4 animate-spin" />} Save adjustment
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
