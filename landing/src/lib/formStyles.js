import { cn } from '@/lib/cn';

// Input classes and props shared by the partner forms.

export const inputCls = (bad) =>
  cn(
    'h-12 w-full rounded-[10px] border bg-white px-3.5 text-base text-ink placeholder:text-slate-400 sm:text-[15px]',
    bad ? 'border-red-600' : 'border-slate-300',
  );

export const textareaCls = (bad) =>
  cn(
    'min-h-28 w-full rounded-[10px] border bg-white px-3.5 py-3 text-base text-ink placeholder:text-slate-400 sm:text-[15px]',
    bad ? 'border-red-600' : 'border-slate-300',
  );

/** Props that tie an input to its Field error. */
export const errProps = (id, error) => ({ id, 'aria-invalid': !!error, 'aria-describedby': error ? `${id}-err` : undefined });
