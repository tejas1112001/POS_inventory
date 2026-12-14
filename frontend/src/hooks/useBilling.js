import { useEffect, useRef, useState } from 'react';
import { api } from '@/services/api';
import { failText, safeUrl } from '@/lib/billing';
import { loadRazorpay, openPayment } from '@/lib/razorpay';

const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const confirmPayment = () => api.post('/api/billing/confirm', {}, { quiet: true }).then((r) => r?.state);

// The plan to pay for after the reload that allows the popup (lib/razorpay.js).
const RESUME_KEY = 'billing-resume-plan';
// Stands for "pay the overdue renewal" in place of a plan.
const OVERDUE = { code: '@overdue', name: 'Overdue payment' };

// Sent on window after a payment, so the banners are read again.
export const BILLING_CHANGED = 'billing-changed';

export const isOverdue = (sub) => ['past_due', 'grace'].includes(sub?.status);

const NOTES = {
  active: 'Payment received. Your plan is active.',
  scheduled: 'Payment is set up. Your plan starts when the trial ends, and the first payment is taken then.',
  waiting: 'We are still waiting for the payment to be confirmed. We check again automatically within an hour. Do not pay again.',
};

// useBilling loads the shop's subscription and runs the payment: the
// provider's popup, then the server asks the provider itself. Used by the
// Billing page and by the first-payment page (PayFirst.jsx). payState is
// '' or a key of NOTES, note its sentence.
export default function useBilling(canManage) {
  const [sub, setSub] = useState(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState('');
  const [payState, setPayState] = useState('');
  const started = useRef(false);

  const load = () =>
    api
      .get('/api/billing/subscription', { quiet: true })
      .then((s) => {
        setSub(s);
        return s;
      })
      .catch((err) => setError(err.message));

  // checkPayment asks the server until it has an answer from the provider.
  // The money can take a few seconds to be confirmed after the popup closes.
  const checkPayment = async () => {
    for (let i = 0; i < 8; i++) {
      if (i > 0) await wait(2500);
      const state = await confirmPayment().catch(() => 'waiting');
      if (state && state !== 'waiting') return state;
    }
    return 'waiting';
  };

  const checkout = async (plan, resumed = false) => {
    setBusy(plan.code);
    setError('');
    setPayState('');
    try {
      const res =
        plan.code === OVERDUE.code
          ? await api.post('/api/billing/update-card', {}, { quiet: true })
          : await api.post('/api/billing/checkout', { planCode: plan.code }, { quiet: true });
      if (!res?.keyId) {
        const url = safeUrl(res?.url);
        if (!url) throw new Error('The payment page could not be opened.');
        window.location.assign(url);
        return;
      }
      let Razorpay;
      try {
        Razorpay = await loadRazorpay();
      } catch {
        if (resumed) throw new Error('The payment window could not be opened. Check your internet connection or ad blocker and try again.');
        sessionStorage.setItem(RESUME_KEY, plan.code);
        window.location.assign('/billing');
        return;
      }
      const result = await openPayment(Razorpay, { ...res, description: plan.name });
      // Closed can still mean paid (for example in a bank app), so ask once.
      const state = result === 'paid' ? await checkPayment() : await confirmPayment().catch(() => 'waiting');
      if (result === 'paid' || state !== 'waiting') setPayState(state);
      await load();
      if (state !== 'waiting') window.dispatchEvent(new Event(BILLING_CHANGED));
      setBusy('');
    } catch (err) {
      setError(failText(err));
      if (err.code === 'INVALID_STATE') await load(); // an earlier payment was found
      setBusy('');
    }
  };

  // On opening: finish a checkout that needed the reload, and find a
  // payment that was made but not recorded yet.
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    (async () => {
      const s = await load();
      if (!s || !canManage || !(s.canSubscribe || s.canUpdateCard)) return;
      const code = sessionStorage.getItem(RESUME_KEY);
      sessionStorage.removeItem(RESUME_KEY);
      const plan = code === OVERDUE.code ? s.canUpdateCard && OVERDUE : s.canSubscribe && s.plans?.find((p) => p.code === code);
      if (plan) {
        await checkout(plan, true);
      } else if (s.subscribed) {
        const state = await confirmPayment().catch(() => 'waiting');
        if (state !== 'waiting') {
          setPayState(state);
          await load();
          window.dispatchEvent(new Event(BILLING_CHANGED));
        }
      }
    })();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // payOverdue pays a failed renewal: with another card while the provider
  // still retries it, else by starting the same plan again.
  const payOverdue = () => {
    const plan = sub?.canUpdateCard ? OVERDUE : sub?.plans?.find((p) => p.code === sub.plan?.code);
    if (plan) checkout(plan);
  };

  return { payOverdue, sub, error, setError, busy, setBusy, payState, note: payState ? NOTES[payState] || NOTES.waiting : '', load, checkout };
}
