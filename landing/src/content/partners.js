// Copy and choices for the marketing partner program (/partners).
// Every feature named here exists in MintoBill today; keep it that way.
// Category keys match backend/internal/partners (Categories) and the
// console's lib/partners.js.
// The commission terms below (commissionTiers, commissionTerms, FAQs)
// match the default rule seeded in backend migration 00018 and changed in
// 00022 (launch terms, 2026-12-12; no GST deduction, 2026-12-15). If the team changes the default rule in the console, change
// them here too. Each partner sees the rule that applies to them in the
// dashboard.

import {
  BadgeIndianRupee,
  BellRing,
  BookOpen,
  CakeSlice,
  ChartColumn,
  ClipboardList,
  Dumbbell,
  Footprints,
  Gift,
  Hammer,
  HandCoins,
  Handshake,
  LayoutDashboard,
  Link2,
  MonitorPlay,
  Package,
  Percent,
  Pill,
  ReceiptText,
  ScanBarcode,
  ShieldCheck,
  Shirt,
  ShoppingBasket,
  Smartphone,
  Sparkles,
  Store,
  UserPlus,
  Users,
  Wallet,
} from 'lucide-react';

export const partnerHero = {
  title: 'Grow Your Network. Earn Rewards with MintoBill.',
  lead: 'Introduce shop owners you know to MintoBill, the GST billing and stock software built for Indian retail. We give the demo and set up the shop. You earn a commission when the shop pays for its subscription.',
  points: ['No fee to join', 'Your own partner ID and referral link', 'Track every referral in your dashboard'],
};

// What MintoBill does (only features that ship today).
export const productFeatures = [
  { icon: ReceiptText, title: 'GST billing', body: 'CGST and SGST, or IGST for other states, worked out on every bill. Print, PDF or email the invoice.' },
  { icon: ScanBarcode, title: 'Fast checkout', body: 'Search or scan a barcode, pick the size or colour, hold a bill and take cash, UPI and card on one bill.' },
  { icon: Package, title: 'Live stock', body: 'Stock for each store, a full history of every change, purchases from suppliers, stock counts and low-stock alerts.' },
  { icon: HandCoins, title: 'Customer credit', body: 'Sell on credit with a limit for each customer, record part payments and share statements.' },
  { icon: ChartColumn, title: 'Reports and GST returns', body: 'Sales, purchase, stock and GST return reports, ready to download as Excel for the accountant.' },
  { icon: Store, title: 'Online catalogue', body: 'Each shop gets its own web address that shows its products and prices to customers.' },
  { icon: Users, title: 'Staff and stores', body: 'Separate logins with roles for owners, managers and cashiers, and more than one store.' },
  { icon: ShieldCheck, title: 'Nothing to install', body: 'Runs in the browser, and each shop\'s data is kept separate and private.' },
];

