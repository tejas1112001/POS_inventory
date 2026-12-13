import { useEffect, useRef, useState } from 'react';
import { ArrowLeft, CircleCheck, LoaderCircle, Mail, PhoneCall, Send, ShieldCheck } from 'lucide-react';
import { categories, experienceLevels, indianStates, partnerTypes } from '@/content/partners';
import { contact } from '@/content/site';
import { cn } from '@/lib/cn';
import { api } from '@/lib/partnerApi';
import { usePageMeta } from '@/lib/usePageMeta';
import { PageHero } from '@/components/layout/PageHero';
import { Button } from '@/components/ui/Button';
import { Container } from '@/components/ui/Heading';
import { IconTile } from '@/components/ui/IconTile';
import { Alert, Field } from '@/components/partners/FormKit';
import { errProps, inputCls, textareaCls } from '@/lib/formStyles';

const empty = {
  name: '', phone: '', email: '', city: '', state: '', partnerType: '', experience: '', company: '',
  categories: [], socialUrl: '', approach: '',
};

const mobile = (v) => v.replace(/[\s\-().]/g, '').replace(/^(\+?91|0)(?=\d{10}$)/, '');

const validators = {
  name: (v) => (v.trim().length >= 2 ? '' : 'Enter your full name.'),
  phone: (v) => (/^[6-9]\d{9}$/.test(mobile(v)) ? '' : 'Enter a 10-digit mobile number, like 98xxxxxxxx.'),
  email: (v) => (/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(v.trim()) ? '' : 'Enter an email address, like name@example.com.'),
  city: (v) => (v.trim().length >= 2 ? '' : 'Enter your city.'),
  state: (v) => (v ? '' : 'Choose your state.'),
  partnerType: (v) => (v ? '' : 'Choose the kind of partner you are.'),
  experience: (v) => (v ? '' : 'Choose your marketing experience.'),
  categories: (v) => (v.length ? '' : 'Choose at least one type of business you can reach.'),
  approach: (v) => (v.trim().length >= 10 ? '' : 'Tell us how you plan to reach businesses (at least 10 characters).'),
};

const after = [
  { icon: ShieldCheck, t: 'We review your application', d: 'Usually within 2 working days. We may call you to know you better.' },
  { icon: Mail, t: 'You get an email', d: 'Once approved, set your password and open your partner dashboard.' },
  { icon: PhoneCall, t: 'Start referring', d: 'Get your partner ID and referral link and add your first businesses.' },
];

const waitText = (s) => (s > 90 ? `${Math.ceil(s / 60)} minutes` : `${s} seconds`);

/** A 429 says how long to wait when the server does. */
const codeErrorText = (err) =>
  err.status === 429 && err.retryAfter ? `Please wait ${waitText(err.retryAfter)} before asking for another code.` : err.message;

/** Step 2: the applicant enters the 6-digit code we emailed. */
function CodeStep({ email, request, onSubmit, onResend, onBack }) {
  const [code, setCode] = useState('');
  const [error, setError] = useState('');
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState('');
  const [left, setLeft] = useState(0);
  const titleRef = useRef(null);
  const inputRef = useRef(null);

  useEffect(() => {
    titleRef.current?.focus();
  }, []);

  // Countdown to the next resend, worked out from the clock so it stays
  // right when the tab was in the background.
  useEffect(() => {
    const tick = () => setLeft(Math.max(0, Math.ceil((request.resendAt - Date.now()) / 1000)));
    tick();
    const t = setInterval(tick, 1000);
    return () => clearInterval(t);
  }, [request]);

  const fail = (msg) => {
    setNote('');
    setError(msg);
    requestAnimationFrame(() => inputRef.current?.focus());
  };

  const submit = async (e) => {
    e.preventDefault();
    if (busy) return;
    if (!/^\d{6}$/.test(code)) {
      fail('Enter the 6-digit code from the email.');
      return;
    }
    setBusy('submit');
    setError('');
    try {
      await onSubmit(code);
    } catch (err) {
      fail(err.fields?.code || err.message);
    } finally {
      setBusy('');
    }
  };

  const resend = async () => {
    if (busy || left > 0) return;
    setBusy('resend');
    setError('');
    setNote('');
    try {
      await onResend();
      setCode('');
      setNote('We sent a new code. Use the newest email; older codes do not work.');
    } catch (err) {
      fail(codeErrorText(err));
    } finally {
      setBusy('');
    }
  };

  return (
    <form noValidate onSubmit={submit} aria-busy={!!busy} className="flex flex-col gap-[18px]">
      <div>
        <h3 ref={titleRef} tabIndex={-1} className="text-lg font-extrabold text-ink outline-none">Check your email</h3>
        <p className="mt-1.5 text-[15px] leading-relaxed text-body">
          We sent a 6-digit code to <strong className="break-all text-ink">{email}</strong>. Enter it here to send your application. It works for{' '}
          {request.expiresMinutes} minutes. If you do not see it, check your spam folder.
        </p>
      </div>
      <Field id="pa-code" label="6-digit code" error={error}>
        <input {...errProps('pa-code', error)} ref={inputRef} type="text" inputMode="numeric" autoComplete="one-time-code" value={code}
          onChange={(e) => { setCode(e.target.value.replace(/\D/g, '').slice(0, 6)); setError(''); }}
          className={cn(inputCls(error), 'max-w-[240px] text-center text-xl font-bold tracking-[0.3em] sm:text-xl')} />
      </Field>
      <Alert kind="ok">{note}</Alert>
      <Button type="submit" size="lg" disabled={!!busy} className="w-full font-bold">
        {busy === 'submit' ? <LoaderCircle className="size-[18px] animate-spin motion-reduce:animate-none" aria-hidden="true" /> : <Send className="size-[18px]" aria-hidden="true" />}
        {busy === 'submit' ? 'Sending your application…' : 'Verify and submit'}
      </Button>
      <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-1 text-sm">
        <button type="button" onClick={onBack} disabled={!!busy} className={textBtnCls}>
          <ArrowLeft className="size-4" aria-hidden="true" />
          Change email or details
        </button>
        <button type="button" onClick={resend} disabled={!!busy || left > 0} className={textBtnCls}>
          {busy === 'resend' ? 'Sending…' : left > 0 ? `Send a new code in ${left}s` : 'Send a new code'}
        </button>
      </div>
    </form>
  );
}

