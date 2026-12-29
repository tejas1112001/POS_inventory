// Shared pieces of the checkout screens (old POS and the new checkout):
// stock helpers, product tiles, category pills and the "Choose option" sheet.
import { useId, useMemo, useState } from 'react';
import { ChevronLeft, ChevronRight, Lock, Plus, Star } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { AuthImage } from '@/components/shared/auth-image';
import { ProductImage } from '@/components/shared/product-image';
import { useSlides } from '@/hooks/useSlides';
import { formatCurrency } from '@/lib/format';
import { picturesOf } from '@/lib/productImages';
import { thumb } from '@/lib/thumb';
import { cn } from '@/lib/utils';
import { choose, dimensionsOf, firstSelection, valueLabel, valueState, variantFor } from '@/lib/variantPicker';
import { productStock, variantLabel, variantStock, variantsOf } from './stock';

const LOW = 5; // "3 left" from this number down

export function StockBadge({ qty }) {
  if (qty <= 0) return <span className="rounded-md bg-danger-bg px-1.5 py-0.5 text-[11px] font-semibold text-danger-fg">Out of stock</span>;
  if (qty <= LOW) return <span className="rounded-md bg-warning-bg px-1.5 py-0.5 text-[11px] font-semibold text-warning-fg">{qty} left</span>;
  return null;
}

export function CategoryPill({ active, onClick, children }) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={active}
      className={cn(
        'inline-flex min-h-9 shrink-0 items-center gap-1 rounded-full px-4 text-sm font-semibold transition-colors duration-150',
        active ? 'bg-primary bg-primary-gradient text-primary-foreground shadow-xs' : 'bg-card text-foreground ring-1 ring-border hover:bg-accent hover:text-accent-foreground'
      )}
    >
      {children}
    </button>
  );
}

// Picture is one photo in a tile: the whole photo is shown; a blurred copy
// of it fills the space at its sides.
function Picture({ name, src }) {
  return (
    <>
      {src && <AuthImage src={thumb(src, 480)} alt="" aria-hidden="true" className="absolute inset-0 -z-10 size-full scale-125 object-cover opacity-90 blur-xl" />}
      <ProductImage name={name} src={src} className={cn('!h-full !w-full text-lg', src && 'bg-transparent')} rounded="rounded-none" size={0} />
    </>
  );
}

const slideArrow =
  'pointer-events-auto absolute top-1/2 flex size-9 -translate-y-1/2 items-center justify-center rounded-full bg-card/90 text-foreground shadow-xs hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring sm:size-8';

// TileGrid fits as many roomy cards as the space beside the cart allows, and
// never fewer than two in a row.
export function TileGrid({ children }) {
  return <div className="grid grid-cols-[repeat(auto-fill,minmax(min(40%,max(11rem,17%)),1fr))] gap-3 sm:gap-4">{children}</div>;
}

