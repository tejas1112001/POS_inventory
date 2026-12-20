import { useState, useEffect, useRef, useCallback, useMemo } from 'react';
import { Search, Trash2, ShoppingCart, UserPlus, Banknote, X, Lock } from 'lucide-react';
import CustomerForm from '../components/CustomerForm';
import { InlineAlert } from '../components/feedback/InlineAlert';
import { useConfirm } from '../components/feedback/ConfirmDialog';
import PaymentSheet from './checkout/PaymentSheet';
import Receipt from '../components/Receipt';
import PriceChangedDialog from '../components/PriceChangedDialog';
import { useShopSettings } from '../hooks/useShopSettings';
import { usePos } from '../hooks/usePos';
import { usePermission } from '../context/PermissionContext';
import { isRetryable, newIdempotencyKey, priceChanges, saleError } from '../lib/checkout';
import { accountFor } from '../lib/payments';
import { aboveMrp, mrpText } from '../lib/mrp';
import { api } from '../services/api';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription } from '@/components/ui/dialog';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { ProductImage } from '@/components/shared/product-image';
import { CategoryPill, ProductTile, VariantSheet } from '@/components/pos/catalog';
import { lockedByOther as isLockedByOther, productStock, variantLabel, variantStock, variantsOf } from '@/components/pos/stock';
import { formatCurrency } from '@/lib/format';
import { addQty, fmtQty } from '@/lib/qty';
import { cn } from '@/lib/utils';
import SearchBox from '@/components/kit/SearchBox';
import CartHeader from '@/components/kit/CartHeader';
import QtyStepper from '@/components/kit/QtyStepper';
import IconTile from '@/components/kit/IconTile';

