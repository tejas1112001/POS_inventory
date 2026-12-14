import { useCallback, useEffect, useState } from 'react';
import { toast } from '../../../shared/toast/store';
import { api } from '../api';
import { useSession } from '../session';
import { useStepUp } from '../stepup';
import { formatDateTime } from '../lib/format';
import { Button, Facts, Modal, Notice } from './ui';

const WAITING = ['pending', 'sending', 'failed'];

// mailState is the newest email in plain words.
function mailState(m) {
  if (!m) return { text: 'Not sent yet' };
  const what = m.kind === 'reset' ? 'Password reset link' : 'Set-password link';
  switch (m.status) {
    case 'sent':
      return { text: `${what} sent ${formatDateTime(m.sentAt)}` };
    case 'pending':
    case 'sending':
      return { text: `${what}: sending…` };
    case 'failed':
      return { text: `${what}: did not go out yet. Next try ${formatDateTime(m.nextTryAt)}`, bad: true };
    case 'cancelled':
      return { text: `${what}: cancelled` };
    default:
      return { text: `${what}: could not be sent`, bad: true };
  }
}

// OwnerLogin: did the owner get the email, have they set a password, and
// two ways to help: send the email again, or copy the link and send it
// yourself (only while no password is set).
export default function OwnerLogin({ tenantId }) {
  const { can } = useSession();
  const withStepUp = useStepUp();
  const [data, setData] = useState(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [invite, setInvite] = useState(null);
  const path = `/tenants/${encodeURIComponent(tenantId)}`;

  const load = useCallback(
    () =>
      api
        .get(`${path}/owner-login`)
        .then(setData)
        .catch((err) => setError(err.message)),
    [path],
  );
  useEffect(() => {
    load();
  }, [load]);

  // Follow an email that is on its way.
  const waiting = WAITING.includes(data?.mail?.status);
  useEffect(() => {
    if (!waiting) return undefined;
    const timer = setInterval(load, 4000);
    return () => clearInterval(timer);
  }, [waiting, load]);

  const run = async (fn) => {
    setBusy(true);
    setError('');
    try {
      await fn();
    } catch (err) {
      if (err.code !== 'CANCELLED') setError(err.message);
    } finally {
      setBusy(false);
    }
  };
  const resend = () =>
    run(async () => {
      setData(await api.post(`${path}/owner-login/resend`));
      toast.success('The email is on its way.');
    });
  const copyLink = () =>
    run(async () => {
      setInvite(await withStepUp(() => api.post(`${path}/owner-invite`)));
    });
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(invite.inviteUrl);
      toast.success('Link copied.');
    } catch {
      toast.error('Could not copy. Select the link and copy it.');
    }
  };

  const mail = mailState(data?.mail);
  return (
    <div className="card stack">
      <h2>Owner login</h2>
      {error && <Notice kind="error">{error}</Notice>}
      {!data && !error && <p className="muted">Loading…</p>}
      {data && (
        <>
          <Facts
            items={[
              ['Email', data.email],
              ['Password', data.passwordSet ? 'Set' : 'Not set yet'],
              ['Last email', mail.text],
              ['Last login', data.lastLoginAt ? formatDateTime(data.lastLoginAt) : 'Never'],
            ]}
          />
          {mail.bad && data.mail.error && <Notice kind="error">Reason: {data.mail.error}</Notice>}
          {can('tenants:edit') && (
            <>
              <div className="row">
                <Button variant="primary" onClick={resend} disabled={busy || data.mail?.status === 'sending'}>
                  {data.passwordSet ? 'Send password reset' : 'Resend email'}
                </Button>
                {!data.passwordSet && (
                  <Button onClick={copyLink} disabled={busy}>
                    Copy link
                  </Button>
                )}
              </div>
              <p className="muted small">Each new link cancels the old one.</p>
            </>
          )}
        </>
      )}
      {invite && (
        <Modal
          title="Set-password link"
          onClose={() => {
            setInvite(null);
            load();
          }}
        >
          <p>Send this link to the owner privately, for example on WhatsApp. It works once, until {formatDateTime(invite.expiresAt)}. Earlier links no longer work.</p>
          <p className="mono small select-all">{invite.inviteUrl}</p>
          <div className="row right">
            <Button onClick={() => setInvite(null)}>Done</Button>
            <Button variant="primary" onClick={copy}>
              Copy link
            </Button>
          </div>
        </Modal>
      )}
    </div>
  );
}
