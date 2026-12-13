import { useCallback, useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { api } from '../api';
import { useSession } from '../session';
import ActionDialog from '../components/ActionDialog';
import { Button, Facts, Modal, Notice, PageHeader, StatusBadge, Table } from '../components/ui';
import { formatDateTime, money } from '../lib/format';
import { CATEGORY, EXPERIENCE, PARTNER_TYPE, pct, ruleText } from '../lib/partners';
import { CommissionsTable, LeadDialog, LeadsTable, PayoutsTable } from './Partners';
import { toast } from '../../../shared/toast/store';

// SetupLinkModal shows a set-password link once, to copy into WhatsApp or
// a message (the partner also gets it by email).
function SetupLinkModal({ link, onClose }) {
  const [copied, setCopied] = useState(false);
  return (
    <Modal title="Set-password link" onClose={onClose}>
      <div className="stack">
        <p>The partner was emailed a link. You can also send this one; it works once, until {formatDateTime(link.expiresAt)}. It is shown only now.</p>
        <input className="input mono" readOnly value={link.setupLink} onFocus={(e) => e.target.select()} aria-label="Set-password link" />
        <div className="row right">
          <Button onClick={async () => { await navigator.clipboard?.writeText(link.setupLink); setCopied(true); }}>{copied ? 'Copied' : 'Copy link'}</Button>
          <Button variant="primary" onClick={onClose}>Done</Button>
        </div>
      </div>
    </Modal>
  );
}

export default function PartnerDetail() {
  const { id } = useParams();
  const { can } = useSession();
  const canManage = can('partners:manage');
  const canPay = can('partners:payouts');
  const [p, setP] = useState(null);
  const [rules, setRules] = useState([]);
  const [error, setError] = useState('');
  const [dialog, setDialog] = useState('');
  const [link, setLink] = useState(null);
  const [lead, setLead] = useState(null);
  const [leads, setLeads] = useState(null);

  const load = useCallback(() => {
    setError('');
    api.get(`/partners/${encodeURIComponent(id)}`).then(setP).catch((err) => setError(err.message));
    api.get(`/partner-leads?partner=${encodeURIComponent(id)}`).then(setLeads).catch((err) => setError(err.message));
  }, [id]);
  useEffect(load, [load]);
  useEffect(() => {
    if (canPay) api.get('/partner-rules').then((r) => setRules((r || []).filter((x) => x.active))).catch(() => {});
  }, [canPay]);

  if (error && !p) return <Notice kind="error">{error}</Notice>;
  if (!p) return <p className="muted">Loading…</p>;

  const done = (msg) => (result) => {
    setDialog('');
    if (result?.setupLink) setLink(result);
    toast.success(msg);
    load();
  };

  return (
    <div className="stack">
      <Link to="/partners?tab=partners" className="back-link">← Partners</Link>
      <PageHeader
        title={<>{p.name} {p.code && <span className="mono muted">{p.code}</span>} <StatusBadge status={p.status} /></>}
        actions={
          <>
            {canManage && p.status === 'pending' && <Button variant="primary" onClick={() => setDialog('approve')}>Approve</Button>}
            {canManage && p.status === 'pending' && <Button variant="danger" onClick={() => setDialog('reject')}>Reject</Button>}
            {canManage && p.status === 'approved' && <Button onClick={() => setDialog('setup')}>New set-password link</Button>}
            {canManage && p.status === 'approved' && <Button variant="danger" onClick={() => setDialog('suspend')}>Suspend</Button>}
            {canManage && p.status === 'suspended' && <Button variant="primary" onClick={() => setDialog('reactivate')}>Reactivate</Button>}
            {canPay && (p.status === 'approved' || p.status === 'suspended') && <Button onClick={() => setDialog('rule')}>Commission rule</Button>}
          </>
        }
      />
      <Notice kind="error">{error}</Notice>

      <div className="grid-2">
        <section className="card stack">
          <h2>Application</h2>
          <Facts
            items={[
              ['Email', p.email],
              ['Email verified', p.emailVerifiedAt ? formatDateTime(p.emailVerifiedAt) : 'No (applied before email codes)'],
              ['Mobile', p.phone],
              ['Location', `${p.city}, ${p.state}`],
              ['Partner type', PARTNER_TYPE[p.partnerType] || p.partnerType],
              ['Experience', EXPERIENCE[p.experience] || p.experience],
              ['Company', p.company],
              ['Can approach', (p.categories || []).map((c) => CATEGORY[c] || c).join(', ')],
              // Applicant-entered: shown as text, never as a link.
              ['Social profile', p.socialUrl && <span className="mono small">{p.socialUrl}</span>],
              ['Applied', formatDateTime(p.createdAt)],
            ]}
          />
          <h3>How they will reach businesses</h3>
          <p className="pre-wrap">{p.approach}</p>
        </section>
        <section className="card stack">
          <h2>Account</h2>
          <Facts
            items={[
              ['Partner ID', p.code && <span className="mono">{p.code}</span>],
              ['Referral link', p.referralLink && <span className="mono small">{p.referralLink}</span>],
              ['Reviewed', p.reviewedAt && `${formatDateTime(p.reviewedAt)}${p.reviewedBy ? ` by ${p.reviewedBy}` : ''}`],
              ['Review note', p.reviewNote],
              ['Password set', p.status === 'approved' || p.status === 'suspended' ? (p.passwordSet ? 'Yes' : 'Not yet') : null],
              ['Last login', p.lastLoginAt && formatDateTime(p.lastLoginAt)],
              ['Commission rule', p.code ? `${p.rule ? `${p.rule.name}: ${ruleText(p.rule)}` : 'None set'}${p.ruleId ? ' (partner rule)' : p.rule ? ' (default)' : ''}` : null],
            ]}
          />
          <h3>Totals</h3>
          <Facts
            items={[
              ['Leads', p.leads],
              ['Subscribed', p.converted],
              ['Successful customers', p.customers],
              ['Tier', p.tier && `${p.tier.name} (${pct(p.tier.percentBp)})${p.tier.next ? `, ${p.tier.toNext} more for ${p.tier.next.name}` : ', top tier'}`],
              ['Earned', money(p.earned)],
              ['Unpaid', money(p.unpaid)],
              ['Paid', money(p.paid)],
              ['Refunds to recover', p.deductions > 0 ? money(p.deductions) : null],
            ]}
          />
        </section>
      </div>

      <h2>Leads</h2>
      <LeadsTable rows={leads || []} loading={!leads} hidePartner onOpen={setLead} />
      <h2>Commissions</h2>
      <CommissionsTable rows={p.commissions || []} hidePartner canPay={false} />
      <h2>Payouts</h2>
      <PayoutsTable rows={p.payouts || []} hidePartner />
      <h2>Last 6 months</h2>
      <Table
        rows={[...(p.months || [])].reverse()}
        rowKey={(m) => m.month}
        columns={[
          { key: 'month', label: 'Month' },
          { key: 'leads', label: 'Leads', className: 'right' },
          { key: 'converted', label: 'Subscribed', className: 'right' },
          { key: 'earned', label: 'Earned', render: (m) => money(m.earned), className: 'right' },
        ]}
      />

      {lead && <LeadDialog lead={lead} canManage={canManage} onClose={() => setLead(null)} onSaved={() => { setLead(null); load(); }} />}
      {link && <SetupLinkModal link={link} onClose={() => setLink(null)} />}
      {dialog === 'approve' && (
        <ActionDialog
          title={`Approve ${p.name}`}
          intro="The partner gets a partner ID and an email with a link to set their password."
          fields={[{ key: 'note', label: 'Internal note', type: 'textarea', maxLength: 500 }]}
          submitLabel="Approve"
          onSubmit={(v) => api.post(`/partners/${p.id}/approve`, { note: v.note })}
          onClose={() => setDialog('')}
          onDone={done('Partner approved.')}
        />
      )}
      {dialog === 'reject' && (
        <ActionDialog
          title={`Reject ${p.name}`}
          intro="The applicant gets a polite email. The reason stays internal."
          fields={[{ key: 'note', label: 'Reason (internal)', type: 'textarea', required: true, maxLength: 500 }]}
          submitLabel="Reject"
          danger
          onSubmit={(v) => api.post(`/partners/${p.id}/reject`, { note: v.note })}
          onClose={() => setDialog('')}
          onDone={done('Application rejected.')}
        />
      )}
      {dialog === 'setup' && (
        <ActionDialog
          title="New set-password link"
          intro="Earlier links stop working. A new link is emailed, and you get one to copy."
          submitLabel="Send new link"
          onSubmit={() => api.post(`/partners/${p.id}/setup-link`)}
          onClose={() => setDialog('')}
          onDone={done('New link sent.')}
        />
      )}
      {dialog === 'suspend' && (
        <ActionDialog
          title={`Suspend ${p.name}`}
          intro="The partner is signed out and cannot sign in. Payments of their shops earn no commission until you reactivate them; they are picked up then."
          fields={[{ key: 'note', label: 'Reason', type: 'textarea', required: true, maxLength: 500 }]}
          submitLabel="Suspend"
          danger
          onSubmit={(v) => api.post(`/partners/${p.id}/suspend`, { note: v.note })}
          onClose={() => setDialog('')}
          onDone={done('Partner suspended.')}
        />
      )}
      {dialog === 'reactivate' && (
        <ActionDialog
          title={`Reactivate ${p.name}`}
          fields={[{ key: 'note', label: 'Note', type: 'textarea', maxLength: 500 }]}
          submitLabel="Reactivate"
          onSubmit={(v) => api.post(`/partners/${p.id}/reactivate`, { note: v.note })}
          onClose={() => setDialog('')}
          onDone={done('Partner reactivated.')}
        />
      )}
      {dialog === 'rule' && (
        <ActionDialog
          title="Commission rule for this partner"
          intro="Without a partner rule, the default rule applies. Commissions already made keep their rule."
          fields={[{
            key: 'ruleId', label: 'Rule', type: 'select', initial: p.ruleId ? String(p.ruleId) : '',
            options: [{ value: '', label: 'Use the default rule' }, ...rules.map((r) => ({ value: String(r.id), label: `${r.name}: ${ruleText(r)}` }))],
          }]}
          submitLabel="Save"
          onSubmit={(v) => api.put(`/partners/${p.id}/rule`, { ruleId: v.ruleId ? Number(v.ruleId) : null })}
          onClose={() => setDialog('')}
          onDone={done('Commission rule saved.')}
        />
      )}
    </div>
  );
}
