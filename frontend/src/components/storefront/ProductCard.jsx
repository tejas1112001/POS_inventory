import { ChevronLeft, ChevronRight } from 'lucide-react';
import { Link } from 'react-router-dom';
import { useSlides } from '@/hooks/useSlides';
import { picturesOf } from '@/lib/productImages';
import { thumb } from '@/lib/thumb';
import { cn } from '@/lib/utils';
import ProductImage from './ProductImage';
import StockBadge from './StockBadge';

const arrow =
  'pointer-events-auto absolute top-1/2 flex size-9 -translate-y-1/2 items-center justify-center rounded-full border bg-card/90 text-navy shadow-xs hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none @[14rem]:size-8';

// ProductCard is one product in the storefront's grid: picture, category,
// name and stock. There are no prices on the storefront. The card is a real
// link, so it works with the keyboard and opens in a new tab. The stock
// sits at the bottom, so it lines up across a row.
// With several pictures, the arrows or the small pictures on the right change
// the large one; a card too narrow for those (phones) has dots and is swiped.
// inRow: the card is in a row that itself scrolls sideways, so no swiping.
export default function ProductCard({ product, to, first, inRow = false }) {
  const pictures = picturesOf(product);
  const several = pictures.length > 1;
  const { index, show, load, swipe, swiped } = useSlides(pictures.length);
  const look = cn('transition-transform duration-300 group-hover:scale-[1.03] motion-reduce:transform-none', !product.inStock && 'opacity-60 grayscale');
  return (
    <div className={cn('group @container relative h-full min-w-0', several && !inRow && 'touch-pan-y')} {...(several && !inRow ? swipe : {})}>
      <Link
        to={to}
        state={{ fromList: true }}
        onClick={(e) => swiped() && e.preventDefault()}
        className="flex h-full min-w-0 flex-col overflow-hidden rounded-2xl border bg-card shadow-xs transition-[box-shadow,border-color] group-hover:border-primary/40 group-hover:shadow-lg focus-visible:border-primary focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none"
      >
        <div className={cn('aspect-[4/3] shrink-0 overflow-hidden border-b', several && 'bg-white @[14rem]:pr-12')}>
          {several ? (
            <div className="size-full overflow-hidden">
              <div className="flex size-full transition-transform duration-300 motion-reduce:transition-none" style={{ transform: `translateX(-${index * 100}%)` }}>
                {pictures.map((src, i) => (
                  <div key={src} aria-hidden={i !== index} className="size-full shrink-0 overflow-hidden">
                    {load(i) && <ProductImage product={{ ...product, image: src }} first={first && i === 0} className={look} />}
                  </div>
                ))}
              </div>
            </div>
          ) : (
            <ProductImage product={product} first={first} className={look} />
          )}
        </div>
        <div className="flex flex-1 flex-col p-3 sm:p-4">
          {product.category && <p className="mb-1 truncate text-xs text-muted-foreground">{product.category}</p>}
          <h3 className="line-clamp-2 text-sm leading-snug font-semibold break-words group-hover:text-primary sm:text-base sm:leading-snug">{product.name}</h3>
          <div className="mt-auto pt-3">
            <StockBadge inStock={product.inStock} />
          </div>
        </div>
      </Link>
      {/* Beside the link, not in it: these never open the product. */}
      {several && (
        <div className="pointer-events-none absolute inset-x-0 top-0 aspect-[4/3]">
          <button type="button" className={cn(arrow, 'left-1')} onClick={() => show(index - 1)} aria-label={`Previous picture of ${product.name}`}>
            <ChevronLeft className="size-4" aria-hidden="true" />
          </button>
          <button type="button" className={cn(arrow, 'right-1 @[14rem]:right-12')} onClick={() => show(index + 1)} aria-label={`Next picture of ${product.name}`}>
            <ChevronRight className="size-4" aria-hidden="true" />
          </button>
          <div role="group" aria-label={`Pictures of ${product.name}`} className="absolute inset-y-2 right-2 hidden w-9 flex-col justify-center gap-1 @[14rem]:flex">
            {pictures.map((src, i) => (
              <button
                key={src}
                type="button"
                onClick={() => show(i)}
                aria-label={`Show picture ${i + 1} of ${product.name}`}
                aria-current={i === index || undefined}
                className={cn(
                  'pointer-events-auto max-h-9 min-h-0 flex-1 overflow-hidden rounded-md border bg-white p-0.5 focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none',
                  i === index ? 'border-primary ring-1 ring-primary' : 'opacity-70 hover:opacity-100'
                )}
              >
                <img src={thumb(src, 160)} alt="" loading="lazy" decoding="async" className="size-full object-contain" />
              </button>
            ))}
          </div>
          <span aria-hidden="true" className="absolute bottom-2 left-1/2 flex -translate-x-1/2 gap-1 rounded-full bg-card/85 px-1.5 py-1 @[14rem]:hidden">
            {pictures.map((src, i) => (
              <span key={src} className={cn('size-1.5 rounded-full', i === index ? 'bg-primary' : 'bg-muted-foreground/40')} />
            ))}
          </span>
        </div>
      )}
    </div>
  );
}
