import { useState } from 'react';
import { Link } from 'react-router-dom';
import { LoaderCircle, Mail } from 'lucide-react';
import { api } from '@/lib/partnerApi';
import { usePageMeta } from '@/lib/usePageMeta';
import { Button } from '@/components/ui/Button';
import { Alert, AuthCard, Field } from '@/components/partners/FormKit';
import { errProps, inputCls } from '@/lib/formStyles';

export default function PartnerForgot() {
  usePageMeta('/partners/forgot');
  const [email, setEmail] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);

  const submit = async (e) => {
    e.preventDefault();
    if (busy) return;
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())) {
      setError('Enter the email address of your partner account.');
      return;
    }
    setBusy(true);
    setError('');
    try {
      await api.post('/auth/password/forgot', { email: email.trim() });
      setSent(true);
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <AuthCard title="Reset your password" lead="Enter your partner account's email. We send you a link to choose a new password.">
      {sent ? (
        <Alert kind="ok">If this email belongs to an approved partner, a reset link is on its way. It works for one hour.</Alert>
      ) : (
        <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
          <Field id="pf-email" label="Email" error={error}>
            <input {...errProps('pf-email', error)} type="email" autoComplete="email" inputMode="email" value={email}
              onChange={(e) => setEmail(e.target.value)} className={inputCls(error)} />
          </Field>
          <Button type="submit" size="lg" disabled={busy} className="w-full font-bold">
            {busy ? <LoaderCircle className="size-[18px] animate-spin motion-reduce:animate-none" aria-hidden="true" /> : <Mail className="size-[18px]" aria-hidden="true" />}
            {busy ? 'Sending…' : 'Send reset link'}
          </Button>
        </form>
      )}
      <p className="mt-6 text-sm">
        <Link to="/partners/login" className="font-semibold text-brand-strong underline underline-offset-2 hover:text-brand">Back to login</Link>
      </p>
    </AuthCard>
  );
}
