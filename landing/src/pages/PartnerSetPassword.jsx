import { useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { KeyRound, LoaderCircle } from 'lucide-react';
import { api } from '@/lib/partnerApi';
import { usePageMeta } from '@/lib/usePageMeta';
import { Button } from '@/components/ui/Button';
import { Alert, AuthCard, Field } from '@/components/partners/FormKit';
import { errProps, inputCls } from '@/lib/formStyles';

// The emailed link is /partners/set-password#token=...: the token is in the
// fragment, so it never reaches server logs. It is read once and removed
// from the address bar.
export default function PartnerSetPassword() {
  usePageMeta('/partners/set-password');
  const navigate = useNavigate();
  const [token, setToken] = useState(null);
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [errors, setErrors] = useState({});
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const t = new URLSearchParams(window.location.hash.slice(1)).get('token') || '';
    setToken(t);
    if (t) window.history.replaceState(null, '', window.location.pathname);
  }, []);

  const submit = async (e) => {
    e.preventDefault();
    if (busy) return;
    const next = {
      password: password.length >= 10 ? '' : 'Use at least 10 characters.',
      confirm: confirm === password ? '' : 'The two passwords do not match.',
    };
    setErrors(next);
    if (next.password || next.confirm) return;
    setBusy(true);
    setError('');
    try {
      await api.post('/auth/password/setup', { token, password });
      navigate('/partners/dashboard', { replace: true });
    } catch (err) {
      if (err.fields?.password) setErrors({ password: err.fields.password });
      else setError(err.fields?.token || err.message);
    } finally {
      setBusy(false);
    }
  };

  if (token === '') {
    return (
      <AuthCard title="Set your password">
        <Alert>This link is not complete. Open the link from your email again, or ask for a new one.</Alert>
        <p className="mt-6 text-sm">
          <Link to="/partners/forgot" className="font-semibold text-brand-strong underline underline-offset-2 hover:text-brand">Send me a new link</Link>
        </p>
      </AuthCard>
    );
  }

  return (
    <AuthCard title="Set your password" lead="Choose a password for your partner account. Use at least 10 characters; a short sentence works well.">
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <Field id="ps-password" label="New password" error={errors.password}>
          <input {...errProps('ps-password', errors.password)} type="password" autoComplete="new-password" value={password}
            onChange={(e) => setPassword(e.target.value)} className={inputCls(errors.password)} />
        </Field>
        <Field id="ps-confirm" label="Type it again" error={errors.confirm}>
          <input {...errProps('ps-confirm', errors.confirm)} type="password" autoComplete="new-password" value={confirm}
            onChange={(e) => setConfirm(e.target.value)} className={inputCls(errors.confirm)} />
        </Field>
        <Alert>{error}</Alert>
        <Button type="submit" size="lg" disabled={busy || token === null} className="w-full font-bold">
          {busy ? <LoaderCircle className="size-[18px] animate-spin motion-reduce:animate-none" aria-hidden="true" /> : <KeyRound className="size-[18px]" aria-hidden="true" />}
          {busy ? 'Saving…' : 'Save and open my dashboard'}
        </Button>
      </form>
      {error && (
        <p className="mt-6 text-sm">
          <Link to="/partners/forgot" className="font-semibold text-brand-strong underline underline-offset-2 hover:text-brand">Send me a new link</Link>
        </p>
      )}
    </AuthCard>
  );
}
