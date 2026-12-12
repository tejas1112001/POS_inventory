import { CircleAlert, CircleCheck } from 'lucide-react';
import { cn } from '@/lib/cn';

/** A labelled form field with its error under it. */
export function Field({ id, label, error, hint, className, children }) {
  return (
    <div className={cn('flex flex-col gap-1.5', className)}>
      <label htmlFor={id} className="text-sm font-semibold text-ink">
        {label}
        {hint && <span className="ml-1 font-normal text-muted">{hint}</span>}
      </label>
      {children}
      {error && (
        <p id={`${id}-err`} className="flex items-center gap-1.5 text-sm text-red-700">
          <CircleAlert className="size-4 shrink-0" aria-hidden="true" />
          {error}
        </p>
      )}
    </div>
  );
}

export function Alert({ kind = 'error', children }) {
  if (!children) return null;
  const ok = kind === 'ok';
  const Icon = ok ? CircleCheck : CircleAlert;
  return (
    <p
      role={ok ? 'status' : 'alert'}
      className={cn(
        'flex items-start gap-2 rounded-xl border p-4 text-sm font-semibold',
        ok ? 'border-emerald-200 bg-ok-soft text-ok-strong' : 'border-red-200 bg-red-50 text-red-800',
      )}
    >
      <Icon className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
      <span>{children}</span>
    </p>
  );
}

const tones = {
  slate: 'bg-slate-100 text-slate-700',
  blue: 'bg-blue-100 text-blue-800',
  amber: 'bg-warn-soft text-warn-strong',
  green: 'bg-ok-soft text-ok-strong',
  red: 'bg-red-50 text-red-800',
};

export function Pill({ tone = 'slate', children }) {
  return <span className={cn('inline-flex items-center rounded-full px-2.5 py-0.5 text-[13px] font-semibold whitespace-nowrap', tones[tone])}>{children}</span>;
}

/** A centred card for the sign-in style pages. */
export function AuthCard({ title, lead, children }) {
  return (
    <section className="bg-night surface-glow px-4 py-14 sm:py-20">
      <div className="mx-auto w-full max-w-[460px] rounded-3xl border border-line bg-white p-6 shadow-[0_24px_60px_rgba(6,30,36,.35)] sm:p-9">
        <h1 className="text-[28px] leading-tight font-extrabold tracking-[-0.02em] text-ink">{title}</h1>
        {lead && <p className="mt-2 mb-6 text-[15px] leading-relaxed text-body">{lead}</p>}
        {children}
      </div>
    </section>
  );
}
