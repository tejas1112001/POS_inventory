import { useCallback, useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { BadgeIndianRupee, CircleCheck, ClipboardList, Copy, LoaderCircle, LogOut, Plus, RefreshCw, Send, Share2, Wallet, X } from 'lucide-react';
import { categories, categoryName, commissionStatus, demoChoices, leadStatus, payoutMethod, shopStatus } from '@/content/partners';
import { cn } from '@/lib/cn';
import { money } from '@/lib/format';
import { api } from '@/lib/partnerApi';
import { usePageMeta } from '@/lib/usePageMeta';
import { Button } from '@/components/ui/Button';
import { Container } from '@/components/ui/Heading';
import { Alert, Field, Pill } from '@/components/partners/FormKit';
import { errProps, inputCls, textareaCls } from '@/lib/formStyles';

const rupees = (paise) => money((paise || 0) / 100);
const day = (iso) => (iso ? new Date(iso).toLocaleDateString('en-IN', { day: 'numeric', month: 'short', year: 'numeric' }) : '');
const monthName = (ym) => new Date(`${ym}-01T00:00:00`).toLocaleDateString('en-IN', { month: 'short', year: 'numeric' });

const pct = (bp) => `${(bp / 100).toLocaleString('en-IN')}%`;

function ruleText(r, tier) {
  if (!r) return 'Your commission rule has not been set yet. Our team will set it and it will show here.';
  const gst = r.gstBp ? ' without GST' : '';
  const amount =
    r.kind === 'fixed' ? `${rupees(r.fixedMinor)} per payment` : `${pct(tier ? tier.percentBp : r.percentBp)} of each payment${gst}`;
  const which = {
    first: 'on the first subscription payment of each shop you refer',
    first_n: `on the first ${r.maxPayments} subscription payments of each shop you refer`,
    every: 'on every subscription payment of each shop you refer',
    months: `on every subscription payment of each shop you refer, for its first ${r.months} months`,
  }[r.payments];
  const hold = r.holdDays ? ` Each commission is held for ${r.holdDays} days in case of a refund before it is approved.` : '';
  return `You earn ${amount}, ${which}.${hold}`;
}

function TierCard({ dash }) {
  const { tier, rule, customers } = dash;
  if (!tier) return null;
  const next = tier.next;
  const done = next ? Math.min(100, Math.round((customers / next.minCustomers) * 100)) : 100;
  return (
    <section aria-labelledby="tier-title" className="rounded-[20px] border border-line bg-white p-6">
      <h3 id="tier-title" className="text-lg font-extrabold text-ink">Your level</h3>
      <p className="mt-2 text-[28px] font-extrabold tracking-[-0.02em] text-ink">
        {tier.name} <span className="text-brand">{pct(tier.percentBp)}</span>
      </p>
      <p className="mt-1 text-[15px] text-body">
        {customers} successful customer{customers === 1 ? '' : 's'}.{' '}
        {next ? `${tier.toNext} more to reach ${next.name} (${pct(next.percentBp)}).` : 'You are at the top level.'}
      </p>
      {next && (
        <div className="mt-3 h-2.5 overflow-hidden rounded-full bg-surface" role="progressbar" aria-label={`Progress to ${next.name}`}
          aria-valuemin={0} aria-valuemax={next.minCustomers} aria-valuenow={customers}>
          <div className="h-full rounded-full bg-brand" style={{ width: `${done}%` }} />
        </div>
      )}
      <ul className="mt-4 grid gap-1.5 text-sm text-body">
        {rule.tiers.map((t, i) => (
          <li key={t.name} className={cn('flex justify-between gap-3', t.name === tier.name && 'font-bold text-ink')}>
            <span>{t.name}{i ? ` · from ${t.minCustomers} customers` : ''}</span>
            <span className="tabular-nums">{pct(t.percentBp)}</span>
          </li>
        ))}
      </ul>
      <p className="mt-3 text-[13px] text-muted">
        A successful customer is a shop you referred that paid, passed the refund hold and was not refunded in full.
      </p>
    </section>
  );
}

function Stat({ icon: Icon, label, value, sub, tone = 'brand' }) {
  return (
    <div className="rounded-[20px] border border-line bg-white p-5">
      <div className="flex items-center gap-2.5 text-sm font-semibold text-muted">
        <Icon className={cn('size-[18px]', tone === 'ok' ? 'text-ok-strong' : tone === 'warn' ? 'text-warn-strong' : 'text-brand')} aria-hidden="true" />
        {label}
      </div>
      <p className="mt-2 text-[26px] font-extrabold tracking-[-0.02em] text-ink tabular-nums">{value}</p>
      {sub && <p className="mt-0.5 text-[13px] text-muted">{sub}</p>}
    </div>
  );
}

function ReferralCard({ me }) {
  const [copied, setCopied] = useState('');
  const copy = async (what, text) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(what);
      setTimeout(() => setCopied(''), 2000);
    } catch {
      setCopied('');
    }
  };
  const share = `https://wa.me/?text=${encodeURIComponent(`Make GST bills, track stock and dues with MintoBill. Book a free demo: ${me.referralLink}`)}`;
  return (
    <section aria-labelledby="ref-title" className="bg-night surface-glow rounded-3xl p-6 text-slate-200 sm:p-8">
      <h2 id="ref-title" className="text-sm font-bold tracking-[0.1em] text-brand-bright uppercase">Your partner ID and referral link</h2>
      <div className="mt-4 flex flex-wrap items-center gap-3">
        <span className="rounded-xl bg-white/10 px-4 py-2 font-mono text-2xl font-bold tracking-wider text-white">{me.code}</span>
        <Button variant="ghost" size="sm" onClick={() => copy('code', me.code)}>
          <Copy className="size-4" aria-hidden="true" />
          {copied === 'code' ? 'Copied' : 'Copy ID'}
        </Button>
      </div>
      <div className="mt-5 flex flex-wrap items-center gap-3">
        <code className="min-w-0 flex-1 rounded-xl border border-slate-400/25 bg-white/5 px-4 py-3 text-[15px] break-all text-white">{me.referralLink}</code>
        <div className="flex flex-wrap gap-2.5 max-sm:w-full">
          <Button size="md" onClick={() => copy('link', me.referralLink)} className="max-sm:flex-1">
            <Copy className="size-4" aria-hidden="true" />
            {copied === 'link' ? 'Copied' : 'Copy link'}
          </Button>
          <Button href={share} variant="ghost" size="md" target="_blank" rel="noopener noreferrer" className="max-sm:flex-1">
            <Share2 className="size-4" aria-hidden="true" />
            WhatsApp
          </Button>
        </div>
      </div>
      <p className="mt-4 text-sm text-slate-300">Demo requests from this link are added to your referrals for 30 days after the visit.</p>
      <p aria-live="polite" className="sr-only">{copied ? 'Copied to the clipboard' : ''}</p>
    </section>
  );
}

