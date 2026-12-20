import { useCallback, useEffect, useMemo, useState } from 'react';
import { api } from '@/services/api';
import { takesMoney } from '@/lib/payments';

// The shop's payment methods (GET /api/payment-methods, in the shop's
// order), loaded once and shared. The payment windows call reload when they
// open, so a change in Settings reaches a till without a page reload. If
// the list cannot load, the last one is used, or cash alone; the server
// checks the method of every sale anyway.
const CASH_ONLY = [{ id: 0, code: 'cash', name: 'Cash', icon: 'cash', active: true, askReference: false, builtIn: true }];

let cached = null;
let inflight = null;
const listeners = new Set();

export function setPaymentMethods(list) {
  cached = list;
  listeners.forEach((fn) => fn(list));
}

function load() {
  if (!inflight) {
    inflight = api
      .get('/api/payment-methods', { quiet: true })
      .then((list) => setPaymentMethods(list))
      .finally(() => {
        inflight = null;
      });
  }
  return inflight;
}

export function usePaymentMethods() {
  const [methods, setMethods] = useState(cached);
  const [error, setError] = useState(null);
  const reload = useCallback(() => {
    setError(null);
    return load().catch(setError);
  }, []);
  useEffect(() => {
    listeners.add(setMethods);
    if (cached) setMethods(cached);
    else reload();
    return () => listeners.delete(setMethods);
  }, [reload]);
  // active: what the till offers. money: those that can pay dues.
  const active = useMemo(() => (methods || CASH_ONLY).filter((m) => m.active), [methods]);
  const money = useMemo(() => active.filter(takesMoney), [active]);
  return { methods, active, money, error, reload };
}
