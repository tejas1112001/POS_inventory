import { ChevronLeft, ChevronRight } from 'lucide-react';
import { useSlides } from '@/hooks/useSlides';
import { picturesOf } from '@/lib/productImages';
import { thumb } from '@/lib/thumb';
import { cn } from '@/lib/utils';
import ProductImage from './ProductImage';

const arrow =
  'absolute top-1/2 flex size-11 -translate-y-1/2 items-center justify-center rounded-full border bg-card/90 text-navy shadow-sm hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none';

// ProductGallery is the picture side of the product popup: one picture (or
// the placeholder) fills it; with several, swipe, the arrows, the arrow keys
// or the small pictures on the right change it. The main picture comes first.
export default function ProductGallery({ product }) {
  const pictures = picturesOf(product);
  const { index, show, load, swipe } = useSlides(pictures.length);

  if (pictures.length < 2) {
    return (
      <div className="relative aspect-[16/10] overflow-hidden md:aspect-auto">
        <ProductImage product={product} large className="absolute inset-0" />
      </div>
    );
  }
  return (
    <div
      role="group"
      aria-roledescription="carousel"
      aria-label={`Pictures of ${product.name}`}
      className="flex aspect-square min-h-[19.5rem] w-full min-w-0 bg-white md:aspect-auto"
      onKeyDown={(e) => {
        if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
        e.preventDefault();
        show(index + (e.key === 'ArrowRight' ? 1 : -1));
      }}
    >
      <div className="relative min-w-0 flex-1 touch-pan-y overflow-hidden" {...swipe}>
        <div className="absolute inset-0 flex transition-transform duration-300 motion-reduce:transition-none" style={{ transform: `translateX(-${index * 100}%)` }}>
          {pictures.map((src, i) => (
            <div key={src} aria-hidden={i !== index} className="relative size-full shrink-0">
              {load(i) && <ProductImage product={{ ...product, image: src }} large className="absolute inset-0" />}
            </div>
          ))}
        </div>
        <button type="button" className={cn(arrow, 'left-2')} onClick={() => show(index - 1)} aria-label="Previous picture">
          <ChevronLeft className="size-5" aria-hidden="true" />
        </button>
        <button type="button" className={cn(arrow, 'right-2')} onClick={() => show(index + 1)} aria-label="Next picture">
          <ChevronRight className="size-5" aria-hidden="true" />
        </button>
        <p role="status" className="absolute bottom-3 left-1/2 -translate-x-1/2 rounded-full border bg-card/90 px-2.5 py-0.5 text-xs font-medium text-navy tabular-nums">
          <span className="sr-only">
            Picture {index + 1} of {pictures.length}
          </span>
          <span aria-hidden="true">
            {index + 1} / {pictures.length}
          </span>
        </p>
      </div>
      {/* On phones the popup's close button sits above this column. */}
      <div className="flex w-[4.25rem] shrink-0 flex-col items-center gap-1.5 border-l px-2 pt-16 pb-3 md:w-20 md:justify-center md:gap-2 md:pt-3">
        {pictures.map((src, i) => (
          <button
            key={src}
            type="button"
            onClick={() => show(i)}
            aria-label={`Show picture ${i + 1}`}
            aria-current={i === index || undefined}
            className={cn(
              'min-h-0 w-12 flex-1 basis-0 overflow-hidden rounded-lg border bg-white p-0.5 transition-opacity max-h-12 focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none md:max-h-14 md:w-14',
              i === index ? 'border-primary ring-1 ring-primary' : 'opacity-70 hover:opacity-100'
            )}
          >
            <img src={thumb(src, 160)} alt="" loading="lazy" decoding="async" className="size-full object-contain" />
          </button>
        ))}
      </div>
    </div>
  );
}
