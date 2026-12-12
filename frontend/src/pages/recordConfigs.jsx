// Page settings for the RecordsPage lists (categories, brands, units,
// customers, suppliers): columns, form fields and how a form becomes the
// request body. Field names match the server's.
import { Link } from 'react-router-dom';
import { Wallet } from 'lucide-react';
import { formatCurrency } from '@/lib/format';
import { AuthImage } from '@/components/shared/auth-image';
import StatusBadge from '@/components/kit/StatusBadge';
import { CheckboxField, ImageField, SelectField, STATUS_OPTIONS, TextAreaField, TextField } from '@/components/kit/Form';
import { GstinField, StateField, UqcField, UqcName } from '@/components/forms/GstFields';
import PhoneField from '@/components/forms/PhoneField';
import { api } from '@/services/api';
import { customerMobile } from '@/lib/phone';

const trim = (v) => (typeof v === 'string' ? v.trim() : v);

function NameCell({ row }) {
  const initial = (row.name || '?').charAt(0).toUpperCase();
  return (
    <span className="flex items-center gap-2">
      <AuthImage
        src={row.image}
        alt=""
        className="size-8 shrink-0 rounded-md object-cover ring-1 ring-border"
        fallback={<span className="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted text-xs font-medium text-muted-foreground ring-1 ring-border">{initial}</span>}
      />
      <span className="truncate">{row.name}</span>
    </span>
  );
}

const name = { id: 'name', header: 'Name', card: 'title', cell: (r) => <NameCell row={r} /> };
const status = { id: 'status', header: 'Status', card: 'meta', cell: (r) => <StatusBadge value={r.status} /> };
const createdBy = { id: 'createdBy', header: 'Created by', card: 'hidden', className: 'hidden lg:table-cell', cell: (r) => r.createdBy || '—' };
const dash = (v) => v || '—';
const when = (v) => (v ? new Date(v).toLocaleString() : '—');

// products: how many products use the record; a link to them when the
// product list can filter by it.
const productsLabel = (n) => (Number(n) === 1 ? '1 product' : `${Number(n) || 0} products`);
const products = (link) => ({
  id: 'products',
  header: 'Products',
  card: 'meta',
  className: 'text-right tabular-nums',
  cell: (r) =>
    Number(r.productCount) > 0 && link ? (
      <Link to={link(r)} className="text-primary underline-offset-2 hover:underline" onClick={(e) => e.stopPropagation()}>
        {r.productCount}
      </Link>
    ) : (
      r.productCount ?? 0
    ),
});

// image: undefined keeps the picture; '' removes it; a data URL replaces it.
const withImage = (body, values) => (values.image === undefined ? body : { ...body, image: values.image });

const named = (noun, nounPlural, endpoint, module, filter) => ({
  endpoint,
  module,
  noun,
  nounPlural,
  countsProducts: true,
  productsLink: (r) => `/products?${filter}=${r.id}`,
  columns: [name, products((r) => `/products?${filter}=${r.id}`), status, createdBy],
  view: (r) => [
    { label: 'Name', value: r.name },
    { label: 'Status', value: <StatusBadge value={r.status} /> },
    { label: 'Products', value: productsLabel(r.productCount) },
    { label: 'Created by', value: dash(r.createdBy) },
    { label: 'Created', value: when(r.createdAt) },
    { label: 'Last changed', value: when(r.updatedAt) },
  ],
  defaults: (r) => ({ name: r.name || '', status: r.status || 'Active', image: undefined }),
  payload: (v) => withImage({ name: trim(v.name), status: v.status }, v),
  fields: (r) => (
    <>
      <TextField name="name" label={`${noun} name`} required maxLength={120} autoFocus />
      <SelectField name="status" label="Status" options={STATUS_OPTIONS} />
      <ImageField name="image" label="Picture (optional)" current={r.image} />
    </>
  ),
});

// A category's products can be moved to another one before it is deleted.
export const categoryConfig = { ...named('Category', 'Categories', '/api/categories', 'categories', 'categoryId'), canMove: true };
export const brandConfig = { ...named('Brand', 'Brands', '/api/brands', 'brands', 'brandId') };

