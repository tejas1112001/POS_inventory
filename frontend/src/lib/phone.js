// Phone number rules for customers and suppliers; the server applies the
// same rules (backend internal/catalog/phone.go).
//   - Customer: required, a 10-digit Indian mobile number (6 to 9 first).
//     A +91, 91 or 0 prefix, spaces, dashes, dots and brackets are fine;
//     it is saved as the 10 digits. The walk-in customer needs none.
//   - Supplier: required, 10 to 15 digits (landlines with their STD code
//     too), saved as typed.

export const CUSTOMER_PHONE_HINT = '10-digit mobile number, such as 98765 43210.';
export const SUPPLIER_PHONE_HINT = '10 to 15 digits; a landline with its STD code is fine.';

const strip = (v) => String(v ?? '').replace(/[\s\-.()\u00a0]/g, '');

// customerMobile is the 10 digits of a customer's phone, or '' when it is
// not a valid Indian mobile number.
export function customerMobile(v) {
  let d = strip(v).trim();
  if (d.startsWith('+91')) d = d.slice(3);
  else if (d.length === 12 && d.startsWith('91')) d = d.slice(2);
  else if (d.length === 11 && d.startsWith('0')) d = d.slice(1);
  return /^[6-9][0-9]{9}$/.test(d) ? d : '';
}

// customerPhoneProblem is the message for a customer's phone, or ''.
export function customerPhoneProblem(v) {
  if (!String(v ?? '').trim()) return 'Phone number is required.';
  return customerMobile(v) ? '' : 'Enter a 10-digit mobile number, such as 98765 43210.';
}

// supplierPhoneProblem is the message for a supplier's phone, or ''.
export function supplierPhoneProblem(v) {
  const s = String(v ?? '').trim();
  if (!s) return 'Phone number is required.';
  const digits = (s.match(/[0-9]/g) || []).length;
  if (s.length > 40 || !/^\+?[0-9 ().-]+$/.test(s) || digits < 10 || digits > 15) {
    return 'Enter a phone number of 10 to 15 digits, such as 98765 43210 or 020 2345 6789.';
  }
  return '';
}