export default function POS() {
  const { currentUser } = usePos();
  const { hasPermission } = usePermission();
  const confirm = useConfirm();
  const [products, setProducts] = useState([]);
  const [productsStore, setProductsStore] = useState(''); // the store the product list belongs to
  const [customers, setCustomers] = useState([]);
  const [stores, setStores] = useState([]);
  const [selectedStore, setSelectedStore] = useState('');
  const [selectedCustomer, setSelectedCustomer] = useState(null);
  const [searchTerm, setSearchTerm] = useState('');
  const [activeCategory, setActiveCategory] = useState('all');
  const [lines, setLines] = useState([]); // one line per variant: { key, productId, variantId, name, label, price, unitPrice, quantity, maxQty, tax, taxType, image }
  const [showCustomerForm, setShowCustomerForm] = useState(false);
  const [payTotal, setPayTotal] = useState(null); // the server's total while the payment window is open
  const [quoting, setQuoting] = useState(false);
  const [showReceipt, setShowReceipt] = useState(false);
  const [cartOpen, setCartOpen] = useState(false); // phones: the cart sheet
  const [choosing, setChoosing] = useState(null); // product whose option is being chosen
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(null);
  const [completedSale, setCompletedSale] = useState(null);
  const [changedPrices, setChangedPrices] = useState(null);
  const [discount, setDiscount] = useState(0.0);
  const { settings } = useShopSettings();
  // One key per checkout attempt; a retry after a lost answer reuses it.
  const idemKey = useRef(null);
  const lockedProducts = useRef(new Set());
  const wantedStore = useRef('');
  const recheckFor = useRef(null); // store whose stock the kept cart must be checked against

  // Screen estimate only: the server prices the sale (see openPay).
  const subtotal = lines.reduce((sum, l) => sum + l.price * l.quantity, 0);
  const tax = lines.reduce((sum, l) => {
    const lineTotal = l.price * l.quantity;
    const match = l.tax ? String(l.tax).match(/(\d+(\.\d+)?)/) : null;
    const rate = match ? parseFloat(match[0]) / 100 : 0;
    if (rate <= 0) return sum;
    return sum + (l.taxType === 'Inclusive' ? lineTotal - lineTotal / (1 + rate) : lineTotal * rate);
  }, 0);
  const total = Math.max(0, subtotal + tax - discount);
  const itemCount = addQty(...lines.map((l) => l.quantity));

  const fetchProducts = useCallback(async (storeId) => {
    if (!storeId) return;
    wantedStore.current = storeId;
    try {
      setLoading(true);
      const data = await api.get(`/api/products/pos?storeId=${storeId}`);
      if (wantedStore.current !== storeId) return; // a newer store was chosen meanwhile
      setProducts(Array.isArray(data) ? data : []);
      setProductsStore(storeId);
    } catch (err) {
      setError('Failed to fetch products for the selected store');
      console.error(err);
    } finally {
      setLoading(false);
    }
  }, []);

  // Locks are per product: release a product when its last line leaves the cart.
  useEffect(() => {
    const inCart = new Set(lines.map((l) => l.productId));
    for (const id of [...lockedProducts.current]) {
      if (inCart.has(id)) continue;
      lockedProducts.current.delete(id);
      api
        .put(`/api/products/${id}/lock`, { lock: false, storeId: selectedStore }, { quiet: true })
        .then((p) => p && setProducts((prev) => prev.map((x) => (x.id === p.id ? p : x))))
        .catch((err) => console.error(`Failed to unlock product ${id}`, err));
    }
  }, [lines, selectedStore]);

  // Leaving the page (or changing store) releases every lock.
  useEffect(() => {
    const held = lockedProducts.current;
    return () => {
      for (const id of held) {
        api.put(`/api/products/${id}/lock`, { lock: false, storeId: selectedStore }, { quiet: true }).catch(() => {});
      }
      held.clear();
    };
  }, [selectedStore]);

  useEffect(() => {
    const fetchInitialData = async () => {
      try {
        setLoading(true);
        const fetchedCustomers = await api.get('/api/customers');
        setCustomers(fetchedCustomers);
        if (fetchedCustomers) {
          const walkIn = fetchedCustomers.find((c) => c.name === 'Walk-in Customer');
          setSelectedCustomer(walkIn ? walkIn.id : fetchedCustomers[0]?.id || null);
        }
        const fetchedStores = await api.get('/api/stores');
        setStores(fetchedStores);
        if (fetchedStores && fetchedStores.length > 0) setSelectedStore(String(fetchedStores[0].id));
        else setError('No stores found. Please add a store.');
      } catch (err) {
        setError('Failed to load initial data.');
        console.error(err);
      } finally {
        setLoading(false);
      }
    };
    fetchInitialData();
  }, []);

  useEffect(() => {
    if (selectedStore) fetchProducts(selectedStore);
  }, [selectedStore, fetchProducts]);

  // Changing the store keeps the cart. Once the new store's products are
  // loaded, each line gets that store's stock limit, the products are locked
  // there, and lines without enough stock are named in a warning.
  const changeStore = (value) => {
    if (value === selectedStore) return;
    recheckFor.current = lines.length ? value : null;
    setSelectedStore(value);
  };

  useEffect(() => {
    const store = recheckFor.current;
    if (!store || productsStore !== store) return;
    recheckFor.current = null;
    const byVariant = new Map();
    for (const p of products) for (const v of variantsOf(p)) byVariant.set(v.id, v);
    const label = (l) => `${l.name}${l.label ? ` (${l.label})` : ''}`;
    const missing = [];
    const short = [];
    const next = lines.map((l) => {
      const v = byVariant.get(l.variantId);
      const stock = v ? Math.max(0, variantStock(v)) : 0;
      if (stock <= 0) missing.push(label(l));
      else if (l.quantity > stock) short.push(`${label(l)} (${stock} here)`);
      return { ...l, maxQty: stock };
    });
    setLines(next);
    const storeName = stores.find((st) => String(st.id) === String(store))?.name || 'this store';
    const notes = [];
    if (missing.length) notes.push(`Not in stock at ${storeName}: ${missing.join(', ')}.`);
    if (short.length) notes.push(`Not enough at ${storeName}: ${short.join(', ')}.`);
    if (notes.length) notes.push('Change the quantities or remove these items before paying.');
    setError(notes.length ? notes.join(' ') : null);
    for (const id of new Set(next.map((l) => l.productId))) {
      api
        .put(`/api/products/${id}/lock`, { lock: true, storeId: store }, { quiet: true })
        .then((p) => {
          lockedProducts.current.add(id);
          setProducts((prev) => prev.map((x) => (x.id === p.id ? p : x)));
        })
        .catch((err) => {
          const name = next.find((l) => l.productId === id)?.name || 'An item';
          setError((prev) => `${prev ? `${prev} ` : ''}"${name}": ${err.message || 'could not be reserved at this store.'}`);
        });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- runs once per store change, when its products arrive
  }, [products, productsStore]);

  // Category pills come from the products on sale here, so cashiers need
  // no categories:view permission (the biller role does not have it).
  const categories = useMemo(() => [...new Set(products.map((p) => p.category).filter(Boolean))].sort((a, b) => a.localeCompare(b)), [products]);

  const filteredProducts = useMemo(() => {
    const q = searchTerm.trim().toLowerCase();
    return products.filter((p) => {
      if (activeCategory !== 'all' && p.category !== activeCategory) return false;
      if (!q) return true;
      return p.name.toLowerCase().includes(q) || variantsOf(p).some((v) => v.sku?.toLowerCase().includes(q));
    });
  }, [products, activeCategory, searchTerm]);

  const lockedByOther = useCallback((p) => isLockedByOther(p, currentUser?.id), [currentUser]);

  const changeQuantity = (key, delta) => {
    setError(null);
    const line = lines.find((l) => l.key === key);
    if (!line) return;
    const quantity = addQty(line.quantity, delta);
    if (quantity > line.maxQty) {
      setError(`Only ${fmtQty(line.maxQty)} of "${line.name}${line.label ? ` (${line.label})` : ''}" in stock.`);
      return;
    }
    setLines((prev) => prev.map((l) => (l.key === key ? { ...l, quantity } : l)).filter((l) => l.quantity > 0));
  };

  // addVariant puts one unit of a variant in the cart (or one more).
  const addVariant = useCallback(
    async (product, variant) => {
      setError(null);
      const existing = lines.find((l) => l.variantId === variant.id);
      if (existing) {
        changeQuantity(existing.key, 1);
        return;
      }
      try {
        // Lock the product for this till (refreshes our own lock).
        const locked = await api.put(`/api/products/${product.id}/lock`, { lock: true, storeId: selectedStore });
        lockedProducts.current.add(product.id);
        setProducts((prev) => prev.map((p) => (p.id === locked.id ? locked : p)));
        const fresh = variantsOf(locked).find((v) => v.id === variant.id) || variant;
        const available = variantStock(fresh);
        if (available <= 0) {
          setError(`"${product.name}${variantsOf(locked).length > 1 ? ` (${variantLabel(fresh)})` : ''}" is out of stock.`);
          return;
        }
        setLines((prev) => [
          ...prev,
          {
            key: fresh.id,
            productId: product.id,
            variantId: fresh.id,
            name: product.name,
            label: variantsOf(locked).length > 1 ? variantLabel(fresh) : '',
            price: Number(fresh.price),
            unitPrice: fresh.price,
            mrp: fresh.mrp ?? null,
            mrpPack: fresh.mrpPack ?? 1,
            aboveMrp: Boolean(fresh.aboveMrp),
            quantity: 1,
            maxQty: available,
            tax: locked.tax,
            taxType: locked.taxType,
            image: locked.image,
          },
        ]);
      } catch (err) {
        setError(err.message || `Could not add "${product.name}".`);
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps -- changeQuantity reads the same lines
    [lines, selectedStore]
  );

  const pickProduct = (product) => {
    const variants = variantsOf(product);
    if (variants.length > 1) setChoosing(product);
    else if (variants.length === 1) addVariant(product, variants[0]);
    else setError(`"${product.name}" has no options to sell.`);
  };

  function clearAll() {
    setLines([]);
    setError(null);
    setDiscount(0.0);
  }

  const askClear = async () => {
    const ok = await confirm({ title: 'Clear the cart?', body: 'All items are removed from the current sale.', confirmLabel: 'Clear cart', destructive: true });
    if (ok) clearAll();
  };

  // A changed cart is a different request: it needs a new key.
  useEffect(() => {
    idemKey.current = null;
  }, [lines, discount, selectedCustomer, selectedStore]);

  const saleBody = () => ({
    orderItems: lines.map((l) => ({ productId: l.productId, variantId: l.variantId, quantity: l.quantity, unitPrice: l.unitPrice })),
    customerId: Number(selectedCustomer),
    storeId: Number(selectedStore),
    discount,
  });

  // openPay asks the server for the total first (C-04: the cart's own total
  // is only an estimate), so that the payments add up to what is charged.
  const openPay = async () => {
    if (quoting) return;
    if (!selectedStore || !selectedCustomer) {
      setError('Select a store and a customer first.');
      return;
    }
    setError(null);
    setQuoting(true);
    try {
      const q = await api.post('/api/sales/quote', saleBody(), { quiet: true });
      setPayTotal(Number(q.total));
    } catch (err) {
      const changes = priceChanges(err);
      if (changes) setChangedPrices(changes);
      else setError(isRetryable(err) ? 'No answer from the server. Check the connection and press Pay again.' : saleError(err));
    } finally {
      setQuoting(false);
    }
  };

  // processOrder sends the sale with its payments.
  const processOrder = async (paymentData) => {
    if (!idemKey.current) idemKey.current = newIdempotencyKey();
    const { receiptEmail, ...payment } = paymentData;
    const orderData = { ...saleBody(), ...payment, ...(receiptEmail ? { receiptEmail } : {}) };
    try {
      const result = await api.post('/api/sales', orderData, { headers: { 'Idempotency-Key': idemKey.current }, quiet: true });
      idemKey.current = null;
      setPayTotal(null);
      setCartOpen(false);
      setCompletedSale(result);
      setShowReceipt(true);
    } catch (err) {
      if (!isRetryable(err)) idemKey.current = null;
      const changes = priceChanges(err);
      if (changes) {
        setPayTotal(null);
        setChangedPrices(changes);
        return;
      }
      // Shown in the payment window, which stays open.
      throw new Error(
        isRetryable(err)
          ? 'No answer from the server. The sale may already be saved. Press "Process Payment" again: it will not be charged twice.'
          : saleError(err)
      );
    }
  };

  const acceptNewPrices = () => {
    const byVariant = new Map((changedPrices || []).map((c) => [c.variantId, c.unitPrice]));
    setLines((prev) =>
      prev.map((l) => {
        if (!byVariant.has(l.variantId)) return l;
        const price = Number(byVariant.get(l.variantId));
        const taxRate = Number(String(l.tax ?? '').match(/(\d+(\.\d+)?)/)?.[1] || 0);
        const above = aboveMrp({ price, mrp: l.mrp, mrpPack: l.mrpPack, taxRate, taxType: l.taxType, pricesIncludeTax: settings?.pricesIncludeTax });
        return { ...l, unitPrice: byVariant.get(l.variantId), price, aboveMrp: above };
      })
    );
    setChangedPrices(null);
  };

  const selectedCustomerObj = customers.find((c) => String(c.id) === String(selectedCustomer));
  const walkInId = settings?.defaultCustomerId ?? customers.find((c) => c.name === 'Walk-in Customer')?.id;

  if (loading && products.length === 0) {
    return <div className="flex h-full items-center justify-center text-muted-foreground">Loading products...</div>;
  }

  const cart = (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex items-center justify-between gap-2 border-b px-4 py-2.5 max-md:pr-14">
        <CartHeader count={itemCount}>
          <span className="truncate">{selectedCustomerObj?.name || 'Walk-in Customer'}</span>
        </CartHeader>
        {lines.length > 0 && (
          <Button variant="ghost" size="sm" className="text-danger hover:bg-danger-bg hover:text-danger" onClick={askClear}>
            <X className="size-4" aria-hidden="true" /> Clear
          </Button>
        )}
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto scrollbar-thin">
        {lines.length === 0 ? (
          <div className="flex h-full flex-col items-center justify-center p-6 text-center">
            <IconTile icon={ShoppingCart} size="lg" className="mb-3" />
            <p className="text-sm font-medium">Cart is empty</p>
            <p className="mt-1 text-xs text-muted-foreground">Tap products to add them to the sale.</p>
          </div>
        ) : (
          <ul className="divide-y" aria-label="Cart">
            {lines.map((l) => (
              <li key={l.key} className="flex gap-3 p-3">
                <ProductImage name={l.name} src={l.image} size={44} />
                <div className="flex min-w-0 flex-1 flex-col">
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <p className="truncate text-sm font-semibold text-navy">{l.name}</p>
                      {l.label && <p className="truncate text-xs text-muted-foreground">{l.label}</p>}
                      <p className="text-xs text-muted-foreground tabular-nums">
                        {formatCurrency(l.price)} each{l.mrp != null ? ` · MRP ${mrpText(l.mrp, l.mrpPack, formatCurrency)}` : ''}
                      </p>
                      {l.aboveMrp && <p className="mt-0.5 text-xs font-medium text-danger">Price with tax is above MRP. The sale is refused unless a discount brings it to the MRP.</p>}
                      {l.maxQty <= 0 ? (
                        <p className="mt-0.5 text-xs font-medium text-danger-fg">Not in stock at this store</p>
                      ) : (
                        l.quantity > l.maxQty && <p className="mt-0.5 text-xs font-medium text-warning-fg">Only {l.maxQty} at this store</p>
                      )}
                    </div>
                    <Button variant="ghost" size="icon" className="size-9 shrink-0 text-muted-foreground hover:text-danger" aria-label={`Remove ${l.name}${l.label ? ` ${l.label}` : ''}`} onClick={() => setLines((prev) => prev.filter((x) => x.key !== l.key))}>
                      <Trash2 className="size-4" aria-hidden="true" />
                    </Button>
                  </div>
                  <div className="mt-1 flex items-center justify-between">
                    <QtyStepper
                      value={fmtQty(l.quantity)}
                      onDecrease={() => changeQuantity(l.key, -1)}
                      onIncrease={() => changeQuantity(l.key, 1)}
                      increaseDisabled={l.quantity >= l.maxQty}
                    />
                    <p className="text-sm font-bold text-navy tabular-nums">{formatCurrency(l.price * l.quantity)}</p>
                  </div>
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>
      <div className="space-y-2 border-t bg-muted/40 p-4">
        <div className="flex items-center justify-between text-sm">
          <span className="text-muted-foreground">Subtotal</span>
          <span className="font-medium tabular-nums">{formatCurrency(subtotal)}</span>
        </div>
        <div className="flex items-center justify-between text-sm">
          <label htmlFor="pos-discount" className="text-muted-foreground">Discount</label>
          <Input
            id="pos-discount"
            type="text"
            inputMode="decimal"
            className="h-9 w-28 text-right tabular-nums"
            value={discount ? String(discount) : ''}
            placeholder="0.00"
            onChange={(e) => setDiscount(parseFloat(e.target.value.replace(/[^0-9.]/g, '')) || 0)}
          />
        </div>
        <div className="flex items-center justify-between text-sm">
          <span className="text-muted-foreground">{settings?.taxLabel || 'Tax'}</span>
          <span className="font-medium tabular-nums">{formatCurrency(tax)}</span>
        </div>
        <div className="flex items-center justify-between border-t pt-2">
          <span className="text-base font-bold text-navy">Total</span>
          <span className="text-2xl font-extrabold tabular-nums text-navy">{formatCurrency(total)}</span>
        </div>
        <Button className="h-12 w-full rounded-xl text-base font-bold" disabled={!lines.length || quoting} onClick={openPay}>
          <Banknote className="size-5" aria-hidden="true" /> Pay {formatCurrency(total)}
        </Button>
      </div>
    </div>
  );

  return (
    <div className="flex h-full min-h-0 flex-col overflow-hidden md:flex-row">
      {/* Products */}
      <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
        <div className="space-y-2 px-3 pt-3 sm:px-4 sm:pt-4 lg:px-5">
          {error && <InlineAlert onClose={() => setError(null)}>{error}</InlineAlert>}
          <div className="flex flex-wrap items-center gap-2">
            <SearchBox
              className="w-full lg:w-auto lg:min-w-[14rem] lg:flex-1"
              value={searchTerm}
              onChange={setSearchTerm}
              placeholder="Search by name or SKU…"
              label="Search products by name or SKU"
              onKeyDown={(e) => {
                if (e.key !== 'Enter') return;
                const q = searchTerm.trim().toLowerCase();
                // Exact SKU first, then the only match.
                for (const p of filteredProducts) {
                  const v = variantsOf(p).find((x) => x.sku?.toLowerCase() === q);
                  if (v && !lockedByOther(p)) {
                    addVariant(p, v);
                    setSearchTerm('');
                    return;
                  }
                }
                const usable = filteredProducts.filter((p) => !lockedByOther(p) && productStock(p) > 0);
                if (usable.length === 1) {
                  pickProduct(usable[0]);
                  setSearchTerm('');
                }
              }}
            />
            <Select value={selectedStore} onValueChange={changeStore} disabled={stores.length === 0}>
              {/* Phones: store, customer and Add customer share one row. */}
              <SelectTrigger className="h-10 w-[34%] min-w-0 shrink-0 max-sm:gap-1 max-sm:px-2.5 sm:w-[170px]" aria-label="Store">
                <SelectValue placeholder="Select store" />
              </SelectTrigger>
              <SelectContent>
                {stores.map((store) => (
                  <SelectItem key={store.id} value={String(store.id)}>
                    {store.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <div className="flex min-w-0 flex-1 gap-2 lg:w-[310px] lg:flex-none">
              <Select value={String(selectedCustomer || '')} onValueChange={setSelectedCustomer}>
                <SelectTrigger className="h-10 min-w-0 flex-1 max-sm:gap-1 max-sm:px-2.5" aria-label="Customer">
                  <SelectValue placeholder="Select customer" />
                </SelectTrigger>
                <SelectContent>
                  {customers.map((c) => (
                    <SelectItem key={c.id} value={String(c.id)}>
                      {c.name} {c.phone ? `(${c.phone})` : ''}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Button variant="outline" className="h-10 shrink-0 max-sm:w-10 max-sm:px-0" onClick={() => setShowCustomerForm(true)}>
                <UserPlus className="size-4" aria-hidden="true" /> <span className="hidden sm:inline">Add new</span>
                <span className="sr-only sm:hidden">Add customer</span>
              </Button>
            </div>
          </div>
          <div className="no-scrollbar -mx-3 flex gap-1.5 overflow-x-auto px-3 pb-1 sm:-mx-4 sm:px-4 lg:-mx-5 lg:px-5">
            <CategoryPill active={activeCategory === 'all'} onClick={() => setActiveCategory('all')}>
              All
            </CategoryPill>
            {categories.map((c) => (
              <CategoryPill key={c} active={activeCategory === c} onClick={() => setActiveCategory(c)}>
                {c}
              </CategoryPill>
            ))}
          </div>
        </div>

        <div className={cn('min-h-0 flex-1 overflow-y-auto px-3 pt-2 pb-3 scrollbar-thin sm:px-4 sm:pb-4 lg:px-5', lines.length && 'max-md:pb-24')}>
          {filteredProducts.length === 0 ? (
            <div className="flex h-full flex-col items-center justify-center text-center text-muted-foreground">
              <Search className="mb-2 size-8 opacity-40" aria-hidden="true" />
              <p className="text-sm font-medium">No products found</p>
              <p className="mt-1 text-xs">Try another search or category.</p>
            </div>
          ) : (
            <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-3 sm:gap-3 lg:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-6">
              {filteredProducts.map((p) => (
                <ProductTile key={p.id} product={p} lockedByOther={lockedByOther(p)} onPick={pickProduct} />
              ))}
            </div>
          )}
        </div>

        {/* Phones: a cart bar instead of the side panel. */}
        {lines.length > 0 && (
          <div className="fixed inset-x-0 bottom-0 z-30 border-t bg-card p-3 pb-[max(12px,env(safe-area-inset-bottom))] md:hidden">
            <Button className="h-12 w-full justify-between rounded-xl text-base" onClick={() => setCartOpen(true)}>
              <span>
                {itemCount} {itemCount === 1 ? 'item' : 'items'} · <span className="tabular-nums">{formatCurrency(total)}</span>
              </span>
              <span>Review</span>
            </Button>
          </div>
        )}
      </div>

      {/* Cart panel: tablets and desktops */}
      <aside className="hidden min-h-0 w-[340px] shrink-0 flex-col overflow-hidden rounded-2xl border bg-card shadow-xs md:my-4 md:mr-4 md:flex lg:mr-5 lg:w-96" aria-label="Current sale">
        {cart}
      </aside>

      {/* Cart sheet: phones */}
      <Dialog open={cartOpen} onOpenChange={setCartOpen}>
        <DialogContent sheet showCloseButton className="flex h-[calc(100dvh-2rem)] flex-col gap-0 overflow-hidden p-0 md:hidden">
          <DialogTitle className="sr-only">Current sale</DialogTitle>
          <DialogDescription className="sr-only">Items, totals and payment</DialogDescription>
          {cart}
        </DialogContent>
      </Dialog>

      {/* Choose option (products with several variants) */}
      <VariantSheet product={choosing} lines={lines} onPick={addVariant} onClose={() => setChoosing(null)} />

      {showCustomerForm && (
        <CustomerForm
          isOpen={showCustomerForm}
          onClose={() => setShowCustomerForm(false)}
          onAddCustomer={(customer) => {
            setCustomers((prev) => [...prev, customer]);
            setSelectedCustomer(customer.id);
          }}
        />
      )}

      <PaymentSheet
        open={payTotal !== null}
        onClose={() => setPayTotal(null)}
        total={payTotal ?? total}
        customerEmail={selectedCustomerObj?.email || ''}
        onPay={processOrder}
        creditCustomer={selectedCustomerObj && String(selectedCustomerObj.id) !== String(walkInId) ? selectedCustomerObj.id : null}
        {...accountFor(selectedCustomerObj, { canCredit: hasPermission('sales', 'credit'), walkInId })}
      />

      {showReceipt && (
        <Receipt
          isOpen={showReceipt}
          onClose={() => {
            setShowReceipt(false);
            setCompletedSale(null);
            clearAll();
          }}
          sale={completedSale}
          store={stores.find((st) => String(st.id) === String(selectedStore))}
        />
      )}

      <PriceChangedDialog
        changes={changedPrices}
        nameOf={(c) => {
          const l = lines.find((i) => i.variantId === c.variantId);
          return l ? `${l.name}${l.label ? ` (${l.label})` : ''}` : undefined;
        }}
        onAccept={acceptNewPrices}
        onClose={() => setChangedPrices(null)}
      />
    </div>
  );
}
