import { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { BadgeIndianRupee, ClipboardList, Handshake, RefreshCw, Users, Wallet } from 'lucide-react';
import { api, query } from '../api';
import { useSession } from '../session';
import { useStepUp } from '../stepup';
import ActionDialog from '../components/ActionDialog';
import { Button, Check, Modal, Notice, PageHeader, Select, StatCard, StatusBadge, Table, Tabs, TextArea, TextInput } from '../components/ui';
import { formatDate, formatDateTime, money } from '../lib/format';
import { CATEGORY, COMMISSION_STATUS, EXPERIENCE, LEAD_STATUS, PARTNER_TYPE, PAYOUT_METHOD, options, pct, ruleText } from '../lib/partners';
import { toast } from '../../../shared/toast/store';

const TABS = [
  { key: 'applications', label: 'Applications' },
  { key: 'partners', label: 'Partners' },
  { key: 'leads', label: 'Leads' },
  { key: 'commissions', label: 'Commissions' },
  { key: 'payouts', label: 'Payouts' },
  { key: 'rules', label: 'Commission rules' },
  { key: 'report', label: 'Reports' },
];

// useList loads a list and reloads when its path changes or on reload().
function useList(path) {
  const [rows, setRows] = useState(null);
  const [error, setError] = useState('');
  const [tick, setTick] = useState(0);
  useEffect(() => {
    let live = true;
    setError('');
    api
      .get(path)
      .then((r) => live && setRows(r || []))
      .catch((err) => live && setError(err.message));
    return () => {
      live = false;
    };
  }, [path, tick]);
  return { rows, error, reload: useCallback(() => setTick((t) => t + 1), []) };
}

const cats = (list) => (list || []).map((c) => CATEGORY[c] || c).join(', ');

function Applications() {
  const navigate = useNavigate();
  const { rows, error } = useList('/partners?status=pending');
  return (
    <div className="stack">
      <p className="muted">New applications from the website. Open one to approve or reject it.</p>
      <Notice kind="error">{error}</Notice>
      <Table
        loading={!rows && !error}
        rows={rows || []}
        onRowClick={(r) => navigate(`/partners/${r.id}`)}
        empty="No applications are waiting."
        columns={[
          { key: 'name', label: 'Applicant', render: (r) => <><strong>{r.name}</strong><div className="muted small">{r.email} · {r.phone}</div></> },
          { key: 'city', label: 'Location', render: (r) => `${r.city}, ${r.state}` },
          { key: 'type', label: 'Type', render: (r) => PARTNER_TYPE[r.partnerType] || r.partnerType },
          { key: 'exp', label: 'Experience', render: (r) => EXPERIENCE[r.experience] || r.experience },
          { key: 'cats', label: 'Can approach', render: (r) => cats(r.categories) },
          { key: 'createdAt', label: 'Applied', render: (r) => formatDate(r.createdAt), className: 'nowrap' },
        ]}
      />
    </div>
  );
}

function PartnerList() {
  const navigate = useNavigate();
  const [status, setStatus] = useState('approved');
  const [q, setQ] = useState('');
  const [search, setSearch] = useState('');
  const { rows, error } = useList(`/partners${query({ status, q: search })}`);
  return (
    <div className="stack">
      <form className="row" onSubmit={(e) => { e.preventDefault(); setSearch(q.trim()); }}>
        <select className="select narrow" value={status} onChange={(e) => setStatus(e.target.value)} aria-label="Status">
          <option value="approved">Approved</option>
          <option value="suspended">Suspended</option>
          <option value="rejected">Rejected</option>
          <option value="pending">Pending</option>
          <option value="">All</option>
        </select>
        <input className="input" type="search" placeholder="Name, email, phone, city or partner ID" value={q} onChange={(e) => setQ(e.target.value)} aria-label="Search partners" />
        <Button type="submit">Search</Button>
      </form>
      <Notice kind="error">{error}</Notice>
      <Table
        loading={!rows && !error}
        rows={rows || []}
        onRowClick={(r) => navigate(`/partners/${r.id}`)}
        empty="No partners match."
        columns={[
          { key: 'code', label: 'Partner ID', render: (r) => <span className="mono">{r.code || '-'}</span> },
          { key: 'name', label: 'Name', render: (r) => <><strong>{r.name}</strong><div className="muted small">{r.city}</div></> },
          { key: 'status', label: 'Status', render: (r) => <StatusBadge status={r.status} /> },
          { key: 'leads', label: 'Leads', className: 'right' },
          { key: 'converted', label: 'Subscribed', className: 'right' },
          { key: 'earned', label: 'Earned', render: (r) => money(r.earned), className: 'right nowrap' },
          { key: 'unpaid', label: 'Unpaid', render: (r) => money(r.unpaid), className: 'right nowrap' },
          { key: 'paid', label: 'Paid', render: (r) => money(r.paid), className: 'right nowrap' },
        ]}
      />
    </div>
  );
}

// LeadDialog: progress, note for the partner, demo date and the linked shop.
export function LeadDialog({ lead, canManage, onClose, onSaved }) {
  const [status, setStatus] = useState(lead.status);
  const [note, setNote] = useState(lead.statusNote || '');
  const [demoAt, setDemoAt] = useState(lead.demoAt ? lead.demoAt.slice(0, 16) : '');
  const [slug, setSlug] = useState(lead.tenantSlug || '');
  const [errors, setErrors] = useState({});
  const [error, setError] = useState('');
  const [busy, setBusy] = useState('');

  const run = async (what, fn) => {
    setBusy(what);
    setError('');
    setErrors({});
    try {
      await fn();
      toast.success(what === 'link' ? 'Shop link saved.' : 'Lead updated.');
      onSaved();
    } catch (err) {
      setErrors(err.fields || {});
      setError(err.message);
    } finally {
      setBusy('');
    }
  };
  const save = () =>
    run('save', () =>
      api.patch(`/partner-leads/${lead.id}`, {
        status,
        statusNote: note,
        ...(demoAt ? { demoAt: new Date(demoAt).toISOString() } : { clearDemo: true }),
      }),
    );
  const link = () => run('link', () => api.post(`/partner-leads/${lead.id}/link`, { slug: slug.trim() }));
  const statusOptions = options(LEAD_STATUS).filter((o) => (o.value !== 'subscribed' && o.value !== 'expired') || lead.status === o.value);
  const closed = lead.status === 'subscribed' || lead.status === 'expired';

  return (
    <Modal title={lead.businessName} onClose={onClose} wide>
      <div className="stack">
        <p className="muted">
          {lead.ownerName} · {lead.phone}
          {lead.email ? ` · ${lead.email}` : ''}
          {lead.city ? ` · ${lead.city}` : ''}
          {lead.category ? ` · ${CATEGORY[lead.category] || lead.category}` : ''}
          {lead.outlets ? ` · ${lead.outlets} outlet${lead.outlets === 1 ? '' : 's'}` : ''}
        </p>
        <p>
          Referred by <strong>{lead.partnerName}</strong> <span className="mono">{lead.partnerCode}</span> on {formatDate(lead.createdAt)} (
          {lead.source === 'link' ? 'referral link demo request' : 'partner form'}). Demo interest: {lead.demo}.
        </p>
        {lead.notes && <p className="card">{lead.notes}</p>}
        <div className="grid-2">
          <Select label="Status" value={status} onChange={setStatus} options={statusOptions} error={errors.status} disabled={!canManage || closed}
            hint="Subscribed is set on its own once the linked shop has paid. A lead with no shop 30 days after it was added expires." />
          <TextInput label="Demo date and time" type="datetime-local" value={demoAt} onChange={setDemoAt} disabled={!canManage} />
        </div>
        <TextArea label="Note for the partner" hint="The partner sees this note in their dashboard." value={note} onChange={setNote} maxLength={500} error={errors.statusNote} disabled={!canManage} />
        {canManage && (
          <div className="row right">
            <Button variant="primary" busy={busy === 'save'} onClick={save}>Save progress</Button>
          </div>
        )}
        <h3>Linked shop</h3>
        <p className="muted small">
          Link the lead to the shop it became. Commissions are calculated from that shop&apos;s verified subscription payments. The shop must
          have been created after the referral and within 30 days of it, and its owner cannot be the partner.
          {lead.shopStatus ? ` Shop status: ${lead.shopStatus.replace(/_/g, ' ')}.` : ''}
        </p>
        <div className="row">
          <input className="input" placeholder="Shop address (slug), e.g. shree-medical" value={slug} onChange={(e) => setSlug(e.target.value)} disabled={!canManage} aria-label="Shop slug" />
          {canManage && <Button busy={busy === 'link'} onClick={link}>{slug.trim() ? 'Link shop' : 'Remove link'}</Button>}
        </div>
        {errors.slug && <span className="error-text">{errors.slug}</span>}
        <Notice kind="error">{!errors.slug && !errors.status && !errors.statusNote ? error : ''}</Notice>
      </div>
    </Modal>
  );
}

export function LeadsTable({ rows, loading, onOpen, hidePartner }) {
  return (
    <Table
      loading={loading}
      rows={rows}
      onRowClick={onOpen}
      empty="No leads."
      columns={[
        { key: 'business', label: 'Business', render: (r) => <><strong>{r.businessName}</strong><div className="muted small">{r.ownerName} · {r.phone}</div></> },
        { key: 'city', label: 'City', render: (r) => r.city || '-' },
        { key: 'cat', label: 'Category', render: (r) => CATEGORY[r.category] || r.category || '-' },
        ...(hidePartner ? [] : [{ key: 'partner', label: 'Partner', render: (r) => <span className="mono">{r.partnerCode}</span> }]),
        { key: 'status', label: 'Status', render: (r) => <StatusBadge status={r.status} /> },
        { key: 'demo', label: 'Demo', render: (r) => (r.demoAt ? formatDateTime(r.demoAt) : r.demo), className: 'nowrap' },
        { key: 'shop', label: 'Shop', render: (r) => (r.tenantSlug ? <span className="mono">{r.tenantSlug}</span> : '-') },
        { key: 'earned', label: 'Earned', render: (r) => money(r.earned), className: 'right nowrap' },
        { key: 'createdAt', label: 'Added', render: (r) => formatDate(r.createdAt), className: 'nowrap' },
      ]}
    />
  );
}

function Leads({ canManage }) {
  const [params] = useSearchParams();
  const [status, setStatus] = useState('');
  const [q, setQ] = useState('');
  const [search, setSearch] = useState('');
  const partner = params.get('partner') || '';
  const { rows, error, reload } = useList(`/partner-leads${query({ status, q: search, partner })}`);
  const [open, setOpen] = useState(null);
  return (
    <div className="stack">
      <form className="row" onSubmit={(e) => { e.preventDefault(); setSearch(q.trim()); }}>
        <select className="select narrow" value={status} onChange={(e) => setStatus(e.target.value)} aria-label="Status">
          {options(LEAD_STATUS, 'All statuses').map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
        </select>
        <input className="input" type="search" placeholder="Business, owner, phone, city or partner ID" value={q} onChange={(e) => setQ(e.target.value)} aria-label="Search leads" />
        <Button type="submit">Search</Button>
      </form>
      <Notice kind="error">{error}</Notice>
      <LeadsTable rows={rows || []} loading={!rows && !error} onOpen={setOpen} />
      {open && <LeadDialog lead={open} canManage={canManage} onClose={() => setOpen(null)} onSaved={() => { setOpen(null); reload(); }} />}
    </div>
  );
}

const held = (c) => c.status === 'pending' && new Date(c.holdUntil) > new Date();

export function CommissionsTable({ rows, loading, selected, onToggle, onCancel, onRefund, canPay, hidePartner }) {
  return (
    <Table
      loading={loading}
      rows={rows}
      empty="No commissions."
      columns={[
        ...(onToggle ? [{ key: 'sel', label: '', render: (r) => (r.status === 'pending' && !held(r) && canPay ? (
          <input type="checkbox" aria-label={`Select commission ${r.id}`} checked={selected.has(r.id)} onChange={() => onToggle(r.id)} />
        ) : null) }] : []),
        ...(hidePartner ? [] : [{ key: 'partner', label: 'Partner', render: (r) => <><span className="mono">{r.partnerCode}</span><div className="muted small">{r.partnerName}</div></> }]),
        { key: 'business', label: 'Business', render: (r) => <><strong>{r.businessName}</strong><div className="muted small mono">{r.tenantSlug}</div></> },
        { key: 'payment', label: 'Payment', className: 'nowrap', render: (r) => (
          <>
            #{r.paymentNo} · {money(r.grossMinor, r.currency)}
            {r.gstBp > 0 && <div className="muted small">{money(r.baseMinor, r.currency)} without GST</div>}
            {r.refundedMinor > 0 && <div className="muted small">Refunded {money(r.refundedMinor, r.currency)}</div>}
          </>
        ) },
        { key: 'paidAt', label: 'Paid on', render: (r) => formatDate(r.invoicePaidAt), className: 'nowrap' },
        { key: 'rule', label: 'Rate', render: (r) => (r.kind === 'fixed' ? money(r.fixedMinor, r.currency) : <>{pct(r.percentBp)}{r.tier && <div className="muted small">{r.tier}</div>}</>) },
        { key: 'amount', label: 'Commission', render: (r) => <strong>{money(r.amountMinor, r.currency)}</strong>, className: 'right nowrap' },
        { key: 'status', label: 'Status', render: (r) => (
          <>
            <StatusBadge status={r.status} />
            {held(r) && <div className="muted small">On hold until {formatDate(r.holdUntil)}</div>}
            {r.cancelReason && <div className="muted small">{r.cancelReason}</div>}
          </>
        ) },
        ...((onCancel || onRefund) && canPay ? [{ key: 'act', label: '', render: (r) => (
          <div className="row">
            {onRefund && r.status !== 'cancelled' && r.refundedMinor < r.grossMinor && (
              <Button onClick={(e) => { e.stopPropagation(); onRefund(r); }}>Refund</Button>
            )}
            {onCancel && (r.status === 'pending' || r.status === 'approved') && (
              <Button onClick={(e) => { e.stopPropagation(); onCancel(r); }}>Cancel</Button>
            )}
          </div>
        ) }] : []),
      ]}
    />
  );
}

// MIN_PAYOUT matches the server's MinPayoutMinor (₹500).
const MIN_PAYOUT = 50000;

function PayoutDialog({ approved, onClose, onDone }) {
  const withStepUp = useStepUp();
  const partners = useMemo(() => {
    const m = new Map();
    for (const c of approved) if (!m.has(c.partnerId)) m.set(c.partnerId, `${c.partnerCode} · ${c.partnerName}`);
    return [...m.entries()].map(([value, label]) => ({ value: String(value), label }));
  }, [approved]);
  const [partnerId, setPartnerId] = useState(partners[0]?.value || '');
  const mine = approved.filter((c) => String(c.partnerId) === partnerId);
  const [picked, setPicked] = useState(() => new Set(mine.map((c) => c.id)));
  const [method, setMethod] = useState('upi');
  const [reference, setReference] = useState('');
  const [paidOn, setPaidOn] = useState(new Date().toISOString().slice(0, 10));
  const [note, setNote] = useState('');
  const [errors, setErrors] = useState({});
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const choosePartner = (v) => {
    setPartnerId(v);
    setPicked(new Set(approved.filter((c) => String(c.partnerId) === v).map((c) => c.id)));
  };
  const total = mine.filter((c) => picked.has(c.id)).reduce((s, c) => s + c.amountMinor, 0);
  const [deductions, setDeductions] = useState(0);
  useEffect(() => {
    if (!partnerId) return undefined;
    let live = true;
    api.get(`/partners/${partnerId}`).then((p) => live && setDeductions(p.deductions || 0)).catch(() => live && setDeductions(0));
    return () => {
      live = false;
    };
  }, [partnerId]);
  const net = total - deductions;

  const submit = async (e) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await withStepUp(() => api.post('/partner-payouts', { partnerId: Number(partnerId), commissionIds: [...picked], method, reference, note, paidOn }));
      toast.success('Payout recorded.');
      onDone();
    } catch (err) {
      if (err.code === 'CANCELLED') return;
      setErrors(err.fields || {});
      setError(err.fields ? 'Please correct the marked fields.' : err.message);
    } finally {
      setBusy(false);
    }
  };

  if (!partners.length) {
    return (
      <Modal title="Record a payout" onClose={onClose}>
        <p>No approved commissions are waiting for payment. Approve pending commissions first.</p>
      </Modal>
    );
  }
  return (
    <Modal title="Record a payout" onClose={onClose} wide>
      <form className="stack" onSubmit={submit} noValidate>
        <p className="muted">
          Record a payment you already made to the partner. The chosen commissions become paid, and refunds of earlier paid commissions are
          taken from it.
        </p>
        <Select label="Partner" value={partnerId} onChange={choosePartner} options={partners} />
        <fieldset className="stack">
          <legend>Approved commissions</legend>
          {mine.map((c) => (
            <Check
              key={c.id}
              checked={picked.has(c.id)}
              onChange={(on) => setPicked((s) => { const n = new Set(s); if (on) n.add(c.id); else n.delete(c.id); return n; })}
              label={`${c.businessName}: payment #${c.paymentNo}, ${money(c.amountMinor, c.currency)}`}
            />
          ))}
          {errors.commissionIds && <span className="error-text">{errors.commissionIds}</span>}
        </fieldset>
        <p>
          Commissions: {money(total)}
          {deductions > 0 && <> · Refunds to recover: −{money(deductions)}</>}
          <br />
          <strong>To pay: {money(net)}</strong>
        </p>
        {net < MIN_PAYOUT && <Notice kind="warn">A payout must be at least {money(MIN_PAYOUT)}. Wait until more commissions are approved.</Notice>}
        <div className="grid-2">
          <Select label="Paid by" value={method} onChange={setMethod} options={options(PAYOUT_METHOD)} error={errors.method} />
          <TextInput label="Payment reference" hint="UTR, cheque number, ..." value={reference} onChange={setReference} maxLength={100} error={errors.reference} />
          <TextInput label="Paid on" type="date" value={paidOn} onChange={setPaidOn} error={errors.paidOn} />
        </div>
        <TextArea label="Note" hint="Internal; the partner does not see it." value={note} onChange={setNote} maxLength={500} error={errors.note} />
        <Notice kind="error">{error}</Notice>
        <div className="row right">
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="primary" busy={busy} disabled={!picked.size || !reference.trim() || net < MIN_PAYOUT}>Record payout of {money(net)}</Button>
        </div>
      </form>
    </Modal>
  );
}