const emptyLead = { businessName: '', ownerName: '', phone: '', email: '', city: '', category: '', outlets: '1', demo: 'yes', notes: '' };

function LeadForm({ onDone, onCancel }) {
  const [v, setV] = useState(emptyLead);
  const [errors, setErrors] = useState({});
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const set = (k) => (e) => setV((o) => ({ ...o, [k]: e.target.value }));

  const submit = async (e) => {
    e.preventDefault();
    if (busy) return;
    const f = {};
    if (v.businessName.trim().length < 2) f.businessName = 'Enter the business name.';
    if (v.ownerName.trim().length < 2) f.ownerName = "Enter the owner's name.";
    if (!/^[6-9]\d{9}$/.test(v.phone.replace(/[\s\-().]/g, '').replace(/^(\+?91|0)(?=\d{10}$)/, ''))) f.phone = "Enter the owner's 10-digit mobile number.";
    if (v.email.trim() && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(v.email.trim())) f.email = 'Enter a valid email, or leave it empty.';
    if (v.city.trim().length < 2) f.city = 'Enter the city.';
    if (!v.category) f.category = 'Choose the type of business.';
    const outlets = Number(v.outlets);
    if (!Number.isInteger(outlets) || outlets < 1 || outlets > 500) f.outlets = 'Enter 1 to 500.';
    setErrors(f);
    if (Object.keys(f).length) return;
    setBusy(true);
    setError('');
    try {
      const lead = await api.post('/leads', { ...v, outlets });
      onDone(lead);
    } catch (err) {
      if (err.fields) setErrors(err.fields);
      else setError(err.message);
    } finally {
      setBusy(false);
    }
  };

  const id = (k) => `lf-${k}`;
  return (
    <form noValidate onSubmit={submit} className="rounded-3xl border border-line bg-white p-6 shadow-[0_24px_60px_rgba(18,59,69,.08)] sm:p-8">
      <div className="flex items-start justify-between gap-4">
        <div>
          <h3 className="text-xl font-extrabold text-ink">Refer a business</h3>
          <p className="mt-1 text-sm text-muted">Add a shop owner who may need MintoBill. Our team contacts them for a demo.</p>
        </div>
        <button type="button" onClick={onCancel} aria-label="Close the form" className="inline-flex size-10 items-center justify-center rounded-xl border border-line text-ink hover:bg-slate-50">
          <X className="size-5" aria-hidden="true" />
        </button>
      </div>
      <div className="mt-6 grid grid-cols-[repeat(auto-fit,minmax(min(100%,220px),1fr))] gap-[18px]">
        <Field id={id('businessName')} label="Business name" error={errors.businessName}>
          <input {...errProps(id('businessName'), errors.businessName)} maxLength={120} value={v.businessName} onChange={set('businessName')} className={inputCls(errors.businessName)} />
        </Field>
        <Field id={id('ownerName')} label="Owner's name" error={errors.ownerName}>
          <input {...errProps(id('ownerName'), errors.ownerName)} maxLength={120} value={v.ownerName} onChange={set('ownerName')} className={inputCls(errors.ownerName)} />
        </Field>
        <Field id={id('phone')} label="Owner's mobile" error={errors.phone}>
          <input {...errProps(id('phone'), errors.phone)} type="tel" inputMode="tel" maxLength={20} value={v.phone} onChange={set('phone')} placeholder="98XXXXXXXX" className={inputCls(errors.phone)} />
        </Field>
        <Field id={id('email')} label="Owner's email" hint="(optional)" error={errors.email}>
          <input {...errProps(id('email'), errors.email)} type="email" inputMode="email" maxLength={254} value={v.email} onChange={set('email')} className={inputCls(errors.email)} />
        </Field>
        <Field id={id('city')} label="City" error={errors.city}>
          <input {...errProps(id('city'), errors.city)} maxLength={80} value={v.city} onChange={set('city')} className={inputCls(errors.city)} />
        </Field>
        <Field id={id('category')} label="Business category" error={errors.category}>
          <select {...errProps(id('category'), errors.category)} value={v.category} onChange={set('category')} className={inputCls(errors.category)}>
            <option value="">Choose one</option>
            {categories.map((c) => (
              <option key={c.key} value={c.key}>{c.name}</option>
            ))}
          </select>
        </Field>
        <Field id={id('outlets')} label="Number of outlets" error={errors.outlets}>
          <input {...errProps(id('outlets'), errors.outlets)} type="number" inputMode="numeric" min={1} max={500} value={v.outlets} onChange={set('outlets')} className={inputCls(errors.outlets)} />
        </Field>
        <Field id={id('demo')} label="Demo interest" error={errors.demo}>
          <select {...errProps(id('demo'), errors.demo)} value={v.demo} onChange={set('demo')} className={inputCls(errors.demo)}>
            {demoChoices.map((d) => (
              <option key={d.value} value={d.value}>{d.label}</option>
            ))}
          </select>
        </Field>
      </div>
      <Field id={id('notes')} label="Notes for our team" hint="(optional)" error={errors.notes} className="mt-[18px]">
        <textarea {...errProps(id('notes'), errors.notes)} maxLength={1000} value={v.notes} onChange={set('notes')} placeholder="Best time to call, what they use today, …" className={textareaCls(errors.notes)} />
      </Field>
      <div className="mt-5">
        <Alert>{error}</Alert>
      </div>
      <div className="btn-row mt-5">
        <Button type="submit" disabled={busy}>
          {busy ? <LoaderCircle className="size-4 animate-spin motion-reduce:animate-none" aria-hidden="true" /> : <Send className="size-4" aria-hidden="true" />}
          {busy ? 'Adding…' : 'Add business'}
        </Button>
        <Button variant="outline" onClick={onCancel}>Cancel</Button>
      </div>
    </form>
  );
}

