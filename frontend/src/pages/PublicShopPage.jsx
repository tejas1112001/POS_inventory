import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom';
import { ArrowUpDown, ChevronDown, ChevronLeft, ChevronRight, Clock, LayoutGrid, LogIn, MapPin, PackageSearch, Phone, Search, ShoppingBag, Star, Store, X } from 'lucide-react';
import { toast } from '../../shared/toast/store';
import { EmptyBag, Waves } from '@/components/storefront/Art';
import ProductCard from '@/components/storefront/ProductCard';
import ProductDialog from '@/components/storefront/ProductDialog';
import { mapsHref, telHref } from '@/components/storefront/links';
import { Button } from '@/components/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { shortStoreName } from '@/lib/storefront';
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

// Products per page: six rows of two on a phone, whole rows of two, four or
// five on wider screens. "Show more products" asks for the next page.
const pageSize = () => (window.matchMedia('(min-width: 640px)').matches ? 20 : 12);
const FIRST_ROW = 5; // pictures on screen when the page opens

async function getJson(url, signal) {
  const res = await fetch(url, { signal });
  if (!res.ok) throw Object.assign(new Error(`HTTP ${res.status}`), { status: res.status });
  return res.json();
}

// useShop loads the shop's header, categories, featured products and the
// tenant's other stores, all at once. Only the header is needed to show the
// page; the rest appears as it arrives.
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
      const more = Promise.all([optional(`${api}/categories`), optional(`${api}/featured`), optional('/api/public/shops')]);
      try {
        const [store, tenant] = await Promise.all([getJson(api, ctl.signal), optional('/api/public/tenant-info')]);
        if (ctl.signal.aborted) return;
        // Customers know the business ("Test Pharmacy"), not the name of
        // one store ("Main Store").
        const shop = { ...store, storeName: store.name, name: tenant?.name || store.name, logo: store.logo || tenant?.logoUrl };
        setState({ shop, failed: false });
        if (!shop.isPublicEnabled) return;
        const [categories, featured, stores] = await more;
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

// useProducts loads the products for the filters, a page at a time. The
// first page is asked for together with the shop's header, not after it.
function useProducts(api, { query, categoryId, sort }) {
  const [limit] = useState(pageSize); // the same for every page of the list
  const [attempt, setAttempt] = useState(0);
  const [data, setData] = useState({ key: null, items: [], total: 0, page: 0, pages: 0, failed: false });
  const [loadingMore, setLoadingMore] = useState(false);

  const params = new URLSearchParams({ sort, limit });
  if (query) params.set('search', query);
  if (categoryId) params.set('categoryId', categoryId);
  const url = `${api}/products?${params}`;
  const key = `${attempt} ${url}`;

  useEffect(() => {
    const ctl = new AbortController();
    getJson(url, ctl.signal)
      .then((d) => setData({ key, items: d.data || [], total: d.pagination.total, page: 1, pages: d.pagination.totalPages, failed: false }))
      .catch(() => {
        if (!ctl.signal.aborted) setData({ key, items: [], total: 0, page: 0, pages: 0, failed: true });
      });
    return () => ctl.abort();
  }, [key, url]);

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
// lives at /, the others at /shop/:slug.
function StoreSwitcher({ stores, shop, homeSlug }) {
  const navigate = useNavigate();
  const path = (slug) => (homeSlug && slug.toLowerCase() === homeSlug.toLowerCase() ? '/' : `/shop/${encodeURIComponent(slug)}`);
  return (
    <label className="relative max-w-[50%] min-w-0 shrink-0 sm:max-w-56">
      <span className="sr-only">Store</span>
      <MapPin aria-hidden="true" className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-primary" />
      <select
        value={shop.slug}
        onChange={(e) => navigate(path(e.target.value))}
        className={cn(FIELD, 'w-full cursor-pointer appearance-none rounded-full pr-9 pl-8.5 font-medium text-ellipsis text-navy hover:border-primary/50 sm:h-11')}
      >
        {stores.map((s) => (
          <option key={s.slug} value={s.slug}>
            {shortStoreName(s.name, shop.name)}
          </option>
        ))}
      </select>
      <ChevronDown aria-hidden="true" className="pointer-events-none absolute top-1/2 right-3 size-4 -translate-y-1/2 text-muted-foreground" />
    </label>
  );
}

function ShopLogo({ shop, className }) {
  return (
    <div className={cn('flex shrink-0 items-center justify-center overflow-hidden rounded-full bg-linear-to-br from-teal to-primary font-bold text-white shadow-sm', className)}>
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

// FilterSelect is a dropdown on the same line as a heading.
function FilterSelect({ label, icon: Icon, value, onChange, options, className }) {
  return (
    <Select value={value} onValueChange={onChange}>
      <SelectTrigger
        aria-label={label}
        className={cn('min-w-0 rounded-full bg-card px-3.5 font-medium shadow-xs hover:border-primary/50 data-[size=default]:h-10 sm:px-4 sm:data-[size=default]:h-11', className)}
      >
        <span className="flex min-w-0 items-center gap-2">
          <Icon className="text-primary" />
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
  );
}

// FeaturedRow shows the featured products in one row: swiped on a phone,
// moved with the arrows by mouse. The cards are as wide as the grid's below,
// with a piece of the next one showing on phones.
function FeaturedRow({ products, productPath }) {
  const row = useRef(null);
  const [more, setMore] = useState({ left: false, right: false });
  useEffect(() => {
    const el = row.current;
    const update = () => setMore({ left: el.scrollLeft > 4, right: el.scrollLeft + el.clientWidth < el.scrollWidth - 4 });
    const ro = new ResizeObserver(update); // also runs once at the start
    ro.observe(el);
    el.addEventListener('scroll', update, { passive: true });
    return () => {
      ro.disconnect();
      el.removeEventListener('scroll', update);
    };
  }, [products]);
  const move = (dir) => row.current.scrollBy({ left: dir * row.current.clientWidth * 0.8, behavior: 'smooth' });
  const arrow =
    'absolute top-1/2 z-10 hidden size-11 -translate-y-1/2 items-center justify-center rounded-full border bg-card text-primary shadow-md hover:border-primary/50 hover:bg-teal-soft focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none sm:flex';
  return (
    <div className="relative">
      <ul
        ref={row}
        className="-mx-4 -my-3 flex snap-x scroll-px-4 gap-3 overflow-x-auto px-4 py-3 [scrollbar-width:none] sm:gap-5 [&::-webkit-scrollbar]:hidden"
      >
        {products.map((p) => (
          <li key={p.id} className="shrink-0 basis-[43%] snap-start sm:basis-[calc((100%-2.5rem)/3)] lg:basis-[calc((100%-3.75rem)/4)] xl:basis-[calc((100%-5rem)/5)]">
            <ProductCard product={p} to={productPath(p)} />
          </li>
        ))}
      </ul>
      {more.left && (
        <button type="button" aria-label="Previous featured products" onClick={() => move(-1)} className={cn(arrow, '-left-3')}>
          <ChevronLeft className="size-5" />
        </button>
      )}
      {more.right && (
        <button type="button" aria-label="More featured products" onClick={() => move(1)} className={cn(arrow, '-right-3')}>
          <ChevronRight className="size-5" />
        </button>
      )}
    </div>
  );
}

// ShopContact is where and when to visit, in the footer. On phones the
// address has its own line and the phone and hours share the next; wider
// screens have them all in a row with dividers.
function ShopContact({ shop }) {
  const items = [
    shop.address && (
      <a key="address" href={mapsHref(shop)} target="_blank" rel="noopener noreferrer" className="hover:text-primary">
        <MapPin /> <span className="line-clamp-2 sm:line-clamp-1">{shop.address}</span>
      </a>
    ),
    shop.phone && (
      <a key="phone" href={telHref(shop.phone)} className="hover:text-primary">
        <Phone /> {shop.phone}
      </a>
    ),
    shop.openingHours && (
      <span key="hours">
        <Clock /> {shop.openingHours}
      </span>
    ),
  ].filter(Boolean);
  if (!items.length) return null;
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-x-6 gap-y-3 font-medium text-foreground max-sm:[&>a:first-child[target]]:w-full sm:gap-x-0 sm:gap-y-2 [&>*]:flex [&>*]:min-w-0 [&>*]:items-center [&>*]:gap-2.5 sm:[&>*+*]:border-l sm:[&>*+*]:pl-5 sm:[&>*]:pr-5 [&_svg]:size-[18px] [&_svg]:shrink-0 [&_svg]:text-primary">
      {items}
    </div>
  );
}

function SkeletonGrid() {
  return (
    <div className={GRID} role="status" aria-label="Loading products">
      {Array.from({ length: 10 }, (_, i) => (
        <div key={i} className="overflow-hidden rounded-2xl border bg-card">
          <div className="aspect-[4/3] animate-pulse bg-muted" />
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

// FooterItem is one detail in the phone footer's card: an icon in a soft
// circle, the detail, and a small label under it.
function FooterItem({ icon: Icon, label, children, className, ...link }) {
  const Tag = link.href ? 'a' : 'div';
  return (
    <Tag {...link} className={cn('flex min-w-0 flex-1 items-center gap-2 px-2.5 py-2.5 min-[400px]:gap-2.5 min-[400px]:px-3', link.href && 'active:bg-teal-soft/50', className)}>
      <span className="flex size-8 shrink-0 items-center justify-center rounded-full bg-teal-soft text-primary">
        <Icon className="size-4" />
      </span>
      <span className="min-w-0 leading-tight">
        {children}
        <span className="mt-0.5 block text-[11px] text-muted-foreground">{label}</span>
      </span>
    </Tag>
  );
}

// PhoneFooter is the footer on phones: a compact card with the address on
// top and the phone and hours side by side, then the small print and a
// Staff sign-in button.
function PhoneFooter({ shop }) {
  const row = shop.phone || shop.openingHours;
  return (
    <div className="space-y-3 py-4 md:hidden">
      {(shop.address || row) && (
        <div className="divide-y overflow-hidden rounded-2xl border bg-card shadow-sm">
          {shop.address && (
            <FooterItem icon={MapPin} label="Get directions" href={mapsHref(shop)} target="_blank" rel="noopener noreferrer">
              <span className="line-clamp-2 text-[13px] font-semibold break-words text-foreground">{shop.address}</span>
            </FooterItem>
          )}
          {row && (
            <div className="flex divide-x max-[359px]:flex-col max-[359px]:divide-x-0 max-[359px]:divide-y">
              {shop.phone && (
                <FooterItem icon={Phone} label="Call us" href={telHref(shop.phone)}>
                  <span className="block text-sm font-bold whitespace-nowrap text-primary tabular-nums">{shop.phone}</span>
                </FooterItem>
              )}
              {shop.openingHours && (
                <FooterItem icon={Clock} label="Opening hours">
                  <span className="block text-[13px] font-semibold break-words text-foreground">{shop.openingHours}</span>
                </FooterItem>
              )}
            </div>
          )}
        </div>
      )}
      <div className="flex items-center justify-between gap-4 px-1 text-xs">
        <p className="min-w-0 truncate">
          © {new Date().getFullYear()} {shop.name}
        </p>
        <p className="shrink-0">
          Powered by <span className="font-semibold text-primary">MintoBill</span>
        </p>
      </div>
      <Link
        to="/login"
        rel="nofollow"
        className="flex h-10 items-center justify-center gap-2 rounded-full bg-teal-soft text-sm font-semibold text-primary active:bg-teal-soft/70"
      >
        <LogIn className="size-4" /> Staff sign-in
      </Link>
    </div>
  );
}

// visitLink takes the customer to the shop: directions when it has an
// address, a call when it only has a phone.
function visitLink(shop) {
  if (shop.address) return { href: mapsHref(shop), target: '_blank', rel: 'noopener noreferrer' };
  if (shop.phone) return { href: telHref(shop.phone) };
  return null;
}

// EmptyShop is the page of a shop with no products online yet.
function EmptyShop({ shop }) {
  const visit = visitLink(shop);
  return (
    <div className="mx-auto flex max-w-xl flex-col items-center px-2 text-center">
      <EmptyBag className="w-56 sm:w-72" />
      <h2 className="mt-4 text-2xl leading-tight font-extrabold tracking-tight text-navy min-[400px]:text-[1.75rem] sm:text-4xl">No products here yet</h2>
      <p className="mt-3 text-base text-muted-foreground sm:text-lg">Please visit the shop to see what is available.</p>
      {visit && (
        <a
          {...visit}
          className="group mt-8 inline-flex h-13 items-center gap-3 rounded-full bg-linear-to-r from-teal to-primary px-8 text-base font-bold text-white shadow-lg shadow-primary/30 transition-[box-shadow,transform] hover:-translate-y-0.5 hover:shadow-xl hover:shadow-primary/35 focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none motion-reduce:transform-none"
        >
          <ShoppingBag className="size-5" /> Visit shop
          <ChevronRight className="size-5 transition-transform group-hover:translate-x-0.5 motion-reduce:transform-none" />
        </a>
      )}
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
  const list = useProducts(api, { query, categoryId, sort });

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
  const shell = 'flex h-dvh flex-col overflow-x-hidden overflow-y-auto bg-card text-foreground';

  if (failed || (shop && !open)) {
    return (
      <div className={cn(shell, 'justify-center')}>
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
  // Several stores: on a phone the picker sits beside the name and the search
  // gets its own row. One store: everything fits in one row.
  const manyStores = stores.length > 1 && stores.some((s) => s.slug === shop.slug);
  // Nothing listed at all: the page is just the picture, without filters.
  const empty = !filtered && !featured.length && !list.items.length && !list.loading && !list.failed;

  const showFeatured = featured.length > 0 && !filtered;
  const category = categories.find((c) => c.id === categoryId);
  const title = showFeatured ? 'Featured' : query ? 'Search results' : category?.name || 'All products';
  const count = `${list.total} ${list.total === 1 ? 'product' : 'products'}`;

  return (
    <div className={shell}>
      <header className="sticky top-0 z-30 shrink-0 border-b-2 border-teal/40 bg-card/95 backdrop-blur supports-[backdrop-filter]:bg-card/85">
        <div className={cn(WIDTH, 'flex items-center gap-3 py-2.5 sm:gap-6 sm:py-3.5', manyStores && 'max-sm:flex-wrap max-sm:justify-between max-sm:gap-y-2.5')}>
          <div className={cn('flex max-w-[52%] min-w-0 shrink-0 items-center gap-2.5 sm:max-w-[40%] sm:gap-3', manyStores && 'max-sm:max-w-none max-sm:flex-1')}>
            <ShopLogo shop={shop} className="size-9 text-base sm:size-12 sm:text-xl" />
            <h1 className="truncate text-base leading-tight font-bold text-navy sm:text-2xl">{shop.name}</h1>
          </div>
          <div className={cn('relative min-w-28 flex-1 sm:mx-auto sm:max-w-2xl', manyStores && 'max-sm:order-last max-sm:basis-full')}>
            <Search className="pointer-events-none absolute top-1/2 left-3.5 size-4 -translate-y-1/2 text-primary sm:left-4 sm:size-[18px]" />
            <input
              type="search"
              aria-label="Search products"
              placeholder=" "
              maxLength={100}
              value={text}
              onChange={(e) => setText(e.target.value)}
              className="peer h-10 w-full rounded-full border border-[#e3e9ea] bg-[#f1f5f5] pr-10 pl-9.5 text-sm sm:h-11 sm:pr-11 sm:pl-11 sm:text-[15px] placeholder:text-muted-foreground focus-visible:border-primary focus-visible:bg-card focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none [&::-webkit-search-cancel-button]:hidden"
            />
            <span
              aria-hidden="true"
              className="pointer-events-none absolute top-1/2 right-3 left-9.5 -translate-y-1/2 truncate text-sm text-muted-foreground peer-[:not(:placeholder-shown)]:hidden sm:left-11 sm:text-[15px]"
            >
              Search<span className={cn(!manyStores && 'max-[399px]:hidden')}> products</span>…
            </span>
            {text && (
              <button
                type="button"
                aria-label="Clear search"
                onClick={() => setText('')}
                className="absolute top-0 right-0 flex size-10 items-center justify-center rounded-full sm:size-11 text-muted-foreground hover:text-foreground"
              >
                <X className="size-4" />
              </button>
            )}
          </div>
          <div className="flex shrink-0 items-center justify-end gap-3 max-md:contents">
            {shop.phone && (
              <a
                href={telHref(shop.phone)}
                className={cn('hidden items-center gap-2.5 rounded-full py-1 pr-4 pl-1 transition-colors hover:bg-teal-soft/70', manyStores ? 'lg:flex' : 'md:flex')}
              >
                <span className="flex size-10 items-center justify-center rounded-full bg-teal-soft text-primary">
                  <Phone className="size-[18px]" />
                </span>
                <span className="leading-tight">
                  <span className="block text-xs text-muted-foreground">Call us</span>
                  <span className="font-semibold whitespace-nowrap text-navy tabular-nums">{shop.phone}</span>
                </span>
              </a>
            )}
            {manyStores && <StoreSwitcher stores={stores} shop={shop} homeSlug={homeSlug} />}
          </div>
        </div>
      </header>

      <div className="relative isolate flex shrink-0 grow flex-col overflow-hidden">
        <Waves />
        <main className={cn(WIDTH, 'flex-1 space-y-5 py-5 sm:space-y-7 sm:py-8', empty && 'flex flex-col justify-center py-12 sm:py-16')}>
        {/* The category filter stays in this line, whatever is chosen. */}
        {!empty && (
          <div className="flex min-h-10 items-center justify-between gap-3">
            <h2 className="flex min-w-0 items-center gap-2 text-xl leading-tight font-bold sm:text-2xl">
              {showFeatured && <Star aria-hidden="true" className="size-5 shrink-0 fill-current text-primary sm:size-6" />}
              <span className="line-clamp-2">{title}</span>
            </h2>
            {categories.length > 1 && (
              <FilterSelect
                label="Category"
                icon={LayoutGrid}
                value={categoryId === null ? ALL : String(categoryId)}
                onChange={(v) => setCategoryId(v === ALL ? null : Number(v))}
                options={[{ value: ALL, label: 'All categories' }, ...categories.map((c) => ({ value: String(c.id), label: c.name }))]}
                className="w-44 shrink-0 sm:w-60"
              />
            )}
          </div>
        )}
        {showFeatured && <FeaturedRow products={featured} productPath={productPath} />}

        <section aria-label="Products" className="space-y-4 sm:space-y-6">
          {!empty && (
            <div className="flex items-center justify-between gap-3">
              {showFeatured ? (
                <h2 className="shrink-0 text-xl leading-tight font-bold sm:text-2xl">All products</h2>
              ) : (
                <p aria-hidden="true" className="shrink-0 text-sm text-muted-foreground">
                  {list.loading || list.failed ? '' : count}
                </p>
              )}
              <FilterSelect label="Sort by" icon={ArrowUpDown} value={sort} onChange={setSort} options={SORTS} className="w-44 sm:w-60" />
            </div>
          )}
          {/* Not shown; tells screen readers what a search or filter found. */}
          <p className="sr-only" aria-live="polite">
            {list.loading || list.failed ? '' : count}
          </p>

          {list.failed && !list.loading ? (
            <Message icon={PackageSearch} title="The products did not load" action={<Button onClick={list.retry}>Try again</Button>}>
              Check your connection and try again.
            </Message>
          ) : list.items.length > 0 ? (
            <>
              <div className={cn(GRID, 'transition-opacity', list.loading && 'opacity-50')} aria-busy={list.loading}>
                {list.items.map((p, i) => (
                  <ProductCard key={p.id} product={p} to={productPath(p)} first={i < FIRST_ROW} />
                ))}
              </div>
              {list.page < list.pages && !list.loading && (
                <div className="mt-8 flex flex-col items-center gap-3">
                  <p className="text-sm text-muted-foreground">
                    Showing {list.items.length} of {list.total} products
                  </p>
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
            <EmptyShop shop={shop} />
          )}
        </section>
        </main>
      </div>

      <footer className="shrink-0 border-t bg-card text-sm text-muted-foreground max-md:bg-[#f6f9f9]">
        <div className={WIDTH}>
          <PhoneFooter shop={shop} />
        </div>
        <div
          className={cn(
            WIDTH,
            'grid grid-cols-[1fr_auto] items-center gap-x-4 gap-y-4 py-5 max-md:hidden [grid-template-areas:"contact_contact""copy_staff""powered_powered"]',
            'xl:grid-cols-[1fr_auto_1fr_auto] xl:gap-x-6 xl:[grid-template-areas:"contact_copy_powered_staff"]'
          )}
        >
          <div className="[grid-area:contact] max-xl:border-b max-xl:pb-4 empty:hidden">
            <ShopContact shop={shop} />
          </div>
          <p className="[grid-area:copy]">
            © {new Date().getFullYear()} {shop.name}
          </p>
          <p className="[grid-area:powered] text-center text-xs max-xl:pt-1 xl:justify-self-end xl:text-sm">
            Powered by <span className="font-semibold text-primary">MintoBill</span>
          </p>
          <Link
            to="/login"
            rel="nofollow"
            className="inline-flex items-center gap-2 justify-self-end [grid-area:staff] hover:text-primary xl:border-l xl:pl-6"
          >
            <LogIn className="size-4 text-primary" /> Staff sign-in
          </Link>
        </div>
      </footer>

      <ProductDialog product={product} shop={{ ...shop, name: placeName(shop, stores) }} onClose={closeProduct} />
    </div>
  );
}
