import { Link } from 'react-router-dom';
import { cn } from '@/lib/utils';
import ProductImage from './ProductImage';
import StockBadge from './StockBadge';

// ProductCard is one product in the storefront's grid: picture, category,
// name and stock. There are no prices on the storefront. The card is a real
// link, so it works with the keyboard and opens in a new tab. The stock
// sits at the bottom, so it lines up across a row.
export default function ProductCard({ product, to, first }) {
  return (
    <Link
      to={to}
      state={{ fromList: true }}
      className="group flex h-full min-w-0 flex-col overflow-hidden rounded-2xl border bg-card shadow-xs transition-[box-shadow,border-color] hover:border-primary/40 hover:shadow-lg focus-visible:border-primary focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none"
    >
      <div className="aspect-[4/3] shrink-0 overflow-hidden border-b">
        <ProductImage
          product={product}
          first={first}
          className={cn('transition-transform duration-300 group-hover:scale-[1.03] motion-reduce:transform-none', !product.inStock && 'opacity-60 grayscale')}
        />
      </div>
      <div className="flex flex-1 flex-col p-3 sm:p-4">
        {product.category && <p className="mb-1 truncate text-xs text-muted-foreground">{product.category}</p>}
        <h3 className="line-clamp-2 text-sm leading-snug font-semibold break-words group-hover:text-primary sm:text-base sm:leading-snug">{product.name}</h3>
        <div className="mt-auto pt-3">
          <StockBadge inStock={product.inStock} />
        </div>
      </div>
    </Link>
  );
}
