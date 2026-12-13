// Labels for the partner program (backend/internal/partners). Keep the
// keys in step with the server's lists.
import { money } from './format';

export const CATEGORY = {
  pharmacy: 'Pharmacy', grocery: 'Grocery', clothing: 'Clothing', footwear: 'Footwear', electronics: 'Electronics',
  cosmetics: 'Cosmetics', hardware: 'Hardware', stationery: 'Stationery', gifts: 'Gifts and toys', bakery: 'Bakery',
  sports: 'Sports', general: 'Other retail',
};

export const PARTNER_TYPE = {
  student: 'Students', professional: 'Working Professionals', freelancer: 'Freelancers', agency: 'Marketing Agencies',
  accountant: 'Accountants & CA Firms', consultant: 'Business Consultants', distributor: 'Distributors & Resellers',
  // No longer on the form; earlier applications have them.
  individual: 'Individual', it_reseller: 'IT dealer', other: 'Other',
};

export const EXPERIENCE = { none: 'None', lt1: '< 1 year', '1to3': '1-3 years', '3to5': '3-5 years', gt5: '5+ years' };

export const LEAD_STATUS = {
  new: 'New', contacted: 'Contacted', demo_scheduled: 'Demo scheduled', demo_done: 'Demo done', trial: 'Trial',
  subscribed: 'Subscribed', lost: 'Lost', rejected: 'Rejected', expired: 'Expired (no shop in 30 days)',
};

export const COMMISSION_STATUS = { pending: 'Pending check', approved: 'Approved', paid: 'Paid', cancelled: 'Cancelled' };

export const PAYOUT_METHOD = { upi: 'UPI', bank_transfer: 'Bank transfer', cheque: 'Cheque', cash: 'Cash', other: 'Other' };

export const options = (map, blank) => [...(blank ? [{ value: '', label: blank }] : []), ...Object.entries(map).map(([value, label]) => ({ value, label }))];

export const pct = (bp) => `${(bp / 100).toLocaleString('en-IN')}%`;

// tiersText: "Bronze 20%, Silver 25% from 10 customers, Gold 30% from 25".
export const tiersText = (tiers) =>
  tiers.map((t, i) => `${t.name} ${pct(t.percentBp)}${i ? ` from ${t.minCustomers} customer${t.minCustomers === 1 ? '' : 's'}` : ''}`).join(', ');

// ruleText: "Bronze 20%, Silver 25% from 10 customers, ... of each payment
// without 18% GST, for 12 months; approvable after 30 days".
export function ruleText(r) {
  if (!r) return 'No rule';
  const gst = r.gstBp ? ` without ${pct(r.gstBp)} GST` : '';
  const amount =
    r.kind === 'fixed'
      ? `${money(r.fixedMinor)} per payment`
      : r.tiers?.length
        ? `${tiersText(r.tiers)} of each payment${gst}`
        : `${pct(r.percentBp)} of each payment${gst}`;
  const which =
    { first: 'first payment only', first_n: `first ${r.maxPayments} payments`, every: 'every payment', months: `for ${r.months} month${r.months === 1 ? '' : 's'} from the first payment` }[
      r.payments
    ] || r.payments;
  return `${amount}, ${which}; approvable after ${r.holdDays} day${r.holdDays === 1 ? '' : 's'}`;
}
