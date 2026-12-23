import IconTile from './IconTile';
import Delta from './Delta';
import { cn } from '@/lib/utils';
import { compactCard } from './compactCard';

// StatCard: a headline figure (moodboard KPI card): icon tile, label, value
// and the change against the previous period. `compact`: two in a row on
// phones, where `phoneHint={false}` leaves out a hint that is too long.
export default function StatCard({ icon, tone = 'teal', label, value, delta, hint, compact = false, phoneHint = true }) {
  return (
    <div className={cn('flex h-full items-center gap-3.5 rounded-2xl border bg-card bg-card-gradient p-4 shadow-xs', compact && compactCard.box)}>
      <IconTile icon={icon} tone={tone} size={compact ? 'compact' : 'lg'} />
      <div className={cn('min-w-0 flex-1 space-y-1', compact && compactCard.body)}>
        <p className={cn('truncate text-xs font-medium text-muted-foreground sm:text-sm', compact && compactCard.label)}>{label}</p>
        <p className={cn('truncate text-xl font-extrabold tracking-tight text-navy tabular-nums sm:text-2xl', compact && compactCard.value)}>{value}</p>
        <Delta delta={delta} hint={hint} className={compact ? compactCard.hint : undefined} hintClassName={phoneHint ? undefined : 'max-sm:hidden'} />
      </div>
    </div>
  );
}
