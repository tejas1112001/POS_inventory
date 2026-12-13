import { useCallback, useEffect, useRef, useState } from 'react';
import { ArrowLeft, ChevronDown, CircleCheck, LoaderCircle, Mail, PhoneCall, Send, ShieldCheck } from 'lucide-react';
import { experienceLevels, indianStates, partnerTypes } from '@/content/partners';
import { contact } from '@/content/site';
import { cn } from '@/lib/cn';
import { api } from '@/lib/partnerApi';
import { usePageMeta } from '@/lib/usePageMeta';
import { PageHero } from '@/components/layout/PageHero';
import { Button } from '@/components/ui/Button';
import { Container } from '@/components/ui/Heading';
import { IconTile } from '@/components/ui/IconTile';
import { CategorySelect } from '@/components/partners/CategorySelect';
import { Alert, Field } from '@/components/partners/FormKit';
import { errProps, inputCls } from '@/lib/formStyles';

const empty = {
  name: '', phone: '', email: '', city: '', state: '', partnerType: '', experience: '', company: '',
  categories: [], socialUrl: '',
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

/** A native select with our own arrow, the same on every phone. */
function Select({ bad, children, ...props }) {
  return (
    <div className="relative">
      <select {...props} className={cn(inputCls(bad), 'cursor-pointer appearance-none truncate pr-10')}>
        {children}
      </select>
      <ChevronDown className="pointer-events-none absolute top-1/2 right-3.5 size-[18px] -translate-y-1/2 text-ink" aria-hidden="true" />
    </div>
  );
}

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
  const setCategories = (next) => {
    setV((o) => ({ ...o, categories: next }));
    if (next.length) setErrors((er) => ({ ...er, categories: '' }));
  };
  const checkCategories = useCallback(() => setErrors((er) => ({ ...er, categories: validators.categories(v.categories) })), [v.categories]);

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
        <div className="grid grid-cols-12 gap-x-3 gap-y-4 sm:gap-[18px]">
          <Field id={id('name')} label="Full name" error={errors.name} className="col-span-12 sm:col-span-6">
            <input {...errProps(id('name'), errors.name)} type="text" autoComplete="name" maxLength={120} value={v.name}
              onChange={set('name')} onBlur={blur('name')} placeholder="Asha Patil" className={inputCls(errors.name)} />
          </Field>
          <Field id={id('phone')} label="Mobile number" error={errors.phone} className="col-span-12 sm:col-span-6">
            <input {...errProps(id('phone'), errors.phone)} type="tel" inputMode="tel" autoComplete="tel-national" maxLength={20}
              value={v.phone} onChange={set('phone')} onBlur={blur('phone')} placeholder="98XXXXXXXX" className={inputCls(errors.phone)} />
          </Field>
          <Field id={id('email')} label="Email" error={errors.email} className="col-span-12 sm:col-span-4">
            <input {...errProps(id('email'), errors.email)} type="email" inputMode="email" autoComplete="email" maxLength={254}
              value={v.email} onChange={set('email')} onBlur={blur('email')} placeholder="asha@example.com" className={inputCls(errors.email)} />
          </Field>
          <Field id={id('city')} label="City" error={errors.city} className="col-span-5 sm:col-span-4">
            <input {...errProps(id('city'), errors.city)} type="text" autoComplete="address-level2" maxLength={80} value={v.city}
              onChange={set('city')} onBlur={blur('city')} placeholder="Pune" className={inputCls(errors.city)} />
          </Field>
          <Field id={id('state')} label="State" error={errors.state} className="col-span-7 sm:col-span-4">
            <Select {...errProps(id('state'), errors.state)} value={v.state} onChange={set('state')} onBlur={blur('state')} bad={errors.state}>
              <option value="">Choose</option>
              {indianStates.map((s) => (
                <option key={s}>{s}</option>
              ))}
            </Select>
          </Field>
        </div>
      </fieldset>

      <fieldset className="mt-7 border-t border-line pt-6 sm:mt-8 sm:pt-7">
        <legend className="float-left mb-4 w-full text-lg font-extrabold text-ink">Your work</legend>
        <div className="clear-both grid grid-cols-6 gap-x-3 gap-y-4 sm:gap-[18px]">
          <Field id={id('partnerType')} label="Partner type" error={errors.partnerType} className="col-span-6 sm:col-span-3">
            <Select {...errProps(id('partnerType'), errors.partnerType)} value={v.partnerType} onChange={set('partnerType')} onBlur={blur('partnerType')}
              bad={errors.partnerType}>
              <option value="">Choose one</option>
              {partnerTypes.map((t) => (
                <option key={t.value} value={t.value}>{t.label}</option>
              ))}
            </Select>
          </Field>
          <Field id={id('experience')} label="Marketing experience" error={errors.experience} className="col-span-6 sm:col-span-3">
            <Select {...errProps(id('experience'), errors.experience)} value={v.experience} onChange={set('experience')} onBlur={blur('experience')}
              bad={errors.experience}>
              <option value="">Choose one</option>
              {experienceLevels.map((t) => (
                <option key={t.value} value={t.value}>{t.label}</option>
              ))}
            </Select>
          </Field>
          <CategorySelect id={id('categories')} label="Businesses you can approach" value={v.categories} onChange={setCategories} onClose={checkCategories}
            error={errors.categories} className="col-span-6" />
          <Field id={id('company')} label="Company or agency" hint="(optional)" error={errors.company} className="col-span-6 sm:col-span-3">
            <input {...errProps(id('company'), errors.company)} type="text" autoComplete="organization" maxLength={120} value={v.company}
              onChange={set('company')} className={inputCls(errors.company)} />
          </Field>
          <Field id={id('socialUrl')} label="Social media profile" hint="(optional)" error={errors.socialUrl} className="col-span-6 sm:col-span-3">
            <input {...errProps(id('socialUrl'), errors.socialUrl)} type="url" inputMode="url" maxLength={300} value={v.socialUrl}
              onChange={set('socialUrl')} placeholder="instagram.com/yourname" className={inputCls(errors.socialUrl)} />
          </Field>
        </div>
      </fieldset>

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
      <Container className="flex flex-wrap items-start gap-6 pt-6 pb-16 sm:pt-12 sm:pb-24">
        <section aria-labelledby="apply-form-title" className="min-w-0 flex-[3_1_560px] rounded-3xl border border-line bg-white p-5 shadow-[0_24px_60px_rgba(18,59,69,.08)] sm:p-9">
          <h2 id="apply-form-title" className="mb-5 text-2xl font-extrabold tracking-[-0.02em] text-ink sm:mb-6 sm:text-[26px]">Partner application</h2>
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
