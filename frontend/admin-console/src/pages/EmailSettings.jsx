import { useCallback, useEffect, useState } from 'react';
import { toast } from '../../../shared/toast/store';
import { api } from '../api';
import { useStepUp } from '../stepup';
import ActionDialog from '../components/ActionDialog';
import { Button, Facts, Notice, PageHeader, Select, StatusBadge, TextInput } from '../components/ui';
import { formatDateTime } from '../lib/format';

const PORTS = [
  { value: 587, label: '587 (STARTTLS, most common)' },
  { value: 465, label: '465 (TLS)' },
];
const SOURCES = { console: 'Saved on this page', server: 'The server file', none: 'Not set' };
const emails = (n) => `${n} ${n === 1 ? 'email' : 'emails'}`;
const cleanHost = (host) => host.trim().toLowerCase().replace(/\.$/, '');
const isGmail = (host) => /^smtp\.(gmail|googlemail)\.com$/.test(cleanHost(host));

// EmailSettings: the login MintoBill sends its own emails with (partner
// codes, invites, password resets). The server checks a new login with a
// real test email before saving it, and never returns the password.
export default function EmailSettings() {
  const [view, setView] = useState(null);
  const [error, setError] = useState('');
  const [removing, setRemoving] = useState(false);
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => {
    api
      .get('/email-settings')
      .then((v) => {
        setView(v);
        setError('');
      })
      .catch((err) => setError(err.message));
  }, []);
  useEffect(load, [load]);

  const resend = async () => {
    setBusy(true);
    try {
      const { emails: n } = await api.post('/email-settings/resend');
      toast.success(n ? `Trying ${emails(n)} again now.` : 'No emails are waiting.');
      load();
    } catch (err) {
      toast.error(err.message);
    } finally {
      setBusy(false);
    }
  };

  if (!view) return <div className="stack"><PageHeader title="Email settings" /><Notice kind="error">{error}</Notice>{!error && <p className="empty">Loading…</p>}</div>;
  const { health } = view;
  const held = health.waiting + health.notSent;

  return (
    <div className="stack">
      <PageHeader title="Email settings" />
      <Notice kind="error">{error}</Notice>
      <p className="muted">MintoBill uses this login for its own emails: partner codes, invites, password resets and billing notices.</p>

      {view.source === 'none' && <Notice kind="error">No email login is set, so no emails are going out.</Notice>}
      {health.failing && (
        <Notice kind="error">
          <strong>Emails are not going out.</strong> {health.problem}
        </Notice>
      )}

      <section className="card stack">
        <h2>Now in use</h2>
        <Facts
          items={[
            ['Status', view.source !== 'none' && <StatusBadge status={health.failing ? 'failed' : 'active'} />],
            ['Login from', SOURCES[view.source]],
            ['Mail server', view.host && `${view.host}:${view.port}`],
            ['Username', view.username],
            ['Sender address', view.fromEmail],
            ['Last email sent', formatDateTime(health.lastSentAt, 'Never')],
            ['Waiting to be sent', String(health.waiting)],
            ['Not sent (last 7 days)', String(health.notSent)],
            ['Changed', view.updatedAt && `${formatDateTime(view.updatedAt)} by ${view.updatedBy}`],
          ]}
        />
        <div className="row">
          {held > 0 && view.source !== 'none' && (
            <Button onClick={resend} busy={busy}>
              Try {emails(held)} again now
            </Button>
          )}
          {view.source === 'console' && view.serverSet && <Button onClick={() => setRemoving(true)}>Use the server file again</Button>}
        </div>
        {view.source !== 'none' && <TestEmail onDone={load} />}
      </section>

      <LoginForm key={`${view.source}-${view.updatedAt}`} view={view} onSaved={setView} />

      {removing && (
        <ActionDialog
          title="Use the server file again?"
          intro="The login saved on this page is deleted. Emails go out with the login in the server file."
          submitLabel="Use the server file"
          danger
          onSubmit={() => api.del('/email-settings')}
          onDone={(v) => {
            setRemoving(false);
            setView(v);
            toast.success('The server file is used again.');
          }}
          onClose={() => setRemoving(false)}
        />
      )}
    </div>
  );
}