// ProductTile: picture (a slider when there are several), name (two lines), category, price, stock badge and
// "N options". Optional: a favourite star and the count already in the cart.
// sameName: another product has the same name, so the SKU is shown too.
export function ProductTile({ product, lockedByOther: locked, onPick, inCart = 0, favourite, onToggleFavourite, sameName = false }) {
  const variants = variantsOf(product);
  const stock = productStock(product);
  const out = stock <= 0;
  const disabled = locked || out;
  const pictures = picturesOf(product);
  const several = pictures.length > 1;
  const { index, show, load, swipe, swiped } = useSlides(pictures.length);
  return (
    // A swipe may start on an arrow, so the whole tile listens.
    <div className={cn('@container relative', several && 'touch-pan-y')} {...(several ? swipe : {})}>
      <button
        type="button"
        onClick={() => !swiped() && !disabled && onPick(product)}
        disabled={disabled}
        className="group flex h-full w-full flex-col overflow-hidden rounded-2xl border bg-card text-left shadow-xs transition-[border-color,box-shadow] duration-150 hover:border-primary/50 hover:shadow-sm focus-visible:outline-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-55"
      >
        {/* One picture shape for every card, so rows line up. */}
        <div className="relative isolate aspect-square w-full @[11rem]:aspect-[5/4] shrink-0 overflow-hidden border-b bg-white">
          {several ? (
            <div className="flex size-full transition-transform duration-200 motion-reduce:transition-none" style={{ transform: `translateX(-${index * 100}%)` }}>
              {pictures.map((src, i) => (
                <div key={src} aria-hidden={i !== index} className="relative isolate size-full shrink-0 overflow-hidden">
                  {load(i) && <Picture name={product.name} src={src} />}
                </div>
              ))}
            </div>
          ) : (
            <Picture name={product.name} src={product.image} />
          )}
          {variants.length > 1 && (
            <span className="absolute top-1.5 left-1.5 rounded-md bg-card px-1.5 py-0.5 text-[11px] font-semibold text-foreground shadow-xs">
              {variants.length} options
            </span>
          )}
          {inCart > 0 && (
            <span className="absolute right-1.5 bottom-1.5 rounded-full bg-primary bg-primary-gradient px-2 py-0.5 text-[11px] font-semibold text-primary-foreground tabular-nums shadow-xs">
              {inCart} in cart
            </span>
          )}
          {locked && (
            <span className="absolute inset-0 flex items-center justify-center bg-card/75">
              <span className="inline-flex items-center gap-1 rounded bg-[#123b45] px-2 py-1 text-xs font-medium text-white">
                <Lock className="size-3" aria-hidden="true" /> In use
              </span>
            </span>
          )}
        </div>
        <div className="flex flex-1 flex-col gap-1 p-3 @[11rem]:p-3.5 @[13rem]:p-4">
          <p className="line-clamp-2 text-sm leading-snug font-semibold break-words text-navy @[11rem]:text-[15px]">{product.name}</p>
          {(product.category || (sameName && variants[0]?.sku)) && (
            <p className="truncate text-xs text-muted-foreground">{[product.category, sameName && variants[0]?.sku].filter(Boolean).join(' · ')}</p>
          )}
          <div className="mt-auto flex items-end justify-between gap-2 pt-2">
            <span className="min-w-0">
              <span className="block text-[15px] font-bold tabular-nums text-foreground @[11rem]:text-base @[13rem]:text-lg">{formatCurrency(product.price)}</span>
              <span className="mt-0.5 flex h-5 items-center">
                {stock > LOW ? <span className="text-xs font-semibold text-success">In stock</span> : <StockBadge qty={stock} />}
              </span>
            </span>
            {!disabled && (
              <span className="flex size-7 shrink-0 items-center justify-center rounded-lg bg-primary @[11rem]:size-9 bg-primary-gradient text-primary-foreground shadow-xs transition-transform duration-150 group-hover:scale-105" aria-hidden="true">
                <Plus className="size-4 @[11rem]:size-5" strokeWidth={2.4} />
              </span>
            )}
          </div>
        </div>
      </button>
      {/* Beside the tile's button, not in it: these never add to the cart. */}
      {several && !locked && (
        <div className="pointer-events-none absolute inset-x-0 top-0 aspect-square @[11rem]:aspect-[5/4]">
          <button type="button" className={cn(slideArrow, 'left-1')} onClick={() => show(index - 1)} aria-label={`Previous picture of ${product.name}`}>
            <ChevronLeft className="size-4" aria-hidden="true" />
          </button>
          <button type="button" className={cn(slideArrow, 'right-1')} onClick={() => show(index + 1)} aria-label={`Next picture of ${product.name}`}>
            <ChevronRight className="size-4" aria-hidden="true" />
          </button>
          <span className="absolute bottom-2 left-2 flex gap-1 rounded-full bg-card/85 px-1.5 py-1" aria-hidden="true">
            {pictures.map((src, i) => (
              <span key={src} className={cn('size-1.5 rounded-full', i === index ? 'bg-primary' : 'bg-muted-foreground/40')} />
            ))}
          </span>
        </div>
      )}
      {onToggleFavourite && (
        <button
          type="button"
          onClick={() => onToggleFavourite(product.id)}
          aria-pressed={!!favourite}
          aria-label={favourite ? `Remove ${product.name} from favourites` : `Add ${product.name} to favourites`}
          className="absolute top-1 right-1 flex size-9 items-center justify-center rounded-full bg-card/95 text-muted-foreground shadow-xs hover:text-amber-500 sm:size-8"
        >
          <Star className={cn('size-4', favourite && 'fill-amber-400 text-amber-500')} aria-hidden="true" />
        </button>
      )}
    </div>
  );
}

// VariantSheet: "Choose option" for a product with several variants: one
// dropdown per dimension (Size, Colour), or one dropdown of every option
// when the variants have no dimensions (lib/variantPicker). The chosen
// option's price, SKU, stock and count in the cart show below; Add (or
// Enter) puts one in the cart.
export function VariantSheet({ product, lines, onPick, onClose }) {
  return (
    <Dialog open={!!product} onOpenChange={(o) => !o && onClose()}>
      {product && (
        <DialogContent sheet className="sm:max-w-md">
          <VariantChooser key={product.id} product={product} lines={lines} onPick={onPick} onClose={onClose} />
        </DialogContent>
      )}
    </Dialog>
  );
}

const selectCls =
  'h-12 w-full rounded-lg border border-input bg-card px-3 text-base outline-none focus-visible:border-primary focus-visible:ring-[3px] focus-visible:ring-ring/25 sm:h-10 sm:text-sm';