// Business categories a partner can approach.
export const categories = [
  {
    key: 'pharmacy',
    name: 'Pharmacy and medical',
    icon: Pill,
    tint: 'bg-green-100 text-green-800',
    short: 'Batches, expiry and MRP',
    problems: ['Expired medicine found on the shelf', 'Batches are hard to track', 'Selling above MRP by mistake'],
    solutions: ['Batch and expiry recorded on every purchase', 'The batch that expires first is sold first', 'Expired batches blocked at the counter', 'Price checked against MRP on every bill', 'Sell by strip or by tablet'],
    note: 'Prescription and scheduled-drug registers are not part of MintoBill yet.',
  },
  {
    key: 'grocery',
    name: 'Grocery and kirana',
    icon: ShoppingBasket,
    tint: 'bg-amber-100 text-amber-800',
    short: 'Loose items, packs and credit',
    problems: ['Loose items weighed and priced by hand', 'Regular customers buy on credit in a diary', 'Packed food goes past its date'],
    solutions: ['Weighing-scale barcodes read at the counter', 'Sell by kg, pack or piece', 'Credit limits and statements per customer', 'Expiry tracking for packed goods'],
  },
  {
    key: 'clothing',
    name: 'Clothing and fashion',
    icon: Shirt,
    tint: 'bg-blue-100 text-blue-800',
    short: 'Sizes, colours and labels',
    problems: ['Stock of each size and colour is a guess', 'Price tags written by hand', 'Returns are hard to record'],
    solutions: ['Size and colour grid for every style', 'Barcode labels printed in-store', 'Sales returns with the right refund', 'Stock counts by scanning'],
  },
  {
    key: 'footwear',
    name: 'Footwear',
    icon: Footprints,
    tint: 'bg-indigo-100 text-indigo-800',
    short: 'Size runs and scanning',
    problems: ['Popular sizes sell out unnoticed', 'The wrong size is billed at the counter'],
    solutions: ['Stock by size for every product', 'UK, US, EU and Indian size systems', 'Scan the box to bill the exact size', 'Barcode labels and stock counts'],
  },
  {
    key: 'electronics',
    name: 'Electronics and mobiles',
    icon: Smartphone,
    tint: 'bg-slate-200 text-slate-800',
    short: 'High-value stock and GST',
    problems: ['Costly stock goes missing', 'GST on every bill must be right'],
    solutions: ['Barcode scanning at the counter', 'Stock history for every item', 'Correct GST invoices', 'Customer credit and part payments'],
    note: 'IMEI and serial number tracking is not part of MintoBill yet.',
  },
  {
    key: 'cosmetics',
    name: 'Cosmetics and beauty',
    icon: Sparkles,
    tint: 'bg-fuchsia-100 text-fuchsia-800',
    short: 'Shades and expiry dates',
    problems: ['Many shades of the same product', 'Products past their expiry date'],
    solutions: ['Variants for shade and size', 'Batch and expiry tracking', 'Barcode labels', 'Low-stock alerts'],
  },
  {
    key: 'hardware',
    name: 'Hardware and paints',
    icon: Hammer,
    tint: 'bg-stone-200 text-stone-800',
    short: 'Units and contractor credit',
    problems: ['Items sold by box, piece or length', 'Contractors buy on credit'],
    solutions: ['Many units and pack sizes per product', 'Credit limits and statements', 'Purchases and supplier records', 'Spreadsheet import of the catalogue'],
  },
  {
    key: 'stationery',
    name: 'Stationery and books',
    icon: BookOpen,
    tint: 'bg-pink-100 text-pink-800',
    short: 'Thousands of small items',
    problems: ['Thousands of small items', 'Rush at the start of the school year'],
    solutions: ['Import the whole catalogue from a spreadsheet', 'Barcode labels', 'Fast checkout with held bills', 'Low-stock alerts'],
  },
  {
    key: 'gifts',
    name: 'Gifts and toys',
    icon: Gift,
    tint: 'bg-orange-100 text-orange-800',
    short: 'Seasonal stock',
    problems: ['Festival stock bought on guesswork', 'Slow items tie up money'],
    solutions: ['Sales and stock reports', 'Low-stock alerts', 'Online catalogue for customers'],
  },
  {
    key: 'bakery',
    name: 'Bakery and sweets',
    icon: CakeSlice,
    tint: 'bg-yellow-100 text-yellow-800',
    short: 'Weight and shelf life',
    problems: ['Sweets sold by weight', 'Short shelf life'],
    solutions: ['Weighing-scale barcodes', 'Sell by kg or piece', 'Batch and expiry tracking'],
  },
  {
    key: 'sports',
    name: 'Sports and fitness',
    icon: Dumbbell,
    tint: 'bg-teal-100 text-teal-800',
    short: 'Sizes and gear',
    problems: ['Sizes and colours for every item', 'Gear for many sports'],
    solutions: ['Size and colour variants', 'Barcode labels', 'Stock per store'],
  },
  {
    key: 'general',
    name: 'Other retail shops',
    icon: Store,
    tint: 'bg-blue-50 text-brand',
    short: 'Billing, stock and reports',
    problems: ['Bills written by hand', 'No clear view of sales and stock'],
    solutions: ['GST bills in seconds', 'Live stock and reports', 'Customer credit', 'Staff logins with roles'],
  },
];

export const categoryName = Object.fromEntries(categories.map((c) => [c.key, c.name]));

// Business types MintoBill does not serve yet: partners should not refer them.
export const notYet = 'Jewellery (gold rate, weight and making charges), restaurants (tables and kitchen orders) and salons (appointments) are not supported yet. Please do not refer them for now.';

