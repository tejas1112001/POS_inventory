import { useCallback, useEffect, useState } from 'react';
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom';
import { ArrowLeft, Copy, Loader2, Pencil, StopCircle, Trash2 } from 'lucide-react';
import Pagination from '@/components/kit/Pagination';
import SegmentedControl from '@/components/kit/SegmentedControl';
import { SectionCard } from '@/components/shared/section-card';
import { Button } from '@/components/ui/button';
import { InlineAlert } from '@/components/feedback/InlineAlert';
import { useConfirm } from '@/components/feedback/ConfirmDialog';
import { usePermission } from '@/context/PermissionContext';
import { RECIPIENT_STATUS } from '@/lib/campaigns';
import { formatDateTime } from '@/lib/format';
import { api } from '@/services/api';
import { toast } from '../../shared/toast/store';
import CampaignEditor from './CampaignEditor';
import { CampaignBadge } from './Campaigns';

// CampaignPage opens /campaigns/new (?copy=id copies a campaign) and
// /campaigns/:id: a draft in the editor, anything else as its report.
export default function CampaignPage() {
  const { id } = useParams();
  const location = useLocation();
  const { hasPermission } = usePermission();
  const copyId = id === 'new' ? new URLSearchParams(location.search).get('copy') : null;
  const [campaign, setCampaign] = useState(null);
  const [error, setError] = useState(null);
  const load = useCallback(() => {
    const target = id === 'new' ? copyId : id;
    if (!target) return Promise.resolve();
    return api
      .get(`/api/campaigns/${target}`, { quiet: true })
      .then(setCampaign)
      .catch(setError);
  }, [id, copyId]);
  useEffect(() => {
    setCampaign(null);
    load();
  }, [load, location.state]);

  if (error) return <InlineAlert>{error.message}</InlineAlert>;
  if (id === 'new') {
    if (copyId && !campaign) return <Loader2 className="mx-auto size-6 animate-spin text-muted-foreground" aria-label="Loading" />;
    return <CampaignEditor key={`new-${copyId || ''}`} copyOf={campaign} />;
  }
  if (!campaign) return <Loader2 className="mx-auto size-6 animate-spin text-muted-foreground" aria-label="Loading" />;
  if (campaign.status === 'draft' && hasPermission('campaigns', 'manage')) return <CampaignEditor key={campaign.id} campaign={campaign} />;
  return <CampaignReport campaign={campaign} reload={load} />;
}

function Stat({ label, value, hint }) {
  return (
    <div className="rounded-xl border bg-card p-3" title={hint}>
      <p className="text-xs font-medium text-muted-foreground">{label}</p>
      <p className="text-2xl font-extrabold tabular-nums">{value}</p>
    </div>
  );
}

const FILTERS = [
  { value: '', label: 'All' },
  { value: 'sent', label: 'Sent' },
  { value: 'waiting', label: 'Waiting' },
  { value: 'failed', label: 'Failed' },
  { value: 'bounced', label: 'Bounced' },
  { value: 'skipped', label: 'Skipped' },
];