function Empty({ children }) {
  return <p className="rounded-[20px] border border-dashed border-slate-300 bg-white p-8 text-center text-body">{children}</p>;
}

function Leads({ leads, onAdd }) {
  if (!leads.length) return <Empty>No referrals yet. Add your first business, or share your referral link.</Empty>;
  return (
    <ul className="grid gap-3">
      {leads.map((l) => {
        const st = leadStatus[l.status] || { label: l.status, tone: 'slate' };
        return (
          <li key={l.id} className="rounded-[20px] border border-line bg-white p-5">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0">
                <p className="text-[17px] font-bold break-words text-ink">{l.businessName}</p>
                <p className="mt-0.5 text-sm text-muted">
                  {l.ownerName} · {l.phone}
                  {l.city ? ` · ${l.city}` : ''}
                  {l.category ? ` · ${categoryName[l.category] || l.category}` : ''}
                </p>
              </div>
              <div className="flex flex-wrap gap-2">
                <Pill tone={st.tone}>{st.label}</Pill>
                {l.shopStatus && <Pill tone="blue">Shop: {shopStatus[l.shopStatus] || l.shopStatus}</Pill>}
              </div>
            </div>
            <dl className="mt-3 grid grid-cols-2 gap-x-4 gap-y-1 text-sm sm:grid-cols-4">
              <div><dt className="text-muted">Added</dt><dd className="font-semibold text-ink">{day(l.createdAt)}</dd></div>
              <div><dt className="text-muted">Source</dt><dd className="font-semibold text-ink">{l.source === 'link' ? 'Referral link' : 'Your form'}</dd></div>
              <div><dt className="text-muted">Demo</dt><dd className="font-semibold text-ink">{l.demoAt ? day(l.demoAt) : (demoChoices.find((d) => d.value === l.demo)?.label ?? l.demo)}</dd></div>
              <div><dt className="text-muted">Earned</dt><dd className="font-semibold text-ink tabular-nums">{rupees(l.earned)}</dd></div>
            </dl>
            {l.statusNote && <p className="mt-3 rounded-xl bg-surface p-3 text-sm text-body"><strong className="text-ink">From the MintoBill team:</strong> {l.statusNote}</p>}
          </li>
        );
      })}
      <li>
        <Button variant="outline" onClick={onAdd} className="w-full">
          <Plus className="size-4" aria-hidden="true" />
          Refer another business
        </Button>
      </li>
    </ul>
  );
}