function Commissions({ canPay }) {
  const withStepUp = useStepUp();
  const [status, setStatus] = useState('pending');
  const { rows, error, reload } = useList(`/partner-commissions${query({ status })}`);
  const [selected, setSelected] = useState(new Set());
  const [busy, setBusy] = useState('');
  const [cancel, setCancel] = useState(null);
  const [refund, setRefund] = useState(null);
  const [payout, setPayout] = useState(null);

  const toggle = (id) => setSelected((s) => { const n = new Set(s); if (n.has(id)) n.delete(id); else n.add(id); return n; });
  const sync = async () => {
    setBusy('sync');
    try {
      const r = await api.post('/partner-commissions/sync');
      toast.success(
        `Commission run done: ${r.created} new, ${r.subscribed} leads marked subscribed${r.expired ? `, ${r.expired} leads expired` : ''}${r.noRule ? `, ${r.noRule} payments without a rule` : ''}.`,
      );
      reload();
    } catch (err) {
      toast.error(err.message);
    } finally {
      setBusy('');
    }
  };
  const approve = async () => {
    setBusy('approve');
    try {
      const r = await withStepUp(() => api.post('/partner-commissions/approve', { ids: [...selected] }));
      const left = selected.size - r.approved;
      toast.success(`${r.approved} commission${r.approved === 1 ? '' : 's'} approved.${left > 0 ? ` ${left} still in the refund hold.` : ''}`);
      setSelected(new Set());
      reload();
    } catch (err) {
      if (err.code !== 'CANCELLED') toast.error(err.message);
    } finally {
      setBusy('');
    }
  };
  const startPayout = async () => {
    try {
      setPayout(await api.get('/partner-commissions?status=approved'));
    } catch (err) {
      toast.error(err.message);
    }
  };

  return (
    <div className="stack">
      <p className="muted">
        Commissions are created every hour from verified subscription payments of shops linked to a lead. Each one can be approved once its
        refund hold ends. Record refunds of a shop&apos;s payment here (after refunding it with the payment provider): an unpaid commission is
        lowered, and a paid one is taken from the partner&apos;s next payout. A payout must be at least {money(MIN_PAYOUT)}.
      </p>
      <div className="row-between">
        <select className="select narrow" value={status} onChange={(e) => { setStatus(e.target.value); setSelected(new Set()); }} aria-label="Status">
          {options(COMMISSION_STATUS, 'All').map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
        </select>
        {canPay && (
          <div className="row">
            <Button onClick={sync} busy={busy === 'sync'}><RefreshCw size={16} aria-hidden="true" /> Run now</Button>
            <Button onClick={approve} busy={busy === 'approve'} disabled={!selected.size}>Approve selected ({selected.size})</Button>
            <Button variant="primary" onClick={startPayout}>Record payout</Button>
          </div>
        )}
      </div>
      <Notice kind="error">{error}</Notice>
      <CommissionsTable rows={rows || []} loading={!rows && !error} selected={selected} onToggle={toggle} onCancel={setCancel} onRefund={setRefund} canPay={canPay} />
      {refund && (
        <ActionDialog
          title="Record a refund"
          intro={`${refund.businessName}, payment #${refund.paymentNo}: ${money(refund.grossMinor, refund.currency)} paid${refund.refundedMinor ? `, ${money(refund.refundedMinor, refund.currency)} refunded already` : ''}. Enter what the shop got back. The partner sees the reason.`}
          fields={[
            { key: 'amount', label: 'Amount refunded (₹)', type: 'number', required: true, min: 0, initial: String((refund.grossMinor - refund.refundedMinor) / 100) },
            { key: 'note', label: 'Reason', type: 'textarea', required: true, maxLength: 300 },
          ]}
          submitLabel="Record refund"
          danger
          onSubmit={(v) => api.post(`/partner-commissions/${refund.id}/refund`, { amountMinor: Math.round(Number(v.amount) * 100), note: v.note })}
          onClose={() => setRefund(null)}
          onDone={(r) => {
            setRefund(null);
            toast.success(r?.recoverMinor > 0 ? `Refund recorded. ${money(r.recoverMinor)} will be taken from the partner's next payout.` : 'Refund recorded.');
            reload();
          }}
        />
      )}
      {cancel && (
        <ActionDialog
          title="Cancel commission"
          intro={`${cancel.businessName}: ${money(cancel.amountMinor, cancel.currency)} for ${cancel.partnerName}. The partner sees the reason.`}
          fields={[{ key: 'note', label: 'Reason', type: 'textarea', required: true, maxLength: 300 }]}
          submitLabel="Cancel commission"
          danger
          onSubmit={(v) => api.post(`/partner-commissions/${cancel.id}/cancel`, { note: v.note })}
          onClose={() => setCancel(null)}
          onDone={() => { setCancel(null); toast.success('Commission cancelled.'); reload(); }}
        />
      )}
      {payout && <PayoutDialog approved={payout} onClose={() => setPayout(null)} onDone={() => { setPayout(null); reload(); }} />}
    </div>
  );
}

export function PayoutsTable({ rows, loading, hidePartner }) {
  return (
    <Table
      loading={loading}
      rows={rows}
      empty="No payouts yet."
      columns={[
        { key: 'paidOn', label: 'Paid on', render: (r) => formatDate(r.paidOn), className: 'nowrap' },
        ...(hidePartner ? [] : [{ key: 'partner', label: 'Partner', render: (r) => <><span className="mono">{r.partnerCode}</span><div className="muted small">{r.partnerName}</div></> }]),
        { key: 'amount', label: 'Amount', className: 'right nowrap', render: (r) => (
          <>
            <strong>{money(r.amountMinor, r.currency)}</strong>
            {r.deductedMinor > 0 && <div className="muted small">after −{money(r.deductedMinor, r.currency)} refunds</div>}
          </>
        ) },
        { key: 'method', label: 'Method', render: (r) => PAYOUT_METHOD[r.method] || r.method },
        { key: 'reference', label: 'Reference', render: (r) => <span className="mono">{r.reference}</span> },
        { key: 'commissions', label: 'Commissions', className: 'right' },
        { key: 'note', label: 'Note', render: (r) => r.note || '' },
      ]}
    />
  );
}

function Payouts() {
  const { rows, error } = useList('/partner-payouts');
  return (
    <div className="stack">
      <Notice kind="error">{error}</Notice>
      <PayoutsTable rows={rows || []} loading={!rows && !error} />
    </div>
  );
}

const blankTier = (name, minCustomers, percent) => ({ name, minCustomers: String(minCustomers), percent: String(percent) });

// RuleDialog creates a commission rule, with optional tiers.
function RuleDialog({ onClose, onDone }) {
  const withStepUp = useStepUp();
  const [v, setV] = useState({
    name: '', kind: 'percent', amount: '20', tiered: true, payments: 'months', maxPayments: '3', months: '12', holdDays: '30', gst: '0',
    isDefault: false, note: '',
  });
  const [tiers, setTiers] = useState([blankTier('Bronze', 0, 20), blankTier('Silver', 10, 25), blankTier('Gold', 25, 30)]);
  const [errors, setErrors] = useState({});
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const set = (k) => (x) => setV((o) => ({ ...o, [k]: x }));
  const setTier = (i, k) => (x) => setTiers((ts) => ts.map((t, j) => (j === i ? { ...t, [k]: x } : t)));
  const tiered = v.kind === 'percent' && v.tiered;

  const submit = async (e) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    setErrors({});
    const body = {
      name: v.name, kind: v.kind, payments: v.payments, isDefault: v.isDefault, note: v.note,
      holdDays: Number(v.holdDays), gstBp: Math.round(Number(v.gst) * 100),
      ...(v.kind === 'fixed' ? { fixedMinor: Math.round(Number(v.amount) * 100) } : {}),
      ...(v.kind === 'percent' && !tiered ? { percentBp: Math.round(Number(v.amount) * 100) } : {}),
      ...(tiered ? { tiers: tiers.map((t) => ({ name: t.name, minCustomers: Number(t.minCustomers), percentBp: Math.round(Number(t.percent) * 100) })) } : {}),
      ...(v.payments === 'first_n' ? { maxPayments: Number(v.maxPayments) } : {}),
      ...(v.payments === 'months' ? { months: Number(v.months) } : {}),
    };
    try {
      await withStepUp(() => api.post('/partner-rules', body));
      onDone();
    } catch (err) {
      if (err.code === 'CANCELLED') return;
      setErrors(err.fields || {});
      setError(err.fields ? 'Please correct the marked fields.' : err.message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal title="New commission rule" onClose={onClose} wide>
      <form className="stack" onSubmit={submit} noValidate>
        <p className="muted">What a partner earns for each qualifying verified subscription payment of a shop they referred.</p>
        <TextInput label="Name" value={v.name} onChange={set('name')} maxLength={80} error={errors.name} hint='For example "Launch 2027"' />
        <div className="grid-2">
          <Select label="Type" value={v.kind} onChange={set('kind')} error={errors.kind}
            options={[{ value: 'percent', label: 'Percentage of the payment' }, { value: 'fixed', label: 'Fixed amount' }]} />
          {!tiered && (
            <TextInput label={v.kind === 'fixed' ? 'Amount (₹)' : 'Percentage'} type="number" min={0} value={v.amount} onChange={set('amount')}
              error={errors.fixedMinor || errors.percentBp} />
          )}
        </div>
        {v.kind === 'percent' && <Check label="Tiers: the rate rises with the partner's successful customers" checked={v.tiered} onChange={set('tiered')} />}
        {tiered && (
          <fieldset className="stack">
            <legend>Tiers</legend>
            {tiers.map((t, i) => (
              <div className="grid-3" key={i}>
                <TextInput label="Tier name" value={t.name} onChange={setTier(i, 'name')} maxLength={20} />
                <TextInput label="From customers" type="number" min={0} value={t.minCustomers} onChange={setTier(i, 'minCustomers')} disabled={i === 0}
                  hint={i === 0 ? 'The first tier starts at 0' : undefined} />
                <TextInput label="Percentage" type="number" min={0} value={t.percent} onChange={setTier(i, 'percent')} />
              </div>
            ))}
            <div className="row">
              {tiers.length < 5 && <Button onClick={() => setTiers((ts) => [...ts, blankTier('', '', '')])}>Add tier</Button>}
              {tiers.length > 2 && <Button onClick={() => setTiers((ts) => ts.slice(0, -1))}>Remove last tier</Button>}
            </div>
            {errors.tiers && <span className="error-text">{errors.tiers}</span>}
          </fieldset>
        )}
        <div className="grid-2">
          <Select label="Which payments earn" value={v.payments} onChange={set('payments')} error={errors.payments}
            options={[
              { value: 'months', label: 'Payments in the first N months' },
              { value: 'first', label: 'First payment only' },
              { value: 'first_n', label: 'The first N payments' },
              { value: 'every', label: 'Every payment' },
            ]} />
          {v.payments === 'months' && <TextInput label="Months" type="number" min={1} max={60} value={v.months} onChange={set('months')} error={errors.months}
            hint="Counted from the shop's first payment after the referral" />}
          {v.payments === 'first_n' && <TextInput label="Payments" type="number" min={2} max={120} value={v.maxPayments} onChange={set('maxPayments')} error={errors.maxPayments} />}
        </div>
        <div className="grid-2">
          <TextInput label="GST included in payments (%)" type="number" min={0} max={28} value={v.gst} onChange={set('gst')} error={errors.gstBp}
            hint="The percentage is worked out on the payment without this GST. Keep 0 while MintoBill does not charge GST." />
          <TextInput label="Refund hold (days)" type="number" min={0} max={180} value={v.holdDays} onChange={set('holdDays')} error={errors.holdDays}
            hint="A commission can be approved only this long after the payment." />
        </div>
        <Check label="Make this the default rule" checked={v.isDefault} onChange={set('isDefault')} />
        <TextArea label="Note" value={v.note} onChange={set('note')} maxLength={500} error={errors.note} />
        <Notice kind="error">{error}</Notice>
        <div className="row right">
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="primary" busy={busy}>Create rule</Button>
        </div>
      </form>
    </Modal>
  );
}

function Rules({ canPay }) {
  const withStepUp = useStepUp();
  const { rows, error, reload } = useList('/partner-rules');
  const [adding, setAdding] = useState(false);
  const patch = async (r, body, msg) => {
    try {
      await withStepUp(() => api.patch(`/partner-rules/${r.id}`, body));
      toast.success(msg);
      reload();
    } catch (err) {
      if (err.code !== 'CANCELLED') toast.error(err.message);
    }
  };
  const noDefault = rows && !rows.some((r) => r.isDefault);
  return (
    <div className="stack">
      <p className="muted">
        A commission is calculated with the partner&apos;s own rule, or else the default rule. A rule&apos;s terms never change once made; to change
        rates, make a new rule and set it as the default. Commissions already made keep the rule they used; payments that have no commission yet
        use the rule in force when the hourly run picks them up. With tiers, a partner&apos;s rate is the tier reached by their successful
        customers (referred shops with a payment past its hold that was not refunded in full) when each payment is made.
      </p>
      {noDefault && <Notice kind="warn">No default rule is set: verified payments wait without a commission until one is.</Notice>}
      {canPay && (
        <div className="row right">
          <Button variant="primary" onClick={() => setAdding(true)}>New rule</Button>
        </div>
      )}
      <Notice kind="error">{error}</Notice>
      <Table
        loading={!rows && !error}
        rows={rows || []}
        empty="No commission rules yet."
        columns={[
          { key: 'name', label: 'Rule', render: (r) => <><strong>{r.name}</strong>{r.isDefault && <> <span className="badge badge-brand">default</span></>}{r.note && <div className="muted small">{r.note}</div>}</> },
          { key: 'terms', label: 'Pays', render: (r) => ruleText(r) },
          { key: 'active', label: 'Status', render: (r) => <StatusBadge status={r.active ? 'active' : 'expired'} /> },
          { key: 'partners', label: 'Partners on it', className: 'right' },
          { key: 'commissions', label: 'Commissions', className: 'right' },
          ...(canPay ? [{ key: 'act', label: '', render: (r) => (
            <div className="row">
              {!r.isDefault && r.active && <Button onClick={() => patch(r, { isDefault: true }, 'Default rule changed.')}>Make default</Button>}
              {!r.isDefault && <Button onClick={() => patch(r, { active: !r.active }, r.active ? 'Rule switched off.' : 'Rule switched on.')}>{r.active ? 'Switch off' : 'Switch on'}</Button>}
            </div>
          ) }] : []),
        ]}
      />
      {adding && <RuleDialog onClose={() => setAdding(false)} onDone={() => { setAdding(false); toast.success('Rule created.'); reload(); }} />}
    </div>
  );
}

function Report() {
  const navigate = useNavigate();
  const [r, setR] = useState(null);
  const [error, setError] = useState('');
  useEffect(() => {
    api.get('/partner-report').then(setR).catch((err) => setError(err.message));
  }, []);
  if (error) return <Notice kind="error">{error}</Notice>;
  if (!r) return <p className="muted">Loading…</p>;
  const leads = Object.values(r.leads).reduce((a, b) => a + b, 0);
  return (
    <div className="stack">
      <div className="stat-grid">
        <StatCard icon={Handshake} label="Approved partners" value={r.applications.approved || 0} />
        <StatCard icon={Users} label="Applications waiting" value={r.applications.pending || 0} tone="amber" />
        <StatCard icon={ClipboardList} label="Leads / subscribed" value={`${leads} / ${r.leads.subscribed || 0}`} />
        <StatCard icon={BadgeIndianRupee} label="Commission earned" value={money(r.money.earned)} />
        <StatCard icon={Wallet} label="Unpaid (pending + approved)" value={money(r.money.pending + r.money.approved)} tone="amber" />
        <StatCard icon={Wallet} label="Paid out" value={money(r.money.paid)} />
        <StatCard icon={Wallet} label="In refund hold" value={money(r.money.onHold)} />
        <StatCard icon={Wallet} label="Refunds to recover" value={money(r.money.deductions)} tone={r.money.deductions ? 'amber' : undefined} />
      </div>
      <h2>Last 12 months</h2>
      <Table
        rows={[...r.months].reverse()}
        rowKey={(m) => m.month}
        columns={[
          { key: 'month', label: 'Month' },
          { key: 'leads', label: 'Leads', className: 'right' },
          { key: 'converted', label: 'Subscribed (by lead month)', className: 'right' },
          { key: 'earned', label: 'Commission earned', render: (m) => money(m.earned), className: 'right' },
        ]}
      />
      <h2>Leads by status</h2>
      <p>{Object.entries(LEAD_STATUS).map(([k, l]) => `${l}: ${r.leads[k] || 0}`).join(' · ')}</p>
      <h2>Partner performance</h2>
      <Table
        rows={r.partners}
        onRowClick={(p) => navigate(`/partners/${p.id}`)}
        empty="No partners yet."
        columns={[
          { key: 'code', label: 'Partner ID', render: (p) => <span className="mono">{p.code}</span> },
          { key: 'name', label: 'Name' },
          { key: 'status', label: 'Status', render: (p) => <StatusBadge status={p.status} /> },
          { key: 'leads', label: 'Leads', className: 'right' },
          { key: 'converted', label: 'Subscribed', className: 'right' },
          { key: 'rate', label: 'Conversion', render: (p) => (p.leads ? `${Math.round((p.converted / p.leads) * 100)}%` : '-'), className: 'right' },
          { key: 'earned', label: 'Earned', render: (p) => money(p.earned), className: 'right nowrap' },
          { key: 'paid', label: 'Paid', render: (p) => money(p.paid), className: 'right nowrap' },
        ]}
      />
    </div>
  );
}

// Partners: the marketing partner program (applications, partners, leads,
// commissions, payouts, rules and reports).
export default function Partners() {
  const { can } = useSession();
  const [params, setParams] = useSearchParams();
  const tab = TABS.some((t) => t.key === params.get('tab')) ? params.get('tab') : 'applications';
  const canManage = can('partners:manage');
  const canPay = can('partners:payouts');
  return (
    <div className="stack">
      <PageHeader title="Marketing partners" />
      <Tabs tabs={TABS} value={tab} onChange={(t) => setParams({ tab: t }, { replace: true })} />
      {tab === 'applications' && <Applications />}
      {tab === 'partners' && <PartnerList />}
      {tab === 'leads' && <Leads canManage={canManage} />}
      {tab === 'commissions' && <Commissions canPay={canPay} />}
      {tab === 'payouts' && <Payouts />}
      {tab === 'rules' && <Rules canPay={canPay} />}
      {tab === 'report' && <Report />}
    </div>
  );
}