function CampaignReport({ campaign: c, reload }) {
  const navigate = useNavigate();
  const confirm = useConfirm();
  const { hasPermission } = usePermission();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(null);
  const [preview, setPreview] = useState(null);
  const active = c.status === 'sending' || c.status === 'scheduled';

  // A sending campaign refreshes itself every 20 seconds.
  useEffect(() => {
    if (c.status !== 'sending') return undefined;
    const t = setInterval(reload, 20000);
    return () => clearInterval(t);
  }, [c.status, reload]);

  useEffect(() => {
    api
      .post('/api/campaigns/preview', { subject: c.subject, html: c.html }, { quiet: true })
      .then(setPreview)
      .catch(() => {});
  }, [c.subject, c.html]);

  const act = async (kind) => {
    const ask =
      kind === 'cancel' && c.status === 'sending'
        ? { title: 'Stop this campaign?', body: 'Customers who have not been emailed yet are skipped. Emails already sent cannot be called back.', confirmLabel: 'Stop sending', destructive: true }
        : kind === 'cancel'
          ? { title: 'Unschedule this campaign?', body: 'It goes back to a draft you can change and send again.', confirmLabel: 'Unschedule' }
          : { title: 'Delete this campaign?', body: 'It has not been sent, so nothing else changes.', confirmLabel: 'Delete', destructive: true };
    if (!(await confirm(ask))) return;
    setBusy(true);
    try {
      if (kind === 'delete') {
        await api.delete(`/api/campaigns/${c.id}`, { quiet: true });
        navigate('/campaigns');
        return;
      }
      await api.post(`/api/campaigns/${c.id}/cancel`, {}, { quiet: true });
      toast.success(c.status === 'sending' ? 'Campaign stopped.' : 'Campaign unscheduled.');
      await reload();
    } catch (err) {
      setError(err);
    } finally {
      setBusy(false);
    }
  };

  const s = c.stats;
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <Button asChild variant="ghost" size="sm">
          <Link to="/campaigns">
            <ArrowLeft className="size-4" aria-hidden="true" /> Campaigns
          </Link>
        </Button>
        <h2 className="mr-auto text-lg font-bold">{c.name}</h2>
        <CampaignBadge status={c.status} />
        {hasPermission('campaigns', 'manage') && (
          <Button asChild variant="outline" size="sm">
            <Link to={`/campaigns/new?copy=${c.id}`}>
              <Copy className="size-4" aria-hidden="true" /> Copy
            </Link>
          </Button>
        )}
        {active && hasPermission('campaigns', 'send') && (
          <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => act('cancel')}>
            {c.status === 'sending' ? <StopCircle className="size-4" aria-hidden="true" /> : <Pencil className="size-4" aria-hidden="true" />}
            {c.status === 'sending' ? 'Stop sending' : 'Unschedule'}
          </Button>
        )}
        {(c.status === 'draft' || (c.status === 'cancelled' && s.total === 0)) && hasPermission('campaigns', 'manage') && (
          <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => act('delete')}>
            <Trash2 className="size-4" aria-hidden="true" /> Delete
          </Button>
        )}
      </div>
      {error && <InlineAlert onClose={() => setError(null)}>{error.message}</InlineAlert>}
      {c.status === 'scheduled' && <InlineAlert kind="info">Scheduled for {formatDateTime(c.scheduledAt)}. The customers are chosen when it starts.</InlineAlert>}
      {c.status === 'sending' && (
        <InlineAlert kind="info">
          Sending a few emails a minute through your shop&apos;s email, within its daily limit. This page refreshes on its own.
        </InlineAlert>
      )}

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
        <Stat label="Customers" value={s.total} />
        <Stat label="Sent" value={s.sent} hint={RECIPIENT_STATUS.sent.hint} />
        <Stat label="Waiting" value={s.waiting} hint={RECIPIENT_STATUS.pending.hint} />
        <Stat label="Failed" value={s.failed} hint={RECIPIENT_STATUS.failed.hint} />
        <Stat label="Bounced" value={s.bounced} hint={RECIPIENT_STATUS.bounced.hint} />
        <Stat label="Skipped" value={s.skipped} hint={RECIPIENT_STATUS.skipped.hint} />
      </div>
      <p className="text-xs text-muted-foreground">
        Sent means your mail server accepted the email. It cannot tell whether the email reached the inbox; some bounces arrive later as replies in
        your mailbox.
      </p>

      <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <Recipients campaign={c} />
        <SectionCard title="The email">
          <dl className="mb-3 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-sm">
            <dt className="text-muted-foreground">Subject</dt>
            <dd className="font-medium">{c.subject}</dd>
            <dt className="text-muted-foreground">Created</dt>
            <dd>
              {formatDateTime(c.createdAt)} · {c.createdBy}
            </dd>
            {c.startedAt && (
              <>
                <dt className="text-muted-foreground">Started</dt>
                <dd>
                  {formatDateTime(c.startedAt)}
                  {c.sentBy ? ` · ${c.sentBy}` : ''}
                </dd>
              </>
            )}
            {c.finishedAt && (
              <>
                <dt className="text-muted-foreground">Finished</dt>
                <dd>{formatDateTime(c.finishedAt)}</dd>
              </>
            )}
          </dl>
          <div className="rounded-lg border bg-muted p-2">
            <iframe title="Email preview" sandbox="" srcDoc={preview?.html || ''} className="h-[560px] w-full rounded bg-white" />
          </div>
        </SectionCard>
      </div>
    </div>
  );
}

function Recipients({ campaign }) {
  const [status, setStatus] = useState('');
  const [search, setSearch] = useState('');
  const [page, setPage] = useState(1);
  const [rows, setRows] = useState([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    let live = true;
    setLoading(true);
    const t = setTimeout(() => {
      const q = new URLSearchParams({ page: String(page), limit: '25' });
      if (status) q.set('status', status);
      if (search.trim()) q.set('search', search.trim());
      api
        .get(`/api/campaigns/${campaign.id}/recipients?${q}`, { quiet: true })
        .then((r) => {
          if (!live) return;
          setRows(r?.data || []);
          setTotal(r?.pagination?.total ?? 0);
        })
        .catch(() => {})
        .finally(() => live && setLoading(false));
    }, 200);
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, [campaign, status, search, page]);
  return (
    <SectionCard title="Customers">
      <div className="space-y-3">
        <SegmentedControl
          label="Show"
          value={status}
          onChange={(v) => {
            setStatus(v);
            setPage(1);
          }}
          options={FILTERS}
        />
        <input
          type="search"
          aria-label="Search customers"
          placeholder="Search name or email…"
          className="h-11 w-full rounded-lg border border-input bg-card px-3 text-base outline-none focus-visible:border-primary sm:h-9 sm:text-sm"
          value={search}
          onChange={(e) => {
            setSearch(e.target.value);
            setPage(1);
          }}
        />
        <ul className="divide-y rounded-lg border">
          {loading && (
            <li className="p-4 text-center">
              <Loader2 className="mx-auto size-5 animate-spin text-muted-foreground" aria-label="Loading" />
            </li>
          )}
          {!loading && rows.length === 0 && (
            <li className="p-4 text-center text-sm text-muted-foreground">
              {campaign.status === 'scheduled' ? 'The customers are chosen when the campaign starts.' : 'No customers here.'}
            </li>
          )}
          {!loading &&
            rows.map((r) => (
              <li key={r.customerId} className="flex items-start gap-3 px-3 py-2">
                <span className="min-w-0 flex-1">
                  <Link to={`/customers/${r.customerId}`} className="block truncate text-sm font-medium hover:underline">
                    {r.name}
                  </Link>
                  <span className="block truncate text-xs text-muted-foreground">{r.email}</span>
                  {r.error && <span className="block text-xs text-danger-fg">{r.error}</span>}
                </span>
                <span className="text-right text-xs">
                  <span className="block font-semibold" title={RECIPIENT_STATUS[r.status]?.hint}>
                    {RECIPIENT_STATUS[r.status]?.label || r.status}
                  </span>
                  {r.doneAt && <span className="block text-muted-foreground">{formatDateTime(r.doneAt)}</span>}
                </span>
              </li>
            ))}
        </ul>
        <Pagination label="Customers" total={total} page={page} size={25} onPage={setPage} className="rounded-lg border" />
      </div>
    </SectionCard>
  );
}
