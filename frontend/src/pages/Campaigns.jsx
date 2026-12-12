import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { Ban, Loader2, Mail, MailCheck, MailX, Plus, Users } from 'lucide-react';
import Pagination from '@/components/kit/Pagination';
import StatCard from '@/components/kit/StatCard';
import { SectionCard } from '@/components/shared/section-card';
import { Button } from '@/components/ui/button';
import { InlineAlert } from '@/components/feedback/InlineAlert';
import { SelectField } from '@/components/settings/FormKit';
import { usePermission } from '@/context/PermissionContext';
import { CAMPAIGN_STATUS, plural } from '@/lib/campaigns';
import { formatDateTime } from '@/lib/format';
import { cn } from '@/lib/utils';
import { api } from '@/services/api';

const PAGE = 20;
const TONES = {
  success: 'bg-success-bg text-success-fg',
  warning: 'bg-warning-bg text-warning-fg',
  danger: 'bg-danger-bg text-danger-fg',
  info: 'bg-info-bg text-info-fg',
  muted: 'bg-muted text-muted-foreground',
};

export function CampaignBadge({ status }) {
  const s = CAMPAIGN_STATUS[status] || { label: status, tone: 'muted' };
  return <span className={cn('inline-flex items-center whitespace-nowrap rounded-md px-2.5 py-1 text-xs leading-none font-semibold', TONES[s.tone])}>{s.label}</span>;
}

// SenderAlert says why campaigns cannot be sent yet (the shop's own email
// is not set up, off, or failing).
export function SenderAlert({ sender }) {
  if (!sender || sender.ready) return null;
  return (
    <InlineAlert kind="warning" title="Campaigns are sent from your shop's own email account">
      {sender.reason}{' '}
      <Link to="/settings?tab=email" className="font-semibold underline underline-offset-2">
        Open email settings
      </Link>
    </InlineAlert>
  );
}

// Campaigns: the shop's email campaigns (history and basic numbers).
export default function Campaigns() {
  const { hasPermission } = usePermission();
  const canCreate = hasPermission('campaigns', 'manage');
  const [overview, setOverview] = useState(null);
  const [status, setStatus] = useState('');
  const [page, setPage] = useState(1);
  const [rows, setRows] = useState([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(null);

  useEffect(() => {
    api.get('/api/campaigns/overview', { quiet: true }).then(setOverview).catch(setError);
  }, []);

  useEffect(() => {
    let live = true;
    setLoading(true);
    const q = new URLSearchParams({ page: String(page), limit: String(PAGE) });
    if (status) q.set('status', status);
    api
      .get(`/api/campaigns?${q}`, { quiet: true })
      .then((r) => {
        if (!live) return;
        setRows(r?.data || []);
        setTotal(r?.pagination?.total ?? 0);
        setError(null);
      })
      .catch((err) => live && setError(err))
      .finally(() => live && setLoading(false));
    return () => {
      live = false;
    };
  }, [page, status]);

  const last = overview?.last30;
  return (
    <div className="space-y-4">
      <SenderAlert sender={overview?.sender} />
      {overview && (
        <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
          <StatCard icon={Users} label="Can get offers by email" value={overview.eligible} hint={`of ${plural(overview.customers, 'customer')} with an email`} />
          <StatCard icon={MailCheck} label="Sent (30 days)" value={last?.sent ?? 0} hint={`${plural(overview.campaigns30, 'campaign')}`} />
          <StatCard icon={MailX} tone="danger" label="Failed or bounced (30 days)" value={(last?.failed ?? 0) + (last?.bounced ?? 0)} />
          <StatCard icon={Ban} tone="amber" label="Unsubscribed (30 days)" value={overview.unsubscribed} />
        </div>
      )}

      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="w-44">
          <SelectField
            id="campaign-status"
            label="Status"
            value={status}
            onChange={(v) => {
              setStatus(v);
              setPage(1);
            }}
            options={[{ value: '', label: 'Any' }, ...Object.entries(CAMPAIGN_STATUS).map(([value, s]) => ({ value, label: s.label }))]}
          />
        </div>
        {canCreate && (
          <Button asChild className="max-sm:h-11">
            <Link to="/campaigns/new">
              <Plus className="size-4" aria-hidden="true" /> New campaign
            </Link>
          </Button>
        )}
      </div>

      <p className="text-sm text-muted-foreground">
        Email offers, festival greetings and news to customers who agreed to receive them (tick &quot;Agrees to receive offers by email&quot; on the
        customer). Every email has an unsubscribe link. &quot;Sent&quot; means your mail server accepted the email; it cannot tell whether it reached the
        inbox.
      </p>

      {error && <InlineAlert>{error.message}</InlineAlert>}

      <SectionCard>
        <div className="overflow-x-auto pt-2">
          <table className="w-full text-sm">
            <thead className="text-left text-xs uppercase tracking-wide text-muted-foreground">
              <tr>
                <th scope="col" className="px-3 py-2 font-medium">Campaign</th>
                <th scope="col" className="px-3 py-2 font-medium">Status</th>
                <th scope="col" className="px-3 py-2 text-right font-medium">Customers</th>
                <th scope="col" className="px-3 py-2 text-right font-medium">Sent</th>
                <th scope="col" className="hidden px-3 py-2 text-right font-medium md:table-cell">Failed</th>
                <th scope="col" className="hidden px-3 py-2 text-right font-medium md:table-cell">Bounced</th>
                <th scope="col" className="px-3 py-2 font-medium">When</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {loading && (
                <tr>
                  <td colSpan={7} className="px-3 py-6 text-center text-muted-foreground">
                    <Loader2 className="mx-auto size-5 animate-spin" aria-label="Loading" />
                  </td>
                </tr>
              )}
              {!loading && rows.length === 0 && (
                <tr>
                  <td colSpan={7} className="px-3 py-8 text-center text-muted-foreground">
                    <Mail className="mx-auto mb-2 size-6" aria-hidden="true" />
                    No campaigns yet.
                  </td>
                </tr>
              )}
              {!loading &&
                rows.map((c) => (
                  <tr key={c.id} className="hover:bg-accent/40">
                    <td className="px-3 py-2">
                      <Link to={`/campaigns/${c.id}`} className="font-medium text-primary underline-offset-2 hover:underline">
                        {c.name}
                      </Link>
                      <div className="max-w-xs truncate text-xs text-muted-foreground">{c.subject}</div>
                    </td>
                    <td className="px-3 py-2">
                      <CampaignBadge status={c.status} />
                    </td>
                    <td className="px-3 py-2 text-right tabular-nums">{c.stats.total || (c.audience === 'all' ? 'All' : c.customerIds.length)}</td>
                    <td className="px-3 py-2 text-right tabular-nums">{c.stats.sent}</td>
                    <td className="hidden px-3 py-2 text-right tabular-nums md:table-cell">{c.stats.failed}</td>
                    <td className="hidden px-3 py-2 text-right tabular-nums md:table-cell">{c.stats.bounced}</td>
                    <td className="whitespace-nowrap px-3 py-2">
                      {formatDateTime(c.finishedAt || c.startedAt || c.scheduledAt || c.updatedAt)}
                      <div className="text-xs text-muted-foreground">{c.sentBy || c.createdBy}</div>
                    </td>
                  </tr>
                ))}
            </tbody>
          </table>
        </div>
        <Pagination label="Campaigns" total={total} page={page} size={PAGE} onPage={setPage} className="mt-3 rounded-lg border" />
      </SectionCard>
    </div>
  );
}
