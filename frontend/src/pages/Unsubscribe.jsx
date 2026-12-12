import { useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { CheckCircle2, Loader2, MailX } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { api } from '@/services/api';

// Unsubscribe is where a customer lands from the link in a shop's
// campaign email. Opening the page changes nothing (mail scanners open
// links); the button unsubscribes.
export default function Unsubscribe() {
  const [params] = useSearchParams();
  const token = params.get('t') || '';
  const [info, setInfo] = useState(null);
  const [state, setState] = useState(token ? 'loading' : 'invalid');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const meta = document.createElement('meta');
    meta.name = 'robots';
    meta.content = 'noindex';
    document.head.appendChild(meta);
    return () => meta.remove();
  }, []);

  useEffect(() => {
    if (!token) return;
    api
      .get(`/api/public/unsubscribe?t=${encodeURIComponent(token)}`, { quiet: true })
      .then((r) => {
        setInfo(r);
        setState(r.unsubscribed ? 'done' : 'ask');
      })
      .catch(() => setState('invalid'));
  }, [token]);

  const unsubscribe = async () => {
    setBusy(true);
    try {
      const r = await api.post(`/api/public/unsubscribe?t=${encodeURIComponent(token)}`, {}, { quiet: true });
      setInfo(r);
      setState('done');
    } catch {
      setState('error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <main className="flex min-h-dvh items-center justify-center bg-background p-4">
      <div className="w-full max-w-md rounded-2xl border bg-card p-6 text-center shadow-xs">
        {state === 'loading' && <Loader2 className="mx-auto size-6 animate-spin text-muted-foreground" aria-label="Loading" />}
        {state === 'invalid' && (
          <>
            <MailX className="mx-auto mb-3 size-8 text-muted-foreground" aria-hidden="true" />
            <h1 className="text-lg font-bold">This link does not work</h1>
            <p className="mt-2 text-sm text-muted-foreground">Open the unsubscribe link from the latest email again, or reply to the email and ask the shop.</p>
          </>
        )}
        {state === 'ask' && (
          <>
            <MailX className="mx-auto mb-3 size-8 text-primary" aria-hidden="true" />
            <h1 className="text-lg font-bold">Stop offers from {info?.shop}?</h1>
            <p className="mt-2 text-sm text-muted-foreground">
              {info?.email} will no longer get offers and greetings by email from {info?.shop}. Receipts for your purchases still come as usual.
            </p>
            <Button type="button" className="mt-5 h-11 w-full" disabled={busy} onClick={unsubscribe}>
              {busy && <Loader2 className="size-4 animate-spin" />}
              Unsubscribe
            </Button>
          </>
        )}
        {state === 'done' && (
          <>
            <CheckCircle2 className="mx-auto mb-3 size-8 text-success" aria-hidden="true" />
            <h1 className="text-lg font-bold">You are unsubscribed</h1>
            <p className="mt-2 text-sm text-muted-foreground">
              {info?.shop} will not send offers to {info?.email} any more. If you change your mind, tell the shop at your next visit.
            </p>
          </>
        )}
        {state === 'error' && (
          <>
            <h1 className="text-lg font-bold">Something went wrong</h1>
            <p className="mt-2 text-sm text-muted-foreground">Please try again in a minute.</p>
            <Button type="button" variant="outline" className="mt-4" onClick={() => setState('ask')}>
              Try again
            </Button>
          </>
        )}
      </div>
    </main>
  );
}
