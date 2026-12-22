import { cn } from '@/lib/utils';

// MiniField is one labelled box of a variant row, with its problem or
// warning under it. children: the input (or select), given id.
export function MiniField({ id, label, error, warning, required, className, children }) {
  const note = error || warning;
  return (
    <div className={cn('min-w-0', className)}>
      <label htmlFor={id} className="mb-1 block text-xs font-medium text-muted-foreground">
        {label}
        {required && <span className="text-danger"> *</span>}
      </label>
      {children}
      {note && (
        <p id={`${id}-note`} className={cn('mt-1 text-xs', error ? 'font-medium text-danger' : 'text-warning-fg')}>
          {note}
        </p>
      )}
    </div>
  );
}