// subCategoryConfig: the "+ Add New" sub-category form (sub-categories have
// no page of their own). categories: the category list for its select.
export const subCategoryConfig = (categories = []) => ({
  endpoint: '/api/sub-categories',
  module: 'categories',
  noun: 'Sub-category',
  nounPlural: 'Sub-categories',
  defaults: (r) => ({ name: r.name || '', categoryId: r.categoryId ? String(r.categoryId) : '', status: r.status || 'Active' }),
  payload: (v) => ({ name: trim(v.name), categoryId: Number(v.categoryId), status: v.status }),
  fields: () => (
    <>
      <TextField name="name" label="Sub-category name" required maxLength={120} autoFocus />
      <SelectField
        name="categoryId"
        label="Category"
        required
        options={[{ value: '', label: 'Choose a category' }, ...categories.map((c) => ({ value: String(c.id), label: c.name }))]}
      />
      <SelectField name="status" label="Status" options={STATUS_OPTIONS} />
    </>
  ),
});

export const unitConfig = {
  endpoint: '/api/units',
  module: 'units',
  noun: 'Unit',
  nounPlural: 'Units',
  columns: [
    { id: 'name', header: 'Name', card: 'title', cell: (r) => r.name },
    { id: 'short', header: 'Short name', card: 'subtitle', cell: (r) => dash(r.short_name) },
    { id: 'uqc', header: 'GST code', card: 'meta', className: 'hidden md:table-cell font-mono text-xs', cell: (r) => dash(r.uqc) },
    products(null),
    status,
    createdBy,
  ],
  countsProducts: true,
  view: (r) => [
    { label: 'Name', value: r.name },
    { label: 'Short name', value: dash(r.short_name) },
    { label: 'GST unit code', value: <UqcName code={r.uqc} /> },
    { label: 'Status', value: <StatusBadge value={r.status} /> },
    { label: 'Products', value: productsLabel(r.productCount) },
    { label: 'Created by', value: dash(r.createdBy) },
    { label: 'Created', value: when(r.createdAt) },
    { label: 'Last changed', value: when(r.updatedAt) },
  ],
  defaults: (r) => ({ name: r.name || '', short_name: r.short_name || '', status: r.status || 'Active', uqc: r.uqc || '' }),
  payload: (v) => ({ name: trim(v.name), short_name: trim(v.short_name), status: v.status, uqc: v.uqc || '' }),
  fields: () => (
    <>
      <TextField name="name" label="Unit name" required maxLength={60} autoFocus />
      <TextField name="short_name" label="Short name" maxLength={20} hint="For example pc, pk, kg." />
      <SelectField name="status" label="Status" options={STATUS_OPTIONS} />
      <UqcField />
    </>
  ),
};

const contactFields = (withCity) =>
  function fields(r) {
    return (
      <>
        <TextField name="name" label="Name" required maxLength={120} autoFocus />
        <PhoneField kind={withCity ? 'customer' : 'supplier'} row={r} />
        <TextField name="email" label="Email" type="email" maxLength={254} autoComplete="off" rules={{ pattern: { value: /^[^\s@]+@[^\s@]+\.[^\s@]+$/, message: 'Enter a valid email address.' } }} />
        <SelectField name="status" label="Status" options={STATUS_OPTIONS} />
        <TextAreaField name="address" label="Address" rows={2} />
        {/* Email campaigns: only customers who agreed get offers by email. */}
        {withCity && (
          <CheckboxField
            name="marketingConsent"
            label="Agrees to receive offers by email"
            hint={r.unsubscribed && !r.marketingConsent ? 'This customer unsubscribed from your emails. Tick only if they have agreed again.' : 'Tick only if the customer said yes. They can unsubscribe from any email.'}
          />
        )}
        {withCity && <TextField name="city" label="City" maxLength={120} />}
        {withCity && <TextField name="country" label="Country" maxLength={120} />}
        {/* M3: GST registration. A buyer with a GSTIN gets B2B invoices. */}
        <GstinField />
        <StateField hint={withCity ? 'For an unregistered buyer, where they are. Set from the GSTIN otherwise.' : 'Set from the GSTIN.'} />
        {withCity && <TextField name="legalName" label="Registered name" maxLength={200} hint="Optional. As on the GST registration, if it differs from the name." />}
        {withCity && <TextAreaField name="billingAddress" label="Billing address" rows={2} hint="Optional. Printed on B2B invoices; the address is used otherwise." />}
        <ImageField name="image" label="Picture (optional)" current={r.image} />
      </>
    );
  };

// gstDefaults and gstPayload are the M3 fields of a record ("" clears them).
const gstDefaults = (r) => ({ gstin: r.gstin || '', stateCode: r.stateCode || '' });
// With a GSTIN the state is its first two digits (the server checks it).
const gstPayload = (v) => {
  const gstin = (trim(v.gstin) || '').toUpperCase();
  return { gstin, stateCode: gstin ? gstin.slice(0, 2) : v.stateCode || '' };
};

