import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { LoaderCircle, LogIn } from 'lucide-react';
import { api } from '@/lib/partnerApi';
import { usePageMeta } from '@/lib/usePageMeta';
import { Button } from '@/components/ui/Button';
import { Alert, AuthCard, Field } from '@/components/partners/FormKit';
import { errProps, inputCls } from '@/lib/formStyles';

const linkCls = 'font-semibold text-brand-strong underline underline-offset-2 hover:text-brand';

export default function PartnerLogin() {
  usePageMeta('/partners/login');
  const navigate = useNavigate();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const submit = async (e) => {
    e.preventDefault();
    if (busy) return;
    if (!email.trim() || !password) {
      setError('Enter your email and password.');
      return;
    }
    setBusy(true);
    setError('');
    try {
      await api.post('/auth/login', { email: email.trim(), password });
      navigate('/partners/dashboard', { replace: true });
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <AuthCard title="Partner login" lead="Sign in to see your referrals, commissions and payouts.">
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <Field id="pl-email" label="Email">
          <input {...errProps('pl-email', '')} type="email" autoComplete="username" inputMode="email" value={email}
            onChange={(e) => setEmail(e.target.value)} className={inputCls(false)} />
        </Field>
        <Field id="pl-password" label="Password">
          <input {...errProps('pl-password', '')} type="password" autoComplete="current-password" value={password}
            onChange={(e) => setPassword(e.target.value)} className={inputCls(false)} />
        </Field>
        <Alert>{error}</Alert>
        <Button type="submit" size="lg" disabled={busy} className="w-full font-bold">
          {busy ? <LoaderCircle className="size-[18px] animate-spin motion-reduce:animate-none" aria-hidden="true" /> : <LogIn className="size-[18px]" aria-hidden="true" />}
          {busy ? 'Signing in…' : 'Sign in'}
        </Button>
      </form>
      <div className="mt-6 flex flex-wrap justify-between gap-3 text-sm">
        <Link to="/partners/forgot" className={linkCls}>Forgot password?</Link>
        <Link to="/partners/apply" className={linkCls}>Not a partner yet? Apply</Link>
      </div>
    </AuthCard>
  );
}