function TestEmail({ onDone }) {
  const [to, setTo] = useState('');
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState(null);

  const send = async (e) => {
    e.preventDefault();
    setBusy(true);
    setResult(null);
    try {
      const res = await api.post('/email-settings/test', { to: to.trim() });
      setResult({ kind: 'ok', text: `Test email sent to ${res.to}. Check the inbox and spam.` });
      onDone();
    } catch (err) {
      setResult({ kind: 'error', text: Object.values(err.fields || {})[0] || err.message });
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={send} className="stack" noValidate>
      <TextInput label="Send a test email to" type="email" value={to} onChange={setTo} hint="Leave empty to send it to yourself." maxLength={254} />
      <div className="row">
        <Button type="submit" busy={busy}>
          Send test email
        </Button>
      </div>
      <Notice kind={result?.kind}>{result?.text}</Notice>
    </form>
  );
}

function LoginForm({ view, onSaved }) {
  const withStepUp = useStepUp();
  // The server file may use a port this page does not offer.
  const port = PORTS.some((p) => p.value === view.port) ? view.port : 587;
  const [v, setV] = useState({ host: view.host || 'smtp.gmail.com', port, username: view.username, fromEmail: view.fromEmail, password: '' });
  const [errors, setErrors] = useState({});
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const set = (k) => (x) => setV((s) => ({ ...s, [k]: x }));
  // The server keeps the password only for the same server and username.
  const keeps = view.source === 'console' && cleanHost(v.host) === view.host && v.username.trim() === view.username;
  // Gmail always sends from the signed-in mailbox.
  const gmail = isGmail(v.host) && v.username.includes('@');
  const fromEmail = gmail ? v.username.trim() : v.fromEmail;

  const save = async (e) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    setErrors({});
    try {
      const saved = await withStepUp(() => api.put('/email-settings', { ...v, fromEmail, port: Number(v.port) }));
      toast.success('Saved. A test email was sent to you.');
      onSaved(saved);
    } catch (err) {
      if (err.code === 'CANCELLED') return;
      setErrors(err.fields || {});
      setError(err.fields?.email || (err.fields ? 'Not saved. Please correct the marked fields.' : err.message));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={save} className="card stack" noValidate>
      <h2>Change the login</h2>
      <div className="grid-2">
        <TextInput label="Mail server" value={v.host} onChange={set('host')} error={errors.host} autoComplete="off" maxLength={253} />
        <Select label="Port" value={v.port} onChange={set('port')} options={PORTS} error={errors.port} />
        <TextInput label="Username" value={v.username} onChange={set('username')} error={errors.username} hint="Usually the full email address." autoComplete="off" maxLength={254} />
        <TextInput
          label={isGmail(v.host) ? 'App password' : 'Password'}
          type="password"
          value={v.password}
          onChange={set('password')}
          error={errors.password}
          hint={keeps ? 'Leave empty to keep the saved password.' : isGmail(v.host) ? 'The 16-letter app password from your Google account, not your normal password.' : undefined}
          autoComplete="new-password"
          maxLength={500}
        />
        <TextInput
          label="Sender address"
          type="email"
          value={fromEmail}
          readOnly={gmail}
          onChange={set('fromEmail')}
          error={errors.fromEmail}
          hint={gmail ? 'Gmail always sends from the username address.' : 'People see this address on the emails.'}
          autoComplete="off"
          maxLength={254}
        />
      </div>
      <Notice kind="error">{error}</Notice>
      <p className="muted small">Saving first sends a test email to you. If it fails, nothing changes. The password is stored encrypted and never shown again.</p>
      <div className="row">
        <Button type="submit" variant="primary" busy={busy}>
          Test and save
        </Button>
      </div>
    </form>
  );
}