// warnSamePhone asks before saving a customer whose phone number another
// customer already has (a warning, not a rule: families share a phone).
// It resolves to true to save.
async function warnSamePhone(values, row, confirm) {
  const digits = customerMobile(values.phone);
  if (!digits) return true;
  let list = [];
  try {
    const res = await api.get(`/api/customers?page=1&limit=10&search=${digits}`, { quiet: true });
    list = Array.isArray(res) ? res : res?.data || [];
  } catch {
    return true; // the server's rules still apply; the warning is a help
  }
  const same = list.find((c) => String(c.id) !== String(row?.id ?? '') && customerMobile(c.phone) === digits);
  if (!same) return true;
  return confirm({
    title: 'Another customer has this phone number',
    body: `"${same.name}" already has ${digits}. Save this customer with the same number anyway?`,
    confirmLabel: 'Save anyway',
    cancelLabel: 'Go back',
  });
}

export const customerConfig = {
  endpoint: '/api/customers',
  module: 'customers',
  noun: 'Customer',
  nounPlural: 'Customers',
  searchHint: 'Search name, phone or email…',
  columns: [
    name,
    { id: 'phone', header: 'Phone', card: 'subtitle', cell: (r) => dash(r.phone) },
    { id: 'email', header: 'Email', card: 'meta', className: 'hidden md:table-cell', cell: (r) => dash(r.email) },
    { id: 'city', header: 'City', card: 'hidden', className: 'hidden lg:table-cell', cell: (r) => dash(r.city) },
    { id: 'gstin', header: 'GSTIN', card: 'hidden', className: 'hidden xl:table-cell font-mono text-xs', cell: (r) => dash(r.gstin) },
    // S10 item 5: what the customer owes now, and their credit limit.
    {
      id: 'due',
      header: 'Owes',
      card: 'meta',
      className: 'text-right tabular-nums',
      cell: (r) => (Number(r.due) > 0 ? <span className="font-medium text-danger-fg">{formatCurrency(r.due)}</span> : '—'),
    },
    { id: 'creditLimit', header: 'Credit limit', card: 'hidden', className: 'hidden lg:table-cell text-right tabular-nums', cell: (r) => (r.creditLimit == null ? 'No credit' : formatCurrency(r.creditLimit)) },
    status,
  ],
  // The customer's account: dues, payments, statement, credit limit.
  extraActions: (row, navigate) => [{ label: 'Account and dues', icon: Wallet, onSelect: () => navigate(`/customers/${row.id}`) }],
  defaults: (r) => ({
    name: r.name || '', phone: r.phone || '', email: r.email || '', address: r.address || '', city: r.city || '', country: r.country || '', status: r.status || 'Active', image: undefined,
    ...gstDefaults(r), legalName: r.legalName || '', billingAddress: r.billingAddress || '', marketingConsent: !!r.marketingConsent,
  }),
  // Two customers with one phone number is allowed, after a warning.
  beforeSave: warnSamePhone,
  payload: (v) =>
    withImage(
      {
        name: trim(v.name), phone: customerMobile(v.phone) || trim(v.phone), email: trim(v.email), address: trim(v.address), city: trim(v.city), country: trim(v.country), status: v.status,
        ...gstPayload(v), legalName: trim(v.legalName) || '', billingAddress: trim(v.billingAddress) || '', marketingConsent: !!v.marketingConsent,
      },
      v
    ),
  fields: contactFields(true),
};

export const supplierConfig = {
  endpoint: '/api/suppliers',
  module: 'suppliers',
  noun: 'Supplier',
  nounPlural: 'Suppliers',
  searchHint: 'Search name, phone or email…',
  columns: [
    name,
    { id: 'phone', header: 'Phone', card: 'subtitle', cell: (r) => dash(r.phone) },
    { id: 'email', header: 'Email', card: 'meta', className: 'hidden md:table-cell', cell: (r) => dash(r.email) },
    { id: 'gstin', header: 'GSTIN', card: 'hidden', className: 'hidden lg:table-cell font-mono text-xs', cell: (r) => dash(r.gstin) },
    status,
  ],
  defaults: (r) => ({ name: r.name || '', phone: r.phone || '', email: r.email || '', address: r.address || '', status: r.status || 'Active', image: undefined, ...gstDefaults(r) }),
  payload: (v) => withImage({ name: trim(v.name), phone: trim(v.phone), email: trim(v.email), address: trim(v.address), status: v.status, ...gstPayload(v) }, v),
  fields: contactFields(false),
};