const textBtnCls =
  'inline-flex min-h-11 cursor-pointer items-center gap-1.5 font-semibold text-brand-strong underline underline-offset-2 hover:text-brand disabled:cursor-default disabled:text-muted disabled:no-underline';

function ApplyForm() {
  const [v, setV] = useState(empty);
  const [errors, setErrors] = useState({});
  const [sending, setSending] = useState(false);
  const [formError, setFormError] = useState('');
  const [sent, setSent] = useState('');
  const [request, setRequest] = useState(null); // the emailed code's request
  const [codeStep, setCodeStep] = useState(false);
  const trapRef = useRef(null);
  const summaryRef = useRef(null);
  const sentRef = useRef(null);

  useEffect(() => {
    if (sent) sentRef.current?.focus();
  }, [sent]);

  const set = (k) => (e) => {
    const value = e.target.value;
    setV((o) => ({ ...o, [k]: value }));
    if (errors[k] && validators[k] && !validators[k](value)) setErrors((er) => ({ ...er, [k]: '' }));
  };
  const blur = (k) => () => validators[k] && setErrors((er) => ({ ...er, [k]: validators[k](v[k]) }));
  const toggleCat = (key) => {
    const next = v.categories.includes(key) ? v.categories.filter((c) => c !== key) : [...v.categories, key];
    setV((o) => ({ ...o, categories: next }));
    if (next.length) setErrors((er) => ({ ...er, categories: '' }));
  };

  const payload = () => ({ ...v, phone: mobile(v.phone), website: trapRef.current?.value ?? '' });

  const showErrors = (fields) => {
    setErrors(fields);
    requestAnimationFrame(() => summaryRef.current?.focus());
  };

  const sendCode = async () => {
    const r = await api.post('/apply/code', payload());
    const now = Date.now();
    setRequest({ ...r, email: v.email.trim().toLowerCase(), resendAt: now + r.resendSeconds * 1000, expiresAt: now + r.expiresMinutes * 60000 });
  };

  const submitCode = async (code) => {
    try {
      await api.post('/apply', { ...payload(), requestId: request.requestId, code });
      setSent(v.name.trim());
    } catch (err) {
      // A problem with the details, not the code: back to the form.
      if (err.fields && !err.fields.code) {
        setCodeStep(false);
        showErrors(err.fields);
        return;
      }
      throw err;
    }
  };

  const submit = async (e) => {
    e.preventDefault();
    if (sending) return;
    const next = Object.fromEntries(Object.entries(validators).map(([k, fn]) => [k, fn(v[k])]));
    setErrors(next);
    if (Object.values(next).some(Boolean)) {
      requestAnimationFrame(() => summaryRef.current?.focus());
      return;
    }
    setFormError('');
    // Back from the code step with the same email: the code still works.
    if (request && request.email === v.email.trim().toLowerCase() && Date.now() < request.expiresAt - 60000) {
      setCodeStep(true);
      return;
    }
    setSending(true);
    try {
      await sendCode();
      setCodeStep(true);
    } catch (err) {
      if (err.fields) showErrors(err.fields);
      else setFormError(codeErrorText(err));
    } finally {
      setSending(false);
    }
  };

  if (sent) {
    return (
      <div ref={sentRef} tabIndex={-1} role="status" className="rounded-2xl border border-emerald-200 bg-ok-soft p-6 text-ok-strong outline-none">
        <p className="flex items-center gap-2 text-lg font-bold">
          <CircleCheck className="size-5 shrink-0" aria-hidden="true" />
          Thank you, {sent}. Your application is received.
        </p>
        <p className="mt-2 text-[15px]">
          Your email is verified and we sent you a confirmation. Our team reviews it and gets back to you, usually within 2 working days.
        </p>
      </div>
    );
  }

  if (codeStep) {
    return <CodeStep email={v.email.trim()} request={request} onSubmit={submitCode} onResend={sendCode} onBack={() => setCodeStep(false)} />;
  }

  const failed = Object.entries(errors).filter(([, m]) => m);
  const id = (k) => `pa-${k}`;

  return (
    <form noValidate onSubmit={submit} className="relative" aria-busy={sending}>
      <div aria-hidden="true" className="absolute -left-[10000px] top-0 size-px overflow-hidden">
        <label>
          Website
          <input ref={trapRef} type="text" name="website" tabIndex={-1} autoComplete="off" defaultValue="" />
        </label>
      </div>

      {failed.length > 0 && (
        <div ref={summaryRef} tabIndex={-1} role="alert" className="mb-6 rounded-xl border border-red-200 bg-red-50 p-4 outline-none">
          <p className="font-bold text-red-800">Please fix {failed.length === 1 ? 'this' : 'these'}:</p>
          <ul className="mt-1.5 list-disc pl-5 text-sm text-red-800">
            {failed.map(([k, m]) => (
              <li key={k}>{m}</li>
            ))}
          </ul>
        </div>
      )}

      <fieldset>
        <legend className="mb-4 text-lg font-extrabold text-ink">About you</legend>
        <div className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,230px),1fr))] gap-[18px]">
          <Field id={id('name')} label="Full name" error={errors.name}>
            <input {...errProps(id('name'), errors.name)} type="text" autoComplete="name" maxLength={120} value={v.name}
              onChange={set('name')} onBlur={blur('name')} placeholder="Asha Patil" className={inputCls(errors.name)} />
          </Field>
          <Field id={id('phone')} label="Mobile number" error={errors.phone}>
            <input {...errProps(id('phone'), errors.phone)} type="tel" inputMode="tel" autoComplete="tel-national" maxLength={20}
              value={v.phone} onChange={set('phone')} onBlur={blur('phone')} placeholder="98XXXXXXXX" className={inputCls(errors.phone)} />
          </Field>
          <Field id={id('email')} label="Email" error={errors.email}>
            <input {...errProps(id('email'), errors.email)} type="email" inputMode="email" autoComplete="email" maxLength={254}
              value={v.email} onChange={set('email')} onBlur={blur('email')} placeholder="asha@example.com" className={inputCls(errors.email)} />
          </Field>
          <Field id={id('city')} label="City" error={errors.city}>
            <input {...errProps(id('city'), errors.city)} type="text" autoComplete="address-level2" maxLength={80} value={v.city}
              onChange={set('city')} onBlur={blur('city')} placeholder="Pune" className={inputCls(errors.city)} />
          </Field>
          <Field id={id('state')} label="State" error={errors.state}>
            <select {...errProps(id('state'), errors.state)} value={v.state} onChange={set('state')} onBlur={blur('state')} className={inputCls(errors.state)}>
              <option value="">Choose a state</option>
              {indianStates.map((s) => (
                <option key={s}>{s}</option>
              ))}
            </select>
          </Field>
        </div>
      </fieldset>

      <fieldset className="mt-8">
        <legend className="mb-4 text-lg font-extrabold text-ink">Your work</legend>
        <div className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,230px),1fr))] gap-[18px]">
          <Field id={id('partnerType')} label="Partner type" error={errors.partnerType}>
            <select {...errProps(id('partnerType'), errors.partnerType)} value={v.partnerType} onChange={set('partnerType')} onBlur={blur('partnerType')}
              className={inputCls(errors.partnerType)}>
              <option value="">Choose one</option>
              {partnerTypes.map((t) => (
                <option key={t.value} value={t.value}>{t.label}</option>
              ))}
            </select>
          </Field>
          <Field id={id('experience')} label="Marketing experience" error={errors.experience}>
            <select {...errProps(id('experience'), errors.experience)} value={v.experience} onChange={set('experience')} onBlur={blur('experience')}
              className={inputCls(errors.experience)}>
              <option value="">Choose one</option>
              {experienceLevels.map((t) => (
                <option key={t.value} value={t.value}>{t.label}</option>
              ))}
            </select>
          </Field>
          <Field id={id('company')} label="Company or agency" hint="(optional)" error={errors.company}>
            <input {...errProps(id('company'), errors.company)} type="text" autoComplete="organization" maxLength={120} value={v.company}
              onChange={set('company')} className={inputCls(errors.company)} />
          </Field>
          <Field id={id('socialUrl')} label="Social media profile" hint="(optional)" error={errors.socialUrl}>
            <input {...errProps(id('socialUrl'), errors.socialUrl)} type="url" inputMode="url" maxLength={300} value={v.socialUrl}
              onChange={set('socialUrl')} placeholder="instagram.com/yourname" className={inputCls(errors.socialUrl)} />
          </Field>
        </div>
      </fieldset>

      <fieldset className="mt-8" aria-describedby={errors.categories ? 'pa-cat-err' : undefined}>
        <legend className="mb-1 text-lg font-extrabold text-ink">Businesses you can approach</legend>
        <p className="mb-3.5 text-sm text-muted">Choose all that apply.</p>
        <div className="flex flex-wrap gap-2.5">
          {categories.map((c) => {
            const on = v.categories.includes(c.key);
            return (
              <label
                key={c.key}
                className={cn(
                  'inline-flex min-h-11 cursor-pointer items-center gap-2 rounded-full border px-4 text-[15px] font-semibold transition-colors',
                  'has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-blue-500',
                  on ? 'border-brand bg-brand text-white' : 'border-slate-300 bg-white text-ink hover:border-slate-400',
                )}
              >
                <input type="checkbox" checked={on} onChange={() => toggleCat(c.key)} className="sr-only" />
                <c.icon className="size-4" aria-hidden="true" />
                {c.name}
              </label>
            );
          })}
        </div>
        {errors.categories && (
          <p id="pa-cat-err" className="mt-2 text-sm text-red-700">
            {errors.categories}
          </p>
        )}
      </fieldset>

      <Field id={id('approach')} label="How will you reach businesses?" error={errors.approach} className="mt-8">
        <textarea {...errProps(id('approach'), errors.approach)} maxLength={2000} value={v.approach} onChange={set('approach')} onBlur={blur('approach')}
          placeholder="For example: I visit pharmacies in Pune every week as a medical representative, and I run a WhatsApp group for shop owners."
          className={textareaCls(errors.approach)} />
      </Field>

      <div className="mt-6">
        <Alert>{formError}</Alert>
      </div>

      <p className="mt-6 text-sm leading-relaxed text-muted">
        We use these details only to review your application and contact you. Read our{' '}
        <a href="/privacy" target="_blank" rel="noopener" className="font-semibold text-brand-strong underline underline-offset-2 hover:text-brand">
          Privacy Policy
        </a>
        .
      </p>
      <Button type="submit" size="lg" disabled={sending} className="mt-[18px] w-full font-bold">
        {sending ? <LoaderCircle className="size-[18px] animate-spin motion-reduce:animate-none" aria-hidden="true" /> : <Mail className="size-[18px]" aria-hidden="true" />}
        {sending ? 'Sending the code…' : 'Continue'}
      </Button>
      <p className="mt-3 text-center text-sm text-muted">Next, we email you a code to verify your address.</p>
    </form>
  );
}

