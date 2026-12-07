import { useState } from 'react';
import { MapPin, Phone, Store, X } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Dialog, DialogClose, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { formatCurrency } from '@/lib/format';
import { optionLabel, optionText, percentOff, variantPrice, wasPrice } from '@/lib/storefront';
import { choose, dimensionsOf, firstSelection, valueState, variantFor } from '@/lib/variantPicker';
import { cn } from '@/lib/utils';
import ProductImage from './ProductImage';
import StockBadge from './StockBadge';
import { mapsHref, telHref } from './links';

const inStock = (v) => !!v.inStock;

function OptionButton({ selected, unavailable, onClick, children }) {
  return (
    <button
      type="button"
      aria-pressed={selected}
      onClick={onClick}
      className={cn(
        'min-h-11 min-w-12 rounded-lg border px-3.5 text-sm font-medium transition-colors focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none',
        selected ? 'border-primary bg-accent text-accent-foreground ring-1 ring-primary' : 'bg-card hover:border-primary/50',
        unavailable && 'text-muted-foreground line-through'
      )}
    >
      {children}
      {unavailable && <span className="sr-only"> (not available)</span>}
    </button>
  );
}

// Details is the dialog's content; it is remounted for each product.
function Details({ product }) {
  const variants = product.variants || [];
  // The option helpers are shared with the checkout, which names the
  // variants ProductVariants.
  const pick = { ProductVariants: variants };
  const dims = dimensionsOf(pick);
  const [selection, setSelection] = useState(() => (dims ? firstSelection(pick, dims, inStock) : {}));
  const [variantId, setVariantId] = useState(() => (variants.find(inStock) || variants[0])?.id);

  const variant = (dims ? variantFor(pick, dims, selection) : variants.find((v) => v.id === variantId)) || variants[0];
  const price = variantPrice(product, variant);
  const was = wasPrice(product, variant);
  const off = percentOff(was, price);
  const mrp = variant ? variant.mrp : product.mrp;
  const tax = Number(product.tax) || 0;
  const facts = [
    ['Category', product.category],
    ['Brand', product.brand],
    ['Unit', product.unit],
    ['Warranty', product.warranties],
  ].filter(([, value]) => value);

  return (
    <div className="grid md:min-h-[28rem] md:grid-cols-2">
      <div className="relative aspect-[16/10] overflow-hidden md:aspect-auto">
        <ProductImage product={product} large className="absolute inset-0" />
      </div>

      <div className="flex min-w-0 flex-col gap-5 p-5 sm:p-6 md:p-8">
        <div className="md:pr-10">
          <StockBadge inStock={variant ? inStock(variant) : product.inStock} />
          <DialogTitle className="mt-3 text-xl leading-snug break-words sm:text-2xl sm:leading-snug">{product.name}</DialogTitle>
        </div>

        <div aria-live="polite" className="tabular-nums">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span className="text-3xl leading-none font-extrabold text-navy">{formatCurrency(price)}</span>
            {was && (
              <span className="text-sm text-muted-foreground">
                <span className="sr-only">Was </span>
                <span className="line-through">{formatCurrency(was)}</span>
              </span>
            )}
            {off > 0 && <span className="rounded-md bg-success-bg px-2 py-1 text-xs leading-none font-bold text-success-fg">{off}% off</span>}
          </div>
          {product.taxType === 'Exclusive' && tax > 0 && <p className="mt-2 text-xs text-muted-foreground">+ {tax}% tax</p>}
          {mrp != null && <p className="mt-2 text-xs text-muted-foreground">MRP {formatCurrency(mrp)} (incl. of all taxes)</p>}
        </div>

        {dims?.map((d) => (
          <fieldset key={d.key}>
            <legend className="mb-2 text-sm font-semibold text-navy">{optionLabel(d.label)}</legend>
            <div className="flex flex-wrap gap-2">
              {d.values.map((value) => (
                <OptionButton
                  key={value}
                  selected={selection[d.key] === value}
                  unavailable={valueState(pick, dims, selection, d.key, value, inStock) !== 'ok'}
                  onClick={() => setSelection(choose(pick, dims, selection, d.key, value, inStock))}
                >
                  {value}
                </OptionButton>
              ))}
            </div>
          </fieldset>
        ))}
        {!dims && variants.length > 1 && (
          <fieldset>
            <legend className="mb-2 text-sm font-semibold text-navy">Options</legend>
            <div className="flex flex-wrap gap-2">
              {variants.map((v) => (
                <OptionButton key={v.id} selected={v.id === variant?.id} unavailable={!inStock(v)} onClick={() => setVariantId(v.id)}>
                  {optionText(v)}
                </OptionButton>
              ))}
            </div>
          </fieldset>
        )}

        {product.description && <p className="text-sm leading-relaxed break-words whitespace-pre-line">{product.description}</p>}

        {facts.length > 0 && (
          <dl className="divide-y border-y text-sm">
            {facts.map(([label, value]) => (
              <div key={label} className="flex justify-between gap-4 py-2.5">
                <dt className="text-muted-foreground">{label}</dt>
                <dd className="min-w-0 text-right font-medium break-words">{value}</dd>
              </div>
            ))}
          </dl>
        )}
      </div>
    </div>
  );
}

// Actions stay at the bottom of the dialog while the details scroll.
function Actions({ shop }) {
  return (
    <div className="flex shrink-0 flex-col gap-3 border-t bg-card px-5 pt-4 pb-[max(1rem,env(safe-area-inset-bottom))] sm:flex-row sm:items-center sm:justify-between sm:px-6 md:px-8">
      <div className="flex min-w-0 items-center gap-3">
        <Store className="size-5 shrink-0 text-primary" />
        <div className="min-w-0 text-sm">
          <p className="truncate font-semibold text-navy">Buy it at {shop.name}</p>
          <p className="line-clamp-2 text-muted-foreground">{shop.address || 'Visit the shop to buy this product.'}</p>
        </div>
      </div>
      <div className="flex shrink-0 gap-2 *:flex-1 sm:*:flex-none">
        {shop.address && (
          <Button asChild size="lg" variant="outline">
            <a href={mapsHref(shop)} target="_blank" rel="noopener noreferrer">
              <MapPin /> Directions
            </a>
          </Button>
        )}
        {shop.phone && (
          <Button asChild size="lg">
            <a href={telHref(shop.phone)}>
              <Phone /> Call the shop
            </a>
          </Button>
        )}
        {!shop.address && !shop.phone && (
          <DialogClose asChild>
            <Button size="lg">Continue browsing</Button>
          </DialogClose>
        )}
      </div>
    </div>
  );
}

// ProductDialog shows one product; product null closes it. On phones it
// slides up from the bottom. The close button and the actions stay in
// place while the details between them scroll.
export default function ProductDialog({ product, shop, onClose }) {
  return (
    <Dialog open={!!product} onOpenChange={(open) => !open && onClose()}>
      {product && (
        <DialogContent sheet showCloseButton={false} aria-describedby={undefined} className="flex flex-col gap-0 overflow-hidden p-0 md:max-w-4xl">
          <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain">
            <Details key={product.id} product={product} />
          </div>
          <Actions shop={shop} />
          <DialogClose className="absolute top-3 right-3 z-10 flex size-11 items-center justify-center rounded-full border bg-card text-navy shadow-sm hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none">
            <X className="size-5" />
            <span className="sr-only">Close</span>
          </DialogClose>
        </DialogContent>
      )}
    </Dialog>
  );
}