// Common retailer problems and how MintoBill answers them.
export const retailerProblems = [
  { problem: 'GST worked out by hand on each bill', answer: 'CGST, SGST or IGST worked out on every bill' },
  { problem: 'Stock counted once a month, if at all', answer: 'Stock updated with every sale and purchase' },
  { problem: 'Customer dues written in a diary', answer: 'Credit limits, part payments and statements' },
  { problem: 'Expired stock found on the shelf', answer: 'Expiry alerts, and expired batches blocked at the counter' },
  { problem: 'Bill copies get lost or torn', answer: 'Every bill saved, with print, PDF and email' },
  { problem: 'No way to show products online', answer: 'An online catalogue at the shop\'s own address' },
];

// Commission levels: successful customers are shops you referred that paid,
// passed the 30-day refund hold and were not refunded in full.
export const commissionTiers = [
  { name: 'Bronze', percent: 20, from: 'From your first customer' },
  { name: 'Silver', percent: 25, from: 'After 10 successful customers' },
  { name: 'Gold', percent: 30, from: 'After 25 successful customers' },
];

export const commissionTerms = [
  'Earned on every subscription payment of a shop you referred, for its first 12 months.',
  'Worked out on the full amount the shop pays.',
  'When you move up a level, the new rate applies to the next payments of all your shops.',
  'Each commission is held for 30 days in case of a refund, then checked and paid.',
  'Paid by UPI or bank transfer once your approved commissions reach ₹500. Smaller amounts carry over.',
];

export const benefits = [
  { icon: BadgeIndianRupee, title: 'Earn on real payments', body: 'Earn 20% to 30% of every subscription payment of each shop you refer, for its first 12 months. Free trials do not earn.' },
  { icon: Link2, title: 'Your own referral link', body: 'Share your link on WhatsApp or social media. Demo requests that come through it are added to your account.' },
  { icon: LayoutDashboard, title: 'A dashboard for everything', body: 'See every business you referred, its demo and subscription status, and your earned, pending and paid commissions.' },
  { icon: MonitorPlay, title: 'We give the demo', body: 'Our team shows MintoBill to the shop owner, sets up the shop and starts a 14-day free trial. You do not need to be a software expert.' },
  { icon: ShieldCheck, title: 'Fair credit', body: 'The first partner to refer a business gets the credit. A business already referred cannot be claimed again.' },
  { icon: Wallet, title: 'Clear payouts', body: 'Every payout is recorded with its date and reference, so you always know what was paid and what is still due.' },
];

export const partnerSteps = [
  { icon: UserPlus, title: 'Apply', body: 'Fill in the short form. Our team reviews every application.' },
  { icon: Handshake, title: 'Get approved', body: 'You get an email to set your password, your partner ID and your referral link.' },
  { icon: ClipboardList, title: 'Refer businesses', body: 'Add a shop from your dashboard, or share your link so the owner books a demo.' },
  { icon: MonitorPlay, title: 'We demo and set up', body: 'We show MintoBill, set up the shop and start its free trial.' },
  { icon: Percent, title: 'Earn', body: 'Each verified subscription payment of the shop in its first 12 months adds a commission.' },
  { icon: BellRing, title: 'Get paid', body: 'After a 30-day refund hold, our team checks your commissions and pays them once they reach ₹500.' },
];