export default function PartnerApply() {
  usePageMeta('/partners/apply');
  return (
    <>
      <PageHero title="Apply to become a MintoBill partner" lead="Tell us about yourself and the businesses you know. It takes about two minutes." />
      <Container className="flex flex-wrap items-start gap-6 pt-12 pb-24">
        <section aria-labelledby="apply-form-title" className="min-w-0 flex-[3_1_560px] rounded-3xl border border-line bg-white p-6 shadow-[0_24px_60px_rgba(18,59,69,.08)] sm:p-9">
          <h2 id="apply-form-title" className="mb-6 text-[26px] font-extrabold tracking-[-0.02em] text-ink">Partner application</h2>
          <ApplyForm />
        </section>
        <aside aria-labelledby="after-title" className="flex min-w-0 flex-[2_1_300px] flex-col gap-4">
          <h2 id="after-title" className="text-xl font-extrabold text-ink">What happens next</h2>
          {after.map((s) => (
            <div key={s.t} className="flex gap-3.5 rounded-[20px] border border-line bg-white p-5">
              <IconTile icon={s.icon} size="sm" />
              <div>
                <h3 className="font-bold text-ink">{s.t}</h3>
                <p className="mt-1 text-[15px] leading-relaxed text-body">{s.d}</p>
              </div>
            </div>
          ))}
          <p className="rounded-[20px] bg-surface p-5 text-[15px] text-body">
            Questions? Call or WhatsApp <strong className="text-ink">{contact.phone}</strong> or write to{' '}
            <strong className="text-ink">{contact.email}</strong>.
          </p>
        </aside>
      </Container>
    </>
  );
}