function Table({ head, children }) {
  return (
    <div className="overflow-x-auto rounded-[20px] border border-line bg-white">
      <table className="w-full min-w-[560px] text-left text-[15px]">
        <thead className="border-b border-line bg-surface text-sm text-muted">
          <tr>{head.map((h) => <th key={h} scope="col" className="px-4 py-3 font-semibold">{h}</th>)}</tr>
        </thead>
        <tbody className="divide-y divide-line">{children}</tbody>
      </table>
    </div>
  );
}

function Commissions({ rows }) {
  if (!rows.length) return <Empty>No commissions yet. They appear here once a shop you referred pays for its subscription.</Empty>;
  return (
    <Table head={['Business', 'Payment', 'Rate', 'Commission', 'Status', 'Added']}>
      {rows.map((c) => {
        const st = commissionStatus[c.status] || { label: c.status, tone: 'slate' };
        return (
          <tr key={c.id}>
            <td className="px-4 py-3 font-semibold text-ink">{c.businessName}</td>
            <td className="px-4 py-3 text-body">
              #{c.paymentNo} · {rupees(c.grossMinor)}
              <p className="text-[13px] text-muted">{rupees(c.baseMinor)} without GST</p>
              {c.refundedMinor > 0 && <p className="text-[13px] text-muted">{rupees(c.refundedMinor)} refunded</p>}
            </td>
            <td className="px-4 py-3 text-body">
              {c.kind === 'fixed' ? 'Fixed' : pct(c.percentBp)}
              {c.tier && <p className="text-[13px] text-muted">{c.tier}</p>}
            </td>
            <td className="px-4 py-3 font-bold text-ink tabular-nums">{rupees(c.amountMinor)}</td>
            <td className="px-4 py-3">
              <Pill tone={st.tone}>{st.label}</Pill>
              {c.status === 'pending' && new Date(c.holdUntil) > new Date() && (
                <p className="mt-1 text-[13px] text-muted">Refund hold until {day(c.holdUntil)}</p>
              )}
              {c.cancelReason && <p className="mt-1 text-[13px] text-muted">{c.cancelReason}</p>}
            </td>
            <td className="px-4 py-3 whitespace-nowrap text-body">{day(c.createdAt)}</td>
          </tr>
        );
      })}
    </Table>
  );
}

