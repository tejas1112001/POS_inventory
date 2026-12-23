import { Link } from 'react-router-dom';
import { cn } from '@/lib/utils';
import IconTile from './IconTile';
import { compactCard } from './compactCard';

// MetricCard: a figure card (icon, label, value, hint) the same size as
// StatCard, so rows of cards line up; a link when `to` is given.
// `compact`: two in a row on phones.
export default function MetricCard({ icon, tone = 'muted', label, value, hint, to, compact = false }) {
  const body = (
    <div className={cn('flex h-full items-center gap-3.5 rounded-2xl border bg-card p-4 shadow-xs transition-colors', to && 'hover:border-primary/40', compact && compactCard.box)}>
      {icon && <IconTile icon={icon} tone={tone} size={compact ? 'compact' : 'lg'} />}
      <div className={cn('min-w-0 flex-1 space-y-1', compact && compactCard.body)}>
        <p className={cn('truncate text-xs font-medium text-muted-foreground sm:text-sm', compact && compactCard.label)}>{label}</p>
        <p className={cn('truncate text-xl font-extrabold tracking-tight text-navy tabular-nums sm:text-2xl', compact && compactCard.value)}>{value}</p>
        {hint && <p className={cn('truncate text-xs text-muted-foreground', compact && compactCard.hint)}>{hint}</p>}
      </div>
    </div>
  );
  return to ? (
    <Link to={to} className="block h-full rounded-2xl focus-visible:outline-2 focus-visible:outline-ring">
      {body}
    </Link>
  ) : (
    body
  );
}