export const partnerFaqs = [
  ['Who can become a partner?', 'Anyone who knows shop owners: marketing agencies, freelancers, accountants and tax consultants, IT and computer dealers, distributors, and people with a strong local network.'],
  ['Does it cost anything to join?', 'No. Applying and being a partner is free.'],
  ['How much can I earn?', 'You start at Bronze: 20% of every subscription payment of each shop you refer, for its first 12 months. After 10 successful customers you move to Silver (25%), and after 25 to Gold (30%). The commission is worked out on the full amount the shop pays. Your rate is always shown in your dashboard.'],
  ['What is a successful customer?', 'A shop you referred that paid for its subscription, where the payment passed the 30-day refund hold and was not refunded in full.'],
  ['When is a commission earned?', 'Only after a shop you referred pays for its subscription and the payment is verified. Free trials do not earn a commission.'],
  ['How long does a referral count?', 'Your referral link is remembered for 30 days after a visit. A business you add must start its MintoBill shop within 30 days, or the referral expires and the business can be referred again.'],
  ['What if a shop gets a refund or cancels?', 'A refunded payment earns nothing: its commission is lowered or cancelled. If that commission was already paid to you, it is taken from your next payout. When a shop cancels, its payments stop, and so do your commissions.'],
  ['Can I refer my own business?', 'No. Your own shop, or one registered with your own mobile number or email, does not earn a commission.'],
  ['What if two partners refer the same shop?', 'The first partner to add the business (by its owner\'s mobile number) gets the credit. The second gets a message that it was already referred.'],
  ['Do I have to give demos or set up shops?', 'No. Our team gives the demo, sets up the shop and helps the owner start. You are welcome to join the demo.'],
  ['How and when am I paid?', 'Each commission is held for 30 days in case of a refund, then checked. Once your approved commissions reach ₹500, our team pays them by UPI or bank transfer. Every payout is listed in your dashboard with its date and payment reference.'],
  ['Which shops should I refer?', 'Retail shops such as pharmacies, grocery stores, clothing and footwear shops, electronics, cosmetics, hardware, stationery and gift shops. ' + notYet],
];

export const partnerTypes = [
  { value: 'student', label: 'Students' },
  { value: 'professional', label: 'Working Professionals' },
  { value: 'freelancer', label: 'Freelancers' },
  { value: 'agency', label: 'Marketing Agencies' },
  { value: 'accountant', label: 'Accountants & CA Firms' },
  { value: 'consultant', label: 'Business Consultants' },
  { value: 'distributor', label: 'Distributors & Resellers' },
];

export const experienceLevels = [
  { value: 'none', label: 'No experience yet' },
  { value: 'lt1', label: 'Less than 1 year' },
  { value: '1to3', label: '1 to 3 years' },
  { value: '3to5', label: '3 to 5 years' },
  { value: 'gt5', label: 'More than 5 years' },
];

export const indianStates = [
  'Andaman and Nicobar Islands', 'Andhra Pradesh', 'Arunachal Pradesh', 'Assam', 'Bihar', 'Chandigarh', 'Chhattisgarh',
  'Dadra and Nagar Haveli and Daman and Diu', 'Delhi', 'Goa', 'Gujarat', 'Haryana', 'Himachal Pradesh', 'Jammu and Kashmir',
  'Jharkhand', 'Karnataka', 'Kerala', 'Ladakh', 'Lakshadweep', 'Madhya Pradesh', 'Maharashtra', 'Manipur', 'Meghalaya',
  'Mizoram', 'Nagaland', 'Odisha', 'Puducherry', 'Punjab', 'Rajasthan', 'Sikkim', 'Tamil Nadu', 'Telangana', 'Tripura',
  'Uttar Pradesh', 'Uttarakhand', 'West Bengal',
];

export const leadStatus = {
  new: { label: 'New', tone: 'slate' },
  contacted: { label: 'Contacted', tone: 'blue' },
  demo_scheduled: { label: 'Demo scheduled', tone: 'amber' },
  demo_done: { label: 'Demo done', tone: 'amber' },
  trial: { label: 'On free trial', tone: 'blue' },
  subscribed: { label: 'Subscribed', tone: 'green' },
  lost: { label: 'Not interested', tone: 'red' },
  rejected: { label: 'Not accepted', tone: 'red' },
  expired: { label: 'Expired', tone: 'slate' },
};

export const shopStatus = {
  trialing: 'Free trial',
  active: 'Paying',
  past_due: 'Payment due',
  grace: 'Payment due',
  suspended: 'Paused',
  read_only: 'Paused',
  cancelled: 'Cancelled',
  provisioning: 'Being set up',
};

export const commissionStatus = {
  pending: { label: 'Being checked', tone: 'amber' },
  approved: { label: 'Ready to pay', tone: 'blue' },
  paid: { label: 'Paid', tone: 'green' },
  cancelled: { label: 'Cancelled', tone: 'red' },
};

export const demoChoices = [
  { value: 'yes', label: 'Yes, wants a demo' },
  { value: 'later', label: 'Maybe later' },
  { value: 'no', label: 'No demo needed' },
];

export const payoutMethod = { upi: 'UPI', bank_transfer: 'Bank transfer', cheque: 'Cheque', cash: 'Cash', other: 'Other' };
