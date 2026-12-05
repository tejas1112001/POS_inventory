import { TextField } from '@/components/kit/Form';
import { useShopSettings } from '@/hooks/useShopSettings';
import { CUSTOMER_PHONE_HINT, customerPhoneProblem, SUPPLIER_PHONE_HINT, supplierPhoneProblem } from '@/lib/phone';

// PhoneField: a customer's or supplier's phone number, required (lib/phone).
// The shop's walk-in customer needs none: when the settings cannot be read
// (a role without that permission), a saved record without a phone is
// left to the server, which knows.
export default function PhoneField({ kind, row = {} }) {
  const { settings } = useShopSettings();
  const walkIn =
    kind === 'customer' && !!row.id && (settings ? String(settings.defaultCustomerId ?? '') === String(row.id) : !row.phone);
  const problem = kind === 'customer' ? customerPhoneProblem : supplierPhoneProblem;
  return (
    <TextField
      name="phone"
      label="Phone"
      type="tel"
      inputMode="tel"
      maxLength={40}
      autoComplete="off"
      required={!walkIn}
      hint={walkIn ? 'Optional for the walk-in customer.' : kind === 'customer' ? CUSTOMER_PHONE_HINT : SUPPLIER_PHONE_HINT}
      rules={{ validate: (v) => (walkIn && !String(v ?? '').trim()) || !problem(v) || problem(v) }}
    />
  );
}