function Payouts({ rows }) {
  if (!rows.length) return <Empty>No payouts yet.</Empty>;
  return (
    <Table head={['Paid on', 'Amount', 'Method', 'Reference', 'Commissions']}>
      {rows.map((p) => (
        <tr key={p.id}>
          <td className="px-4 py-3 whitespace-nowrap text-body">{day(p.paidOn)}</td>
          <td className="px-4 py-3 font-bold text-ink tabular-nums">
            {rupees(p.amountMinor)}
            {p.deductedMinor > 0 && <p className="text-[13px] font-normal text-muted">after {rupees(p.deductedMinor)} of refunds</p>}
          </td>
          <td className="px-4 py-3 text-body">{payoutMethod[p.method] || p.method}</td>
          <td className="px-4 py-3 font-mono text-sm text-body">{p.reference}</td>
          <td className="px-4 py-3 text-body">{p.commissions}</td>
        </tr>
      ))}
    </Table>
  );
}

function Performance({ dash }) {
  return (
    <div className="grid gap-6">
      <TierCard dash={dash} />
      <div className="grid gap-6 lg:grid-cols-[1.3fr_1fr]">
        <section aria-labelledby="perf-title">
          <h3 id="perf-title" className="mb-3 text-lg font-extrabold text-ink">Last 6 months</h3>
          <Table head={['Month', 'Referrals', 'Subscribed', 'Earned']}>
            {[...dash.months].reverse().map((m) => (
              <tr key={m.month}>
                <td className="px-4 py-3 font-semibold text-ink">{monthName(m.month)}</td>
                <td className="px-4 py-3 text-body tabular-nums">{m.leads}</td>
                <td className="px-4 py-3 text-body tabular-nums">{m.converted}</td>
                <td className="px-4 py-3 font-semibold text-ink tabular-nums">{rupees(m.earned)}</td>
              </tr>
            ))}
          </Table>
        </section>
        <section aria-labelledby="rule-title" className="rounded-[20px] border border-line bg-white p-6">
          <h3 id="rule-title" className="text-lg font-extrabold text-ink">How you earn</h3>
          <p className="mt-2 text-[15px] leading-relaxed text-body">{ruleText(dash.rule, dash.tier)}</p>
          <p className="mt-3 text-[15px] leading-relaxed text-body">
            A commission is added only after the shop&apos;s payment is verified. Our team checks it (&quot;Being checked&quot;), approves it
            (&quot;Ready to pay&quot;) and pays it out (&quot;Paid&quot;) once your approved commissions reach {rupees(dash.minPayout)}. A refunded
            payment earns nothing; if its commission was already paid, it is taken from your next payout. Referrals that do not become a shop
            within {dash.leadDays} days expire.
          </p>
          <dl className="mt-4 grid grid-cols-2 gap-3 text-sm">
            <div className="rounded-xl bg-surface p-3"><dt className="text-muted">Open referrals</dt><dd className="text-lg font-bold text-ink">{dash.open}</dd></div>
            <div className="rounded-xl bg-surface p-3"><dt className="text-muted">Demos</dt><dd className="text-lg font-bold text-ink">{dash.demos}</dd></div>
            <div className="rounded-xl bg-surface p-3"><dt className="text-muted">On free trial</dt><dd className="text-lg font-bold text-ink">{dash.trials}</dd></div>
            <div className="rounded-xl bg-surface p-3"><dt className="text-muted">Closed or expired</dt><dd className="text-lg font-bold text-ink">{dash.lost}</dd></div>
          </dl>
        </section>
      </div>
    </div>
  );
}

