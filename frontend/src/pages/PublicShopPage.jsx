import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom';
import { ArrowUpDown, Clock, LayoutGrid, MapPin, PackageSearch, Phone, Search, Store, X } from 'lucide-react';
import { toast } from '../../shared/toast/store';
import ProductCard from '@/components/storefront/ProductCard';
import ProductDialog from '@/components/storefront/ProductDialog';
import { mapsHref, telHref } from '@/components/storefront/links';
import { Button } from '@/components/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { cn } from '@/lib/utils';

const SORTS = [
  { value: 'newest', label: 'Newest first' },
  { value: 'price_asc', label: 'Price: low to high' },
  { value: 'price_desc', label: 'Price: high to low' },
  { value: 'name_asc', label: 'Name: A to Z' },
];
const GRID = 'grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-5 lg:grid-cols-4 xl:grid-cols-5';
const WIDTH = 'mx-auto w-full max-w-7xl px-4 sm:px-6 lg:px-8';
const FIELD =
  'h-10 rounded-lg border border-input bg-card text-sm focus-visible:border-primary focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none';

async function getJson(url, signal) {
  const res = await fetch(url, { signal });
  if (!res.ok) throw Object.assign(new Error(`HTTP ${res.status}`), { status: res.status });
  return res.json();
}

// useShop loads the shop's header, categories, featured products and the
// tenant's other stores. Only the header is needed to show the page.
function useShop(api, onMissing) {
  const [state, setState] = useState({ shop: null, failed: false });
  const [extras, setExtras] = useState({ categories: [], featured: [], stores: [] });
  const [attempt, setAttempt] = useState(0);
  const missing = useRef(onMissing);
  useEffect(() => {
    missing.current = onMissing;
  });

  useEffect(() => {
    const ctl = new AbortController();
    const optional = (url) => getJson(url, ctl.signal).catch(() => null);
    (async () => {
      try {
        const [store, tenant] = await Promise.all([getJson(api, ctl.signal), optional('/api/public/tenant-info')]);
        if (ctl.signal.aborted) return;
        // Customers know the business ("Test Pharmacy"), not the name of
        // one store ("Main Store").
        const shop = { ...store, storeName: store.name, name: tenant?.name || store.name, logo: store.logo || tenant?.logoUrl };
        setState({ shop, failed: false });
        if (!shop.isPublicEnabled) return;
        const [categories, featured, stores] = await Promise.all([
          optional(`${api}/categories`),
          optional(`${api}/featured`),
          optional('/api/public/shops'),
        ]);
        if (ctl.signal.aborted) return;
        setExtras({ categories: categories || [], featured: featured || [], stores: stores?.stores || [] });
      } catch (err) {
        if (ctl.signal.aborted) return;
        if (err.status === 404 && missing.current) missing.current();
        else setState({ shop: null, failed: true });
      }
    })();
    return () => ctl.abort();
  }, [api, attempt]);

  const retry = () => {
    setState({ shop: null, failed: false });
    setAttempt((n) => n + 1);
  };
  return { ...state, ...extras, retry };
}

// useProducts loads the products for the filters, a page at a time.
function useProducts(api, enabled, { query, categoryId, sort }) {
  const [attempt, setAttempt] = useState(0);
  const [data, setData] = useState({ key: null, items: [], total: 0, page: 0, pages: 0, failed: false });
  const [loadingMore, setLoadingMore] = useState(false);

  const params = new URLSearchParams({ sort });
  if (query) params.set('search', query);
  if (categoryId) params.set('categoryId', categoryId);
  const url = `${api}/products?${params}`;
  const key = `${attempt} ${url}`;

  useEffect(() => {
    if (!enabled) return undefined;
    const ctl = new AbortController();
    getJson(url, ctl.signal)
      .then((d) => setData({ key, items: d.data || [], total: d.pagination.total, page: 1, pages: d.pagination.totalPages, failed: false }))
      .catch(() => {
        if (!ctl.signal.aborted) setData({ key, items: [], total: 0, page: 0, pages: 0, failed: true });
      });
    return () => ctl.abort();
  }, [enabled, key, url]);

  const loadMore = async () => {
    setLoadingMore(true);
    try {
      const d = await getJson(`${url}&page=${data.page + 1}`);
      // Dropped when the filters changed meanwhile. A product added to the
      // shop between two pages can come twice: keep the first.
      setData((s) => {
        if (s.key !== key) return s;
        const have = new Set(s.items.map((p) => p.id));
        return { ...s, items: [...s.items, ...(d.data || []).filter((p) => !have.has(p.id))], total: d.pagination.total, page: s.page + 1, pages: d.pagination.totalPages };
      });
    } catch {
      toast.error('Could not load more products. Please try again.');
    } finally {
      setLoadingMore(false);
    }
  };

  return { ...data, loading: data.key !== key, loadingMore, loadMore, retry: () => setAttempt((n) => n + 1) };
}

