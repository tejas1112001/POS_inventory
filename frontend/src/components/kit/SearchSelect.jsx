import { forwardRef, useEffect, useId, useMemo, useRef, useState } from 'react';
import { Check, ChevronsUpDown, Search } from 'lucide-react';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { cn } from '@/lib/utils';
import { matchOptions } from '@/lib/searchOptions';

// SearchSelect: a select with a search box (a combobox), for long lists.
// options: [{ value, label, keywords? }]; value is a string ('' allowed).
// Keyboard: Enter, Space or Down opens; type to search; Up and Down move;
// Enter picks; Escape closes.
const SearchSelect = forwardRef(function SearchSelect(
  { id, value, onChange, onBlur, options, placeholder = 'Choose…', searchPlaceholder = 'Search…', emptyText = 'Nothing matches.', invalid, describedBy, className },
  ref
) {
  const uid = useId();
  const listId = `${uid}-list`;
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [active, setActive] = useState(0);
  const listRef = useRef(null);
  const shown = useMemo(() => matchOptions(options, query), [options, query]);
  const selected = options.find((o) => String(o.value) === String(value ?? ''));

  useEffect(() => {
    if (!open) return;
    setQuery('');
    const i = options.findIndex((o) => String(o.value) === String(value ?? ''));
    setActive(Math.max(0, i));
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only when it opens
  }, [open]);

  useEffect(() => {
    listRef.current?.querySelector(`[data-index="${active}"]`)?.scrollIntoView({ block: 'nearest' });
  }, [active, open]);

  const pick = (o) => {
    onChange(o.value);
    setOpen(false);
  };

  const onKey = (e) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setActive((i) => Math.min(shown.length - 1, i + 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setActive((i) => Math.max(0, i - 1));
    } else if (e.key === 'Home') {
      e.preventDefault();
      setActive(0);
    } else if (e.key === 'End') {
      e.preventDefault();
      setActive(shown.length - 1);
    } else if (e.key === 'Enter') {
      e.preventDefault();
      if (shown[active]) pick(shown[active]);
    }
  };

  return (
    <Popover
      open={open}
      onOpenChange={(o) => {
        setOpen(o);
        if (!o) onBlur?.();
      }}
    >
      <PopoverTrigger asChild>
        <button
          ref={ref}
          id={id}
          type="button"
          role="combobox"
          aria-haspopup="listbox"
          aria-expanded={open}
          aria-controls={open ? listId : undefined}
          aria-invalid={invalid || undefined}
          aria-describedby={describedBy}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown' && !open) {
              e.preventDefault();
              setOpen(true);
            }
          }}
          className={cn(
            'flex h-11 w-full items-center justify-between gap-2 rounded-lg border border-input bg-card px-3 text-left text-base outline-none focus-visible:border-primary focus-visible:ring-[3px] focus-visible:ring-ring/25 aria-[invalid=true]:border-danger sm:h-9 sm:text-sm',
            className
          )}
        >
          <span className={cn('truncate', !selected && 'text-muted-foreground')}>{selected ? selected.label : placeholder}</span>
          <ChevronsUpDown className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
        </button>
      </PopoverTrigger>
      <PopoverContent align="start" className="w-(--radix-popover-trigger-width) min-w-64 p-0">
        <div className="flex items-center gap-2 border-b px-3">
          <Search className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          <input
            autoFocus
            role="searchbox"
            aria-label={searchPlaceholder}
            aria-controls={listId}
            aria-activedescendant={shown[active] ? `${uid}-opt-${active}` : undefined}
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setActive(0);
            }}
            onKeyDown={onKey}
            placeholder={searchPlaceholder}
            className="h-11 w-full bg-transparent text-base outline-none sm:h-9 sm:text-sm"
            autoComplete="off"
            spellCheck={false}
          />
        </div>
        <ul ref={listRef} id={listId} role="listbox" aria-label={searchPlaceholder} className="max-h-64 overflow-y-auto p-1">
          {shown.length === 0 && <li className="px-3 py-2 text-sm text-muted-foreground">{emptyText}</li>}
          {shown.map((o, i) => {
            const isSel = String(o.value) === String(value ?? '');
            return (
              <li
                key={o.value === '' ? '__none' : o.value}
                id={`${uid}-opt-${i}`}
                data-index={i}
                role="option"
                aria-selected={isSel}
                onMouseMove={() => setActive(i)}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => pick(o)}
                className={cn('flex cursor-pointer items-center gap-2 rounded-md px-2 py-2 text-sm sm:py-1.5', i === active && 'bg-accent')}
              >
                <Check className={cn('size-4 shrink-0', isSel ? 'opacity-100' : 'opacity-0')} aria-hidden="true" />
                <span className="truncate">{o.label}</span>
              </li>
            );
          })}
        </ul>
      </PopoverContent>
    </Popover>
  );
});

export default SearchSelect;