const TABS = [
  { key: 'overview', label: 'Performance' },
  { key: 'leads', label: 'Referrals' },
  { key: 'commissions', label: 'Commissions' },
  { key: 'payouts', label: 'Payouts' },
];

export default function PartnerDashboard() {
  usePageMeta('/partners/dashboard');
  const navigate = useNavigate();
  const [data, setData] = useState(null);
  const [error, setError] = useState('');
  const [tab, setTab] = useState('overview');
  const [adding, setAdding] = useState(false);
  const [notice, setNotice] = useState('');
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [me, dash, leads, commissions, payouts] = await Promise.all([
        api.get('/me'), api.get('/dashboard'), api.get('/leads'), api.get('/commissions'), api.get('/payouts'),
      ]);
      setData({ me, dash, leads, commissions, payouts });
    } catch (err) {
      if (err.status === 401) navigate('/partners/login', { replace: true });
      else setError(err.message);
    } finally {
      setLoading(false);
    }
  }, [navigate]);

  useEffect(() => {
    load();
  }, [load]);

  const logout = async () => {
    await api.post('/auth/logout').catch(() => {});
    navigate('/partners/login', { replace: true });
  };

  if (!data) {
    return (
      <section className="bg-night surface-glow px-4 py-20 text-center">
        <h1 className="text-[30px] font-extrabold text-white">Partner dashboard</h1>
        {error ? (
          <div className="mx-auto mt-6 max-w-[520px] text-left">
            <Alert>{error}</Alert>
            <Button onClick={load} className="mt-4">Try again</Button>
          </div>
        ) : (
          <p className="mt-4 flex items-center justify-center gap-2 text-slate-300">
            <LoaderCircle className="size-5 animate-spin motion-reduce:animate-none" aria-hidden="true" />
            Loading your dashboard…
          </p>
        )}
      </section>
    );
  }

  const { me, dash, leads, commissions, payouts } = data;
  const unpaid = dash.money.pending + dash.money.approved;
  const payable = dash.money.approved - dash.money.deductions;
  const payoutSub =
    payable >= dash.minPayout
      ? `${rupees(payable)} ready to pay`
      : `${rupees(Math.max(payable, 0))} of ${rupees(dash.minPayout)} needed for a payout`;
  const conversion = dash.leads ? Math.round((dash.converted / dash.leads) * 100) : 0;

  return (
    <Container className="pt-10 pb-24">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <p className="text-sm font-semibold text-muted">Partner dashboard</p>
          <h1 className="text-[30px] leading-tight font-extrabold tracking-[-0.02em] text-ink sm:text-[36px]">Hello, {me.name.split(' ')[0]}</h1>
        </div>
        <div className="flex flex-wrap gap-2.5">
          <Button variant="outline" size="sm" onClick={load} disabled={loading} aria-label="Refresh">
            <RefreshCw className={cn('size-4', loading && 'animate-spin motion-reduce:animate-none')} aria-hidden="true" />
            Refresh
          </Button>
          <Button variant="outline" size="sm" onClick={logout}>
            <LogOut className="size-4" aria-hidden="true" />
            Sign out
          </Button>
        </div>
      </div>

      <div className="mt-6">
        <ReferralCard me={me} />
      </div>

      <div className="mt-6 grid grid-cols-2 gap-3 lg:grid-cols-5">
        <Stat icon={ClipboardList} label="Total referrals" value={dash.leads} sub={`${dash.open} in progress`} />
        <Stat icon={CircleCheck} label="Subscribed" value={dash.converted} sub={`${conversion}% of referrals`} tone="ok" />
        <Stat icon={BadgeIndianRupee} label="Earned" value={rupees(dash.money.earned)} sub="All commissions" />
        <Stat icon={Wallet} label="Pending payout" value={rupees(unpaid)} sub={payoutSub} tone="warn" />
        <Stat icon={Wallet} label="Paid to you" value={rupees(dash.money.paid)} sub={`${payouts.length} payout${payouts.length === 1 ? '' : 's'}`} tone="ok" />
      </div>

      {dash.money.deductions > 0 && (
        <div className="mt-6">
          <Alert>{`${rupees(dash.money.deductions)} of refunded commissions will be taken from your next payout.`}</Alert>
        </div>
      )}

      {notice && (
        <div className="mt-6">
          <Alert kind="ok">{notice}</Alert>
        </div>
      )}
      {error && (
        <div className="mt-6">
          <Alert>{error}</Alert>
        </div>
      )}

      <div className="mt-8 flex flex-wrap items-center justify-between gap-3">
        <div role="tablist" aria-label="Dashboard sections" className="flex max-w-full gap-1 overflow-x-auto rounded-2xl border border-line bg-white p-1">
          {TABS.map((t) => (
            <button
              key={t.key}
              type="button"
              role="tab"
              id={`tab-${t.key}`}
              aria-selected={tab === t.key}
              aria-controls="tab-panel"
              onClick={() => setTab(t.key)}
              className={cn('min-h-10 rounded-xl px-4 text-[15px] font-semibold whitespace-nowrap', tab === t.key ? 'bg-ink text-white' : 'text-body hover:bg-slate-50')}
            >
              {t.label}
            </button>
          ))}
        </div>
        {!adding && (
          <Button onClick={() => { setAdding(true); setNotice(''); setTab('leads'); }}>
            <Plus className="size-4" aria-hidden="true" />
            Refer a business
          </Button>
        )}
      </div>

      {adding && (
        <div className="mt-6">
          <LeadForm
            onCancel={() => setAdding(false)}
            onDone={(lead) => {
              setAdding(false);
              setNotice(`${lead.businessName} is added. Our team will contact the owner.`);
              setTab('leads');
              load();
            }}
          />
        </div>
      )}

      <div id="tab-panel" role="tabpanel" aria-labelledby={`tab-${tab}`} className="mt-6">
        {tab === 'overview' && <Performance dash={dash} />}
        {tab === 'leads' && <Leads leads={leads} onAdd={() => { setAdding(true); setNotice(''); }} />}
        {tab === 'commissions' && <Commissions rows={commissions} />}
        {tab === 'payouts' && <Payouts rows={payouts} />}
      </div>
    </Container>
  );
}