// useLinkedProduct is the product in the address (/product/12): from the
// products already on the page, or loaded on its own (a shared link).
function useLinkedProduct(api, enabled, productId, loaded, onMissing) {
  const [fetched, setFetched] = useState(null);
  const listed = productId ? loaded.find((p) => String(p.id) === productId) : null;
  const known = listed || (fetched && fetched.ref === productId ? fetched.product : null);
  const needed = enabled && productId && !known ? productId : null;
  const missing = useRef(onMissing);
  useEffect(() => {
    missing.current = onMissing;
  });

  useEffect(() => {
    if (!needed) return undefined;
    const ctl = new AbortController();
    getJson(`${api}/products/${encodeURIComponent(needed)}`, ctl.signal)
      .then((d) => setFetched({ ref: needed, product: d.product }))
      .catch((err) => {
        if (ctl.signal.aborted) return;
        toast.error(err.status === 404 ? 'That product is not in this shop any more.' : 'Could not open that product. Please try again.');
        missing.current();
      });
    return () => ctl.abort();
  }, [api, needed]);

  return productId ? known : null;
}

// StoreSwitcher moves between the tenant's public stores: the default one
// lives at /, the others at /shop/:slug. Hidden with fewer than two.
function StoreSwitcher({ stores, current, homeSlug }) {
  const navigate = useNavigate();
  if (stores.length < 2 || !stores.some((s) => s.slug === current)) return null;
  const path = (slug) => (homeSlug && slug.toLowerCase() === homeSlug.toLowerCase() ? '/' : `/shop/${encodeURIComponent(slug)}`);
  return (
    <label className="shrink-0">
      <span className="sr-only">Store</span>
      <select value={current} onChange={(e) => navigate(path(e.target.value))} className={cn(FIELD, 'max-w-36 px-3 font-medium text-ellipsis sm:max-w-56')}>
        {stores.map((s) => (
          <option key={s.slug} value={s.slug}>
            {s.name}
          </option>
        ))}
      </select>
    </label>
  );
}

function ShopLogo({ shop, className }) {
  return (
    <div className={cn('flex shrink-0 items-center justify-center overflow-hidden rounded-xl bg-primary font-bold text-white', className)}>
      {shop.logo ? <img src={shop.logo} alt="" className="size-full object-cover" /> : shop.name[0]?.toUpperCase()}
    </div>
  );
}

// placeName says where to go: the business, with the store when there are
// several.
function placeName(shop, stores) {
  if (stores.length < 2) return shop.name;
  return shop.storeName.toLowerCase().includes(shop.name.toLowerCase()) ? shop.storeName : `${shop.name}, ${shop.storeName}`;
}

const ALL = 'all'; // the dropdown cannot have an empty value

