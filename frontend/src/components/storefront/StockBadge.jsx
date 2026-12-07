import { cn } from '@/lib/utils';

// StockBadge says whether a product or one of its options is in stock.
export default function StockBadge({ inStock, className }) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs leading-none font-semibold whitespace-nowrap',
        inStock ? 'bg-success-bg text-success-fg' : 'bg-danger-bg text-danger-fg',
        className
      )}
    >
      <span aria-hidden="true" className={cn('size-1.5 rounded-full', inStock ? 'bg-success' : 'bg-danger')} />
      {inStock ? 'In stock' : 'Out of stock'}
    </span>
  );
}
