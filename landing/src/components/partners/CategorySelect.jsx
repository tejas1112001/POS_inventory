import { useEffect, useRef, useState } from 'react';
import { Check, ChevronDown, CircleAlert } from 'lucide-react';
import { categories, categoryName } from '@/content/partners';
import { cn } from '@/lib/cn';
import { inputCls } from '@/lib/formStyles';

/** Dropdown to choose one or more business types. */
export function CategorySelect({ id, label, value, onChange, onClose, error, className }) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef(null);
  const buttonRef = useRef(null);
  const panelRef = useRef(null);

  const close = (refocus) => {
    setOpen(false);
    onClose?.();
    if (refocus) buttonRef.current?.focus();
  };

  // Keep the whole list on the screen when it opens near the bottom.
  useEffect(() => {
    if (open) panelRef.current?.scrollIntoView({ block: 'nearest' });
  }, [open]);

  useEffect(() => {
    if (!open) return undefined;
    const outside = (e) => {
      if (rootRef.current?.contains(e.target)) return;
      setOpen(false);
      onClose?.();
    };
    document.addEventListener('pointerdown', outside);
    return () => document.removeEventListener('pointerdown', outside);
  }, [open, onClose]);

  // In the order of the list, whatever order they were chosen in.
  const toggle = (key) => onChange(categories.map((c) => c.key).filter((k) => (k === key ? !value.includes(k) : value.includes(k))));

  return (
    <div
      ref={rootRef}
      className={cn('relative flex flex-col gap-1.5', className)}
      onKeyDown={(e) => {
        if (open && e.key === 'Escape') close(true);
      }}
      onBlur={(e) => {
        // Tab moved on to another field. (A tap on a row moves the focus to
        // the page around this field first: that must not close the list.)
        const to = e.relatedTarget;
        if (open && to && !rootRef.current.contains(to) && !to.contains(rootRef.current)) close(false);
      }}
    >
      <span id={`${id}-label`} className="text-sm font-semibold text-ink">
        {label}
      </span>
      <div className="relative">
        <button
          ref={buttonRef}
          id={id}
          type="button"
          aria-expanded={open}
          aria-controls={`${id}-list`}
          aria-labelledby={`${id}-label ${id}-value`}
          aria-describedby={error ? `${id}-err` : undefined}
          onClick={() => (open ? close(false) : setOpen(true))}
          className={cn(inputCls(error), 'flex cursor-pointer items-center gap-2 text-left')}
        >
          <span id={`${id}-value`} className="min-w-0 flex-1 truncate">
            {value.length ? value.map((k) => categoryName[k]).join(', ') : 'Choose all that apply'}
          </span>
          {value.length > 0 && (
            <span aria-hidden="true" className="grid h-6 min-w-6 shrink-0 place-items-center rounded-full bg-brand px-1.5 text-[13px] font-bold text-white">
              {value.length}
            </span>
          )}
          <ChevronDown className={cn('size-[18px] shrink-0 transition-transform motion-reduce:transition-none', open && 'rotate-180')} aria-hidden="true" />
        </button>

        {open && (
          <div
            ref={panelRef}
            id={`${id}-list`}
            role="group"
            aria-labelledby={`${id}-label`}
            className="absolute inset-x-0 top-full z-20 mt-1.5 scroll-my-4 overflow-hidden rounded-xl border border-slate-300 bg-white shadow-[0_18px_44px_rgba(18,59,69,.18)]"
          >
            <div className="grid max-h-[min(336px,52vh)] overflow-y-auto overscroll-contain p-1.5 sm:grid-cols-2">
              {categories.map((c) => {
                const on = value.includes(c.key);
                return (
                  <label
                    key={c.key}
                    className={cn(
                      'relative flex min-h-11 cursor-pointer items-center gap-3 rounded-lg px-3 text-[15px] font-semibold text-ink',
                      'has-[:focus-visible]:outline-2 has-[:focus-visible]:-outline-offset-2 has-[:focus-visible]:outline-blue-500',
                      on ? 'bg-ok-soft' : 'hover:bg-slate-50',
                    )}
                  >
                    <input type="checkbox" checked={on} onChange={() => toggle(c.key)} className="sr-only" />
                    <span
                      aria-hidden="true"
                      className={cn('grid size-5 shrink-0 place-items-center rounded-md border', on ? 'border-brand bg-brand text-white' : 'border-slate-400 bg-white')}
                    >
                      {on && <Check className="size-3.5" strokeWidth={3} />}
                    </span>
                    <span className="min-w-0 flex-1">{c.name}</span>
                    <c.icon className="size-4 shrink-0 text-muted" aria-hidden="true" />
                  </label>
                );
              })}
            </div>
            <div className="border-t border-line p-2">
              <button type="button" onClick={() => close(true)} className="min-h-11 w-full cursor-pointer rounded-lg bg-brand text-[15px] font-bold text-white hover:bg-brand-strong">
                {value.length ? `Done (${value.length} chosen)` : 'Done'}
              </button>
            </div>
          </div>
        )}
      </div>
      {error && (
        <p id={`${id}-err`} className="flex items-center gap-1.5 text-sm text-red-700">
          <CircleAlert className="size-4 shrink-0" aria-hidden="true" />
          {error}
        </p>
      )}
    </div>
  );
}