function FilterSelect({ label, icon: Icon, value, onChange, options, className }) {
  return (
    <div className={cn('min-w-0', className)}>
      <span aria-hidden="true" className="mb-1.5 block text-xs font-medium text-muted-foreground">
        {label}
      </span>
      <Select value={value} onValueChange={onChange}>
        <SelectTrigger aria-label={label} className="w-full min-w-0 rounded-xl font-medium hover:border-primary/50 data-[size=default]:h-11">
          <span className="flex min-w-0 items-center gap-2">
            <Icon className="text-primary max-sm:hidden" />
            <span className="truncate">
              <SelectValue />
            </span>
          </span>
        </SelectTrigger>
        <SelectContent className="max-h-[min(22rem,var(--radix-select-content-available-height))]">
          {options.map((o) => (
            <SelectItem key={o.value} value={o.value} className="min-h-10 pl-3 data-[state=checked]:font-semibold">
              {o.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
}

// Filters is the bar above the products: the category on the left, sorting
// on the right. On phones they share the width.
function Filters({ categories, categoryId, onCategory, sort, onSort }) {
  const hasCategories = categories.length > 1;
  return (
    <div className={cn('grid gap-3 sm:flex', hasCategories && 'grid-cols-2')}>
      {hasCategories && (
        <FilterSelect
          label="Category"
          icon={LayoutGrid}
          value={categoryId === null ? ALL : String(categoryId)}
          onChange={(v) => onCategory(v === ALL ? null : Number(v))}
          options={[{ value: ALL, label: 'All categories' }, ...categories.map((c) => ({ value: String(c.id), label: c.name }))]}
          className="sm:w-64"
        />
      )}
      <FilterSelect label="Sort by" icon={ArrowUpDown} value={sort} onChange={onSort} options={SORTS} className="sm:ml-auto sm:w-56" />
    </div>
  );
}

// ShopContact is where and when to visit, in the footer.
function ShopContact({ shop }) {
  if (!shop.address && !shop.phone && !shop.openingHours) return null;
  const row = 'inline-flex items-center gap-2';
  return (
    <div className="flex flex-col gap-x-8 gap-y-3 border-b py-6 text-sm sm:flex-row sm:flex-wrap">
      {shop.address && (
        <a href={mapsHref(shop)} target="_blank" rel="noopener noreferrer" className={cn(row, 'underline-offset-4 hover:underline')}>
          <MapPin className="size-4 shrink-0 text-primary" /> {shop.address}
        </a>
      )}
      {shop.phone && (
        <a href={telHref(shop.phone)} className={cn(row, 'underline-offset-4 hover:underline')}>
          <Phone className="size-4 shrink-0 text-primary" /> {shop.phone}
        </a>
      )}
      {shop.openingHours && (
        <span className={row}>
          <Clock className="size-4 shrink-0 text-primary" /> {shop.openingHours}
        </span>
      )}
    </div>
  );
}

function SkeletonGrid() {
  return (
    <div className={GRID} role="status" aria-label="Loading products">
      {Array.from({ length: 10 }, (_, i) => (
        <div key={i} className="overflow-hidden rounded-2xl border bg-card">
          <div className="aspect-square animate-pulse bg-muted" />
          <div className="space-y-2 p-4">
            <div className="h-3 w-1/2 animate-pulse rounded bg-muted" />
            <div className="h-4 w-4/5 animate-pulse rounded bg-muted" />
          </div>
        </div>
      ))}
    </div>
  );
}

function Message({ icon: Icon, title, children, action }) {
  return (
    <div className="mx-auto flex max-w-md flex-col items-center px-4 py-16 text-center">
      <div className="flex size-14 items-center justify-center rounded-full bg-teal-soft text-primary">
        <Icon className="size-6" />
      </div>
      <h2 className="mt-4 text-lg font-bold">{title}</h2>
      <p className="mt-1 text-sm text-muted-foreground">{children}</p>
      {action && <div className="mt-5">{action}</div>}
    </div>
  );
}

// PublicShopPage is a store's public storefront. Root.jsx passes the store
// slug (the default store at /, any other at /shop/:slug), the default
// store's slug for the switcher (null when / shows the sign-in), and
// onMissing for a store that does not exist. An open product is part of
// the address, so it can be shared and the Back button closes it.
export default function PublicShopPage({ slug, homeSlug = null, onMissing }) {
  const api = `/api/public/shop/${encodeURIComponent(slug)}`;
  const base = homeSlug === slug ? '' : `/shop/${encodeURIComponent(slug)}`;
  const productPath = (p) => `${base}/product/${p.id}`;

  const { productId } = useParams();
  const { state: navState } = useLocation();
  const navigate = useNavigate();

  const [text, setText] = useState('');
  const [query, setQuery] = useState('');
  const [categoryId, setCategoryId] = useState(null);
  const [sort, setSort] = useState('newest');

  const { shop, failed, categories, featured, stores, retry } = useShop(api, onMissing);
  const open = !!shop?.isPublicEnabled;
  const list = useProducts(api, open, { query, categoryId, sort });

  const closeProduct = () => {
    if (navState?.fromList) navigate(-1);
    else navigate(base || '/', { replace: true });
  };
  const product = useLinkedProduct(api, open, productId, [...list.items, ...featured], () => navigate(base || '/', { replace: true }));

  // Search once typing pauses, not on every key.
  useEffect(() => {
    const t = setTimeout(() => setQuery(text.trim()), 300);
    return () => clearTimeout(t);
  }, [text]);

  // The storefront is always light. Without a class on <html>, a device in
  // dark mode turns the text tokens light too (shared/tokens.css) and the
  // names and prices vanish on the white cards.
  useLayoutEffect(() => {
    const { classList } = document.documentElement;
    classList.remove('dark');
    classList.add('light');
    return () => classList.remove('light');
  }, []);

  // The tab shows the business name; the staff app's title comes back after.
  const shopName = shop?.name;
  useEffect(() => {
    if (!shopName) return undefined;
    const before = document.title;
    document.title = shopName;
    return () => {
      document.title = before;
    };
  }, [shopName]);

  const clearFilters = () => {
    setText('');
    setQuery('');
    setCategoryId(null);
  };

  // html and body do not scroll (index.css, for the staff app), so the
  // storefront scrolls in its own box.
  const shell = 'h-dvh overflow-x-hidden overflow-y-auto bg-background text-foreground';

  if (failed || (shop && !open)) {
    return (
      <div className={cn(shell, 'flex items-center')}>
        {failed ? (
          <Message icon={Store} title="The shop did not load" action={<Button onClick={retry}>Try again</Button>}>
            Check your connection and try again.
          </Message>
        ) : (
          <Message icon={Store} title={`${shop.name} is not online right now`}>
            The online shop is turned off at the moment. Please visit the shop in person.
          </Message>
        )}
      </div>
    );
  }
  if (!shop) {
    return (
      <div className={shell}>
        <div className="h-16 border-b bg-card" />
        <div className={cn(WIDTH, 'py-8')}>
          <SkeletonGrid />
        </div>
      </div>
    );
  }

  const filtered = !!(query || categoryId);

  return (
    <div className={shell}>
      <header className="sticky top-0 z-30 border-b bg-card">
        <div className={cn(WIDTH, 'flex flex-wrap items-center gap-x-4 gap-y-3 py-3')}>
          <div className="flex w-full min-w-0 items-center gap-3 sm:w-auto sm:max-w-[45%]">
            <ShopLogo shop={shop} className="size-10 text-lg" />
            <h1 className="truncate text-lg leading-tight font-bold text-navy sm:text-xl">{shop.name}</h1>
          </div>
          <div className="relative min-w-0 flex-1 sm:ml-auto sm:max-w-md">
            <Search className="pointer-events-none absolute top-3 left-3 size-4 text-muted-foreground" />
            <input
              type="search"
              aria-label="Search products"
              placeholder="Search products"
              maxLength={100}
              value={text}
              onChange={(e) => setText(e.target.value)}
              className={cn(FIELD, 'w-full pr-10 pl-9 placeholder:text-muted-foreground [&::-webkit-search-cancel-button]:hidden')}
            />
            {text && (
              <button
                type="button"
                aria-label="Clear search"
                onClick={() => setText('')}
                className="absolute top-0 right-0 flex size-10 items-center justify-center rounded-lg text-muted-foreground hover:text-foreground"
              >
                <X className="size-4" />
              </button>
            )}
          </div>
          <StoreSwitcher stores={stores} current={shop.slug} homeSlug={homeSlug} />
        </div>
      </header>

      <main className={cn(WIDTH, 'space-y-6 py-5 sm:space-y-8 sm:py-8')}>
        {featured.length > 0 && !filtered && (
          <section aria-labelledby="featured">
            <h2 id="featured" className="mb-4 text-xl font-bold">
              Featured
            </h2>
            <div className={GRID}>
              {featured.map((p) => (
                <ProductCard key={p.id} product={p} to={productPath(p)} />
              ))}
            </div>
          </section>
        )}

        <section aria-labelledby="products" className="space-y-5 sm:space-y-6">
          <h2 id="products" className="sr-only">
            Products
          </h2>
          <Filters categories={categories} categoryId={categoryId} onCategory={setCategoryId} sort={sort} onSort={setSort} />
          {/* Not shown; tells screen readers what a search or filter found. */}
          <p className="sr-only" aria-live="polite">
            {list.loading || list.failed ? '' : `${list.total} ${list.total === 1 ? 'product' : 'products'}`}
          </p>

          {list.failed && !list.loading ? (
            <Message icon={PackageSearch} title="The products did not load" action={<Button onClick={list.retry}>Try again</Button>}>
              Check your connection and try again.
            </Message>
          ) : list.items.length > 0 ? (
            <>
              <div className={cn(GRID, 'transition-opacity', list.loading && 'opacity-50')} aria-busy={list.loading}>
                {list.items.map((p) => (
                  <ProductCard key={p.id} product={p} to={productPath(p)} />
                ))}
              </div>
              {list.page < list.pages && !list.loading && (
                <div className="mt-8 flex flex-col items-center gap-3">
                  <Button variant="outline" size="lg" onClick={list.loadMore} disabled={list.loadingMore}>
                    {list.loadingMore ? 'Loading…' : 'Show more products'}
                  </Button>
                </div>
              )}
            </>
          ) : list.loading ? (
            <SkeletonGrid />
          ) : filtered ? (
            <Message icon={PackageSearch} title="Nothing found" action={<Button variant="outline" onClick={clearFilters}>Show all products</Button>}>
              Try another word or category.
            </Message>
          ) : (
            <Message icon={PackageSearch} title="No products here yet">
              Please visit the shop to see what is available.
            </Message>
          )}
        </section>
      </main>

      <footer className="mt-8 border-t bg-card">
        <div className={WIDTH}>
          <ShopContact shop={shop} />
          <div className="flex flex-col items-center justify-between gap-2 py-6 text-sm text-muted-foreground sm:flex-row">
            <p>
              © {new Date().getFullYear()} {shop.name}
            </p>
            <p>Powered by MintoBill</p>
            <Link to="/login" rel="nofollow" className="underline-offset-4 hover:text-foreground hover:underline">
              Staff sign-in
            </Link>
          </div>
        </div>
      </footer>

      <ProductDialog product={product} shop={{ ...shop, name: placeName(shop, stores) }} onClose={closeProduct} />
    </div>
  );
}