function VariantChooser({ product, lines, onPick, onClose }) {
  const uid = useId();
  const variants = variantsOf(product);
  const inCartOf = (v) => lines.find((l) => l.variantId === v.id)?.quantity || 0;
  const canAdd = (v) => variantStock(v) > 0 && inCartOf(v) < variantStock(v);
  const dims = useMemo(() => dimensionsOf(product), [product]);
  const [selection, setSelection] = useState(() => (dims ? firstSelection(product, dims, canAdd) : {}));
  const [single, setSingle] = useState(() => String((variants.find(canAdd) || variants[0])?.id ?? ''));
  const chosen = dims ? variantFor(product, dims, selection) : variants.find((v) => String(v.id) === single) || null;
  const stock = chosen ? variantStock(chosen) : 0;
  const inCart = chosen ? inCartOf(chosen) : 0;
  const addable = !!chosen && canAdd(chosen);

  const add = (e) => {
    e?.preventDefault();
    e?.stopPropagation(); // the sheet is a portal: keep a submit inside it
    if (!addable) return;
    onPick(product, chosen);
    onClose();
  };
  // Enter on a dropdown adds the chosen option (selects do not submit).
  const enterAdds = (e) => {
    if (e.key === 'Enter') add(e);
  };

  return (
    <form onSubmit={add} className="grid gap-4">
      <DialogHeader>
        <DialogTitle>Choose option</DialogTitle>
        <DialogDescription>{product.name}</DialogDescription>
      </DialogHeader>
      {dims ? (
        <div className={cn('grid gap-3', dims.length > 1 && 'sm:grid-cols-2')}>
          {dims.map((d, i) => (
            <div key={d.key} className="grid gap-1.5">
              <label htmlFor={`${uid}-${d.key}`} className="text-sm font-medium">
                {d.label}
              </label>
              <select
                id={`${uid}-${d.key}`}
                className={selectCls}
                value={selection[d.key] ?? ''}
                autoFocus={i === 0}
                onKeyDown={enterAdds}
                onChange={(e) => setSelection((cur) => choose(product, dims, cur, d.key, e.target.value, canAdd))}
              >
                {d.values.map((x) => {
                  const state = valueState(product, dims, selection, d.key, x, canAdd);
                  return (
                    <option key={x} value={x}>
                      {valueLabel(d, x)}
                      {state === 'full' ? ' (out of stock)' : state === 'other' ? ' (other options)' : ''}
                    </option>
                  );
                })}
              </select>
            </div>
          ))}
        </div>
      ) : (
        <div className="grid gap-1.5">
          <label htmlFor={`${uid}-option`} className="text-sm font-medium">
            Option
          </label>
          <select id={`${uid}-option`} className={selectCls} value={single} autoFocus onKeyDown={enterAdds} onChange={(e) => setSingle(e.target.value)}>
            {variants.map((v) => (
              <option key={v.id} value={v.id} disabled={!canAdd(v)}>
                {variantLabel(v)} · {formatCurrency(v.price)} · {variantStock(v) > 0 ? `${variantStock(v)} in stock` : 'out of stock'}
                {inCartOf(v) ? ` · ${inCartOf(v)} in cart` : ''}
              </option>
            ))}
          </select>
        </div>
      )}

      <div className="flex items-center justify-between gap-3 rounded-xl border bg-muted/40 px-3 py-2.5" aria-live="polite">
        {chosen ? (
          <>
            <span className="min-w-0">
              <span className="block truncate font-medium">{variantLabel(chosen)}</span>
              <span className="block truncate text-xs text-muted-foreground">
                {chosen.sku}
                {inCart ? ` · ${inCart} in cart` : ''}
              </span>
            </span>
            <span className="flex shrink-0 flex-col items-end gap-1">
              <span className="font-semibold tabular-nums">{formatCurrency(chosen.price)}</span>
              {stock <= 0 ? (
                <StockBadge qty={0} />
              ) : inCart >= stock ? (
                <span className="text-xs text-warning-fg">All {stock} in the cart</span>
              ) : (
                <span className="text-xs text-muted-foreground tabular-nums">{stock} in stock</span>
              )}
            </span>
          </>
        ) : (
          <span className="text-sm text-muted-foreground">This combination is not sold. Choose another.</span>
        )}
      </div>

      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" className="h-11" onClick={onClose}>
          Cancel
        </Button>
        <Button type="submit" className="h-11" disabled={!addable}>
          <Plus className="size-4" aria-hidden="true" /> Add to cart
        </Button>
      </div>
      {variants.length > 0 && !variants.some(canAdd) && <p className="text-sm text-danger-fg">Every option of this product is out of stock here.</p>}
    </form>
  );
}
