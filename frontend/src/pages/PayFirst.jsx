import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Check, CircleCheckBig, Clock, Loader2, Lock, LogOut } from 'lucide-react';
import { FormMessage } from '@/components/AuthLayout';
import { Button } from '@/components/ui/button';
import SegmentedControl from '@/components/kit/SegmentedControl';
import { usePermission } from '@/context/PermissionContext';
import useBilling from '@/hooks/useBilling';
import { usePos } from '@/hooks/usePos';
import { money } from '@/lib/billing';
import { cn } from '@/lib/utils';
import BrandMark, { Wordmark } from '../../shared/brand/BrandMark';

// ₹499 instead of ₹499.00.
const price = (p) => money(p.priceMinor, p.currency).replace(/\.00$/, '');
const per = (p) => (p.interval === 'yearly' ? 'year' : 'month');
const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const count = (n, one, many) => (n ? `${n === 1 ? '1' : `Up to ${n.toLocaleString('en-IN')}`} ${n === 1 ? one : many}` : `Unlimited ${many}`);

// PayFirst is all a new shop shows until its first payment (a shop created
// with "Pay first" in the console). ProtectedRoute puts it in place of every
// staff page while the server says tenant.awaitingPayment.
export default function PayFirst() {
  const { tenant, logout, reloadMe } = usePos();
  const { hasPermission } = usePermission();
  const canManage = hasPermission('billing', 'manage');
  const { sub, error, busy, payState, checkout } = useBilling(canManage);
  const navigate = useNavigate();
  const [picked, setPicked] = useState(null); // { name, interval }
  const [opening, setOpening] = useState(false);

  // The shop's status can take a moment to reach every server cache.
  const openShop = async () => {
    setOpening(true);
    for (let i = 0; i < 5; i++) {
      if (i > 0) await wait(1000);
      const me = await reloadMe();
      if (me?.tenant && !me.tenant.awaitingPayment) {
        navigate('/dashboard', { replace: true });
        return;
      }
    }
    window.location.assign('/dashboard');
  };

  const plans = sub?.plans || [];
  const mine = plans.find((p) => p.code === sub?.plan?.code) || plans[0];
  const name = picked?.name || mine?.name;
  const interval = picked?.interval || mine?.interval;
  const plan = plans.find((p) => p.name === name && p.interval === interval) || plans.find((p) => p.name === name);
  const names = [...new Set(plans.map((p) => p.name))];
  const monthly = plans.find((p) => p.name === name && p.interval === 'monthly');
  const yearly = plans.find((p) => p.name === name && p.interval === 'yearly');
  const saving = monthly && yearly ? Math.round((1 - yearly.priceMinor / (monthly.priceMinor * 12)) * 100) : 0;

  const paid = payState === 'active' || sub?.status === 'active';

  let body;
  if (!sub) {
    body = error ? (
      <FormMessage>{error}</FormMessage>
    ) : (
      <p className="flex items-center justify-center gap-2 py-16 text-sm text-muted-foreground">
        <Loader2 className="size-4 animate-spin" /> Loading...
      </p>
    );
  } else if (paid) {
    body = (
      <Message icon={CircleCheckBig} tone="text-success bg-success-bg" title="Payment received" text="Your shop is open. Add your first product and start billing.">
        <Button size="lg" className="h-12 w-full text-base" onClick={openShop} disabled={opening}>
          {opening && <Loader2 className="size-4 animate-spin" />} Open my shop
        </Button>
      </Message>
    );
  } else if (payState) {
    body = (
      <Message icon={Clock} tone="text-warning bg-warning-bg" title="Confirming your payment" text="This can take a few minutes. Please do not pay again.">
        <Button size="lg" className="h-12 w-full text-base" onClick={() => window.location.reload()}>
          Check again
        </Button>
      </Message>
    );
  } else if (!canManage) {
    body = <Message icon={Lock} tone="text-primary bg-accent" title="This shop is not open yet" text="The shop owner needs to sign in and complete the payment." />;
  } else if (!sub.billingEnabled || !plan) {
    body = <Message icon={Lock} tone="text-primary bg-accent" title="Online payment is not available" text="Please contact MintoBill support to open your shop." />;
  } else {
    body = (
      <>
        <h1 className="text-2xl font-extrabold tracking-tight">Complete your payment</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          {tenant?.name ? <strong className="font-semibold break-words text-foreground">{tenant.name}</strong> : 'Your shop'} is ready. Pay to open it.
        </p>
        <FormMessage>{error}</FormMessage>

        {monthly && yearly && (
          <SegmentedControl
            className="mt-5 [&>button]:min-h-11 [&>button]:flex-1"
            label="Billing period"
            value={plan.interval}
            onChange={(v) => setPicked({ name, interval: v })}
            options={[
              { value: 'monthly', label: 'Monthly' },
              { value: 'yearly', label: saving > 0 ? `Yearly · save ${saving}%` : 'Yearly' },
            ]}
          />
        )}

        <div role="radiogroup" aria-label="Plan" className="mt-3 space-y-2.5">
          {names.map((n) => {
            const p = plans.find((x) => x.name === n && x.interval === plan.interval) || plans.find((x) => x.name === n);
            const on = n === name;
            return (
              <label
                key={n}
                className={cn(
                  'flex min-h-16 cursor-pointer items-center gap-3 rounded-2xl border-2 px-4 py-3 transition-colors has-focus-visible:ring-[3px] has-focus-visible:ring-ring/50',
                  on ? 'border-primary bg-accent/60' : 'border-border hover:border-primary/40'
                )}
              >
                <input type="radio" name="plan" className="sr-only" checked={on} disabled={!!busy} onChange={() => setPicked({ name: n, interval: p.interval })} />
                <span className={cn('flex size-5 shrink-0 items-center justify-center rounded-full border-2', on ? 'border-primary bg-primary text-primary-foreground' : 'border-input')} aria-hidden="true">
                  {on && <Check className="size-3" strokeWidth={3.5} />}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block font-bold">{n}</span>
                  <span className="block text-xs text-muted-foreground">{count(p.limits?.max_users, 'login', 'logins')}</span>
                </span>
                <span className="text-right whitespace-nowrap">
                  <span className="text-lg font-extrabold">{price(p)}</span>
                  <span className="text-xs text-muted-foreground"> / {per(p)}</span>
                </span>
              </label>
            );
          })}
        </div>

        <ul className="mt-4 space-y-1.5 text-sm">
          {['GST bills, stock and reports', count(plan.limits?.max_stores, 'store', 'stores'), count(plan.limits?.max_products, 'product', 'products')].map((t) => (
            <li key={t} className="flex items-center gap-2">
              <Check className="size-4 shrink-0 text-success" /> {t}
            </li>
          ))}
        </ul>

        {/* Always in reach on a phone. */}
        <div className="sticky bottom-0 -mx-5 mt-5 border-t bg-card px-5 pt-4 pb-[max(1rem,env(safe-area-inset-bottom))] sm:static sm:mx-0 sm:border-0 sm:p-0">
          <Button size="lg" className="h-12 w-full text-base" onClick={() => checkout(plan)} disabled={!!busy}>
            {busy ? <Loader2 className="size-4 animate-spin" /> : <Lock className="size-4" />} {busy ? 'Opening payment...' : `Pay ${price(plan)}`}
          </Button>
          <p className="mt-2.5 text-center text-xs text-muted-foreground">Secure payment by Razorpay. Renews every {per(plan)}.</p>
        </div>
      </>
    );
  }

  return (
    <div className="flex h-dvh flex-col overflow-y-auto bg-background bg-page-gradient">
      <header className="mx-auto flex w-full max-w-5xl shrink-0 items-center justify-between gap-3 px-4 py-3 sm:px-6 sm:py-4">
        <span className="flex items-center gap-2.5">
          <BrandMark size={32} />
          <Wordmark className="text-lg font-extrabold tracking-tight" accentClassName="text-primary" />
        </span>
        <Button variant="ghost" onClick={logout}>
          <LogOut className="size-4" /> Sign out
        </Button>
      </header>
      <main className="flex flex-1 items-start justify-center sm:items-center sm:p-6">
        <div className="min-h-full w-full max-w-md rounded-t-3xl border bg-card px-5 pt-6 shadow-sm sm:min-h-0 sm:rounded-3xl sm:p-8">{body}</div>
      </main>
    </div>
  );
}

function Message({ icon: Icon, tone, title, text, children }) {
  return (
    <div className="py-6 text-center" role="status">
      <span className={cn('mx-auto flex size-16 items-center justify-center rounded-full', tone)}>
        <Icon className="size-8" />
      </span>
      <h1 className="mt-4 text-2xl font-extrabold tracking-tight">{title}</h1>
      <p className="mx-auto mt-1.5 max-w-xs text-sm text-muted-foreground">{text}</p>
      {children && <div className="mt-6">{children}</div>}
    </div>
  );
}
