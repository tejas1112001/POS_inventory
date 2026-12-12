import { useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Check, FileText, ImagePlus, Loader2, Monitor, Save, Search, Send, Smartphone, TestTube2 } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { InlineAlert } from '@/components/feedback/InlineAlert';
import { useConfirm } from '@/components/feedback/ConfirmDialog';
import Pagination from '@/components/kit/Pagination';
import SegmentedControl from '@/components/kit/SegmentedControl';
import { SectionCard } from '@/components/shared/section-card';
import { CheckField, TextArea, TextField } from '@/components/settings/FormKit';
import { usePermission } from '@/context/PermissionContext';
import { plural, sendTime, simpleHTML } from '@/lib/campaigns';
import { checkImageFile, IMAGE_ACCEPT } from '@/lib/imageCheck';
import { cn } from '@/lib/utils';
import { api } from '@/services/api';
import { toast } from '../../shared/toast/store';
import { SenderAlert } from './Campaigns';

const STARTER = {
  heading: 'A little something for you, {{name}}',
  message: 'Thank you for shopping with {{shop}}.\n\nThis week only, show this email at the counter and get 10% off your bill.',
  buttonText: '',
  buttonLink: '',
  image: '',
  color: '#0f766e',
};

const codeCls =
  'min-h-[320px] w-full rounded-lg border border-input bg-card p-3 font-mono text-xs leading-5 outline-none focus-visible:border-primary focus-visible:ring-[3px] focus-visible:ring-ring/25';

// CampaignEditor writes a campaign: what it says (simple editor, a
// template or the shop's own HTML), who gets it, a preview, a test email
// to yourself, and sending now or later. campaign: a saved draft, or null.
export default function CampaignEditor({ campaign = null, copyOf = null }) {
  const navigate = useNavigate();
  const { hasPermission } = usePermission();
  const confirm = useConfirm();
  const canSend = hasPermission('campaigns', 'send');
  const base = campaign || copyOf;
  const [id, setId] = useState(campaign?.id || null);
  const [name, setName] = useState(copyOf ? `${copyOf.name} (copy)` : base?.name || '');
  const [subject, setSubject] = useState(base?.subject || 'News from {{shop}}');
  const [mode, setMode] = useState(base ? 'html' : 'simple');
  const [simple, setSimple] = useState(STARTER);
  const [html, setHtml] = useState(base?.html || simpleHTML(STARTER));
  const [audience, setAudience] = useState(base?.audience || 'selected');
  const [selected, setSelected] = useState(() => new Map((base?.customers || []).filter((c) => c.eligible).map((c) => [c.id, c])));
  const [overview, setOverview] = useState(null);
  const [saved, setSaved] = useState(!!campaign);
  const [busy, setBusy] = useState('');
  const [errors, setErrors] = useState({});
  const [error, setError] = useState(null);
  const [dialog, setDialog] = useState('');
  const htmlRef = useRef(null);
  const fileRef = useRef(null);

  useEffect(() => {
    api.get('/api/campaigns/overview', { quiet: true }).then(setOverview).catch(() => {});
  }, []);

  // Anything changed after a save must be saved again before sending.
  const touch = (fn) => (v) => {
    fn(v);
    setSaved(false);
  };
  const setSimpleField = (k) => (v) => {
    const next = { ...simple, [k]: v };
    setSimple(next);
    setHtml(simpleHTML(next));
    setSaved(false);
  };

  const count = audience === 'all' ? overview?.eligible ?? 0 : selected.size;
  const body = () => ({ name: name.trim(), subject: subject.trim(), html, audience, customerIds: audience === 'all' ? [] : [...selected.keys()] });

  const save = async () => {
    setBusy('save');
    setErrors({});
    setError(null);
    try {
      const c = id ? await api.put(`/api/campaigns/${id}`, body(), { quiet: true }) : await api.post('/api/campaigns', body(), { quiet: true });
      setSaved(true);
      if (!id) {
        setId(c.id);
        navigate(`/campaigns/${c.id}`, { replace: true });
      }
      toast.success('Campaign saved.');
      return c;
    } catch (err) {
      if (err.fields) setErrors(err.fields);
      setError(err);
      return null;
    } finally {
      setBusy('');
    }
  };

  const ensureSaved = async () => (saved && id ? { id } : save());

  const sendTest = async () => {
    const c = await ensureSaved();
    if (!c) return;
    setBusy('test');
    try {
      const r = await api.post(`/api/campaigns/${c.id}/test`, {}, { quiet: true });
      toast.success(`Test email on its way to ${r.to}.`);
    } catch (err) {
      setError(err);
    } finally {
      setBusy('');
    }
  };

  const uploadPicture = async (file) => {
    if (!file) return;
    const problem = await checkImageFile(file);
    if (problem) return setError({ message: problem });
    setBusy('picture');
    try {
      const fd = new FormData();
      fd.append('purpose', 'campaign_image');
      fd.append('file', file);
      const r = await api.postFormData('/api/files', fd, { quiet: true });
      if (mode === 'simple') {
        setSimpleField('image')(r.url);
      } else {
        const tag = `<img src="${r.url}" alt="" style="display:block;width:100%;max-width:592px;">`;
        const el = htmlRef.current;
        const at = el ? el.selectionStart : html.length;
        setHtml(html.slice(0, at) + tag + html.slice(at));
        setSaved(false);
      }
    } catch (err) {
      setError(err);
    } finally {
      setBusy('');
      if (fileRef.current) fileRef.current.value = '';
    }
  };

  const applyTemplate = (t) => {
    setSubject(t.subject);
    setHtml(t.html);
    setMode('html');
    setSaved(false);
    setDialog('');
  };

  return (
    <div className="space-y-4">
      <SenderAlert sender={overview?.sender} />
      {error && !Object.keys(errors).length && <InlineAlert onClose={() => setError(null)}>{error.message}</InlineAlert>}

      <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <div className="space-y-4">
          <SectionCard title="The email">
            <div className="space-y-3">
              <TextField id="c-name" label="Campaign name" hint="Only you see this." value={name} onChange={touch(setName)} maxLength={120} error={errors.name} />
              <TextField
                id="c-subject"
                label="Subject"
                hint="{{name}} becomes the customer's name, {{shop}} your shop's name."
                value={subject}
                onChange={touch(setSubject)}
                maxLength={200}
                error={errors.subject}
              />
              <div className="flex flex-wrap items-center justify-between gap-2">
                <SegmentedControl
                  label="Editor"
                  value={mode}
                  onChange={async (m) => {
                    if (m === 'simple' && mode === 'html' && html !== simpleHTML(simple)) {
                      const ok = await confirm({
                        title: 'Switch to the simple editor?',
                        body: 'The simple editor replaces this HTML with a heading, a message and a button. Your HTML changes are lost.',
                        confirmLabel: 'Switch',
                      });
                      if (!ok) return;
                      setHtml(simpleHTML(simple));
                      setSaved(false);
                    }
                    setMode(m);
                  }}
                  options={[
                    { value: 'simple', label: 'Simple' },
                    { value: 'html', label: 'HTML' },
                  ]}
                />
                <div className="flex flex-wrap gap-2">
                  <Button type="button" variant="outline" size="sm" onClick={() => setDialog('templates')}>
                    <FileText className="size-4" aria-hidden="true" /> Templates
                  </Button>
                  <Button type="button" variant="outline" size="sm" disabled={busy === 'picture'} onClick={() => fileRef.current?.click()}>
                    {busy === 'picture' ? <Loader2 className="size-4 animate-spin" /> : <ImagePlus className="size-4" aria-hidden="true" />} Picture
                  </Button>
                  <input ref={fileRef} type="file" accept={IMAGE_ACCEPT} className="hidden" onChange={(e) => uploadPicture(e.target.files?.[0])} />
                </div>
              </div>
              {mode === 'simple' ? (
                <div className="space-y-3">
                  <TextField id="c-heading" label="Heading" value={simple.heading} onChange={setSimpleField('heading')} maxLength={200} />
                  <TextArea id="c-message" label="Message" rows={7} value={simple.message} onChange={setSimpleField('message')} maxLength={5000} />
                  <div className="grid gap-3 sm:grid-cols-2">
                    <TextField id="c-btn" label="Button text (optional)" value={simple.buttonText} onChange={setSimpleField('buttonText')} maxLength={60} />
                    <TextField id="c-link" label="Button link" placeholder="https://" value={simple.buttonLink} onChange={setSimpleField('buttonLink')} maxLength={500} />
                  </div>
                  <div className="flex flex-wrap items-center gap-4">
                    <label className="flex items-center gap-2 text-sm font-medium" htmlFor="c-color">
                      Colour
                      <input id="c-color" type="color" value={simple.color} onChange={(e) => setSimpleField('color')(e.target.value)} className="h-9 w-12 rounded border" />
                    </label>
                    {simple.image && (
                      <Button type="button" variant="ghost" size="sm" onClick={() => setSimpleField('image')('')}>
                        Remove picture
                      </Button>
                    )}
                  </div>
                </div>
              ) : (
                <div className="space-y-1.5">
                  <label htmlFor="c-html" className="block text-sm font-medium">
                    HTML
                  </label>
                  <textarea
                    id="c-html"
                    ref={htmlRef}
                    className={codeCls}
                    spellCheck={false}
                    value={html}
                    onChange={(e) => {
                      setHtml(e.target.value);
                      setSaved(false);
                    }}
                    aria-invalid={!!errors.html}
                  />
                  <p className={cn('text-xs', errors.html ? 'text-destructive' : 'text-muted-foreground')}>
                    {errors.html ||
                      'Paste your own design or edit a template. Scripts, forms and embedded frames are removed; pictures must be uploaded or on https.'}
                  </p>
                </div>
              )}
              <div className="flex flex-wrap gap-2">
                <Button type="button" variant="ghost" size="sm" onClick={() => setDialog('saveTemplate')}>
                  <Save className="size-4" aria-hidden="true" /> Save as template
                </Button>
              </div>
            </div>
          </SectionCard>

          <Audience
            audience={audience}
            setAudience={touch(setAudience)}
            selected={selected}
            setSelected={(m) => {
              setSelected(m);
              setSaved(false);
            }}
            eligible={overview?.eligible}
            error={errors.customerIds}
          />
        </div>

        <Preview subject={subject} html={html} />
      </div>

      <div className="sticky bottom-0 z-10 -mx-1 flex flex-wrap items-center justify-end gap-2 border-t bg-background/95 px-1 py-3 backdrop-blur">
        <span className="mr-auto text-sm text-muted-foreground">
          {plural(count, 'customer')}
          {saved ? ' · saved' : ' · not saved'}
        </span>
        <Button type="button" variant="outline" disabled={!!busy} onClick={save}>
          {busy === 'save' ? <Loader2 className="size-4 animate-spin" /> : <Save className="size-4" aria-hidden="true" />} Save draft
        </Button>
        {canSend && (
          <>
            <Button type="button" variant="outline" disabled={!!busy || !overview?.sender?.ready} onClick={sendTest}>
              {busy === 'test' ? <Loader2 className="size-4 animate-spin" /> : <TestTube2 className="size-4" aria-hidden="true" />} Send me a test
            </Button>
            <Button type="button" disabled={!!busy || !overview?.sender?.ready || count === 0} onClick={() => setDialog('send')}>
              <Send className="size-4" aria-hidden="true" /> Send or schedule
            </Button>
          </>
        )}
      </div>

      {dialog === 'templates' && <TemplatesDialog onClose={() => setDialog('')} onPick={applyTemplate} />}
      {dialog === 'saveTemplate' && <SaveTemplateDialog subject={subject} html={html} defaultName={name} onClose={() => setDialog('')} />}
      {dialog === 'send' && (
        <SendDialog
          count={count}
          overview={overview}
          onClose={() => setDialog('')}
          onSend={async (sendAt) => {
            const c = await ensureSaved();
            if (!c) {
              setDialog('');
              return;
            }
            try {
              await api.post(`/api/campaigns/${c.id}/send`, sendAt ? { sendAt } : {}, { quiet: true });
              toast.success(sendAt ? 'Campaign scheduled.' : 'Campaign is being sent.');
              navigate(`/campaigns/${c.id}`, { replace: true, state: { refreshed: Date.now() } });
            } catch (err) {
              setError(err);
              setDialog('');
            }
          }}
        />
      )}
    </div>
  );
}

// Preview shows the email as a customer gets it (the server cleans and
// renders it), in a sandboxed frame.
function Preview({ subject, html }) {
  const [out, setOut] = useState(null);
  const [problem, setProblem] = useState('');
  const [width, setWidth] = useState('desktop');
  useEffect(() => {
    const t = setTimeout(() => {
      api
        .post('/api/campaigns/preview', { subject, html }, { quiet: true })
        .then((r) => {
          setOut(r);
          setProblem('');
        })
        .catch((err) => setProblem(err.fields?.html || err.fields?.subject || err.message));
    }, 500);
    return () => clearTimeout(t);
  }, [subject, html]);
  return (
    <SectionCard
      title="Preview"
      className="xl:sticky xl:top-4 xl:self-start"
      action={
        <SegmentedControl
          label="Preview width"
          value={width}
          onChange={setWidth}
          options={[
            { value: 'desktop', label: <Monitor className="size-4" aria-label="Computer" /> },
            { value: 'mobile', label: <Smartphone className="size-4" aria-label="Phone" /> },
          ]}
        />
      }
    >
      <p className="mb-2 truncate text-sm">
        <span className="text-muted-foreground">Subject: </span>
        <span className="font-medium">{out?.subject || subject}</span>
      </p>
      {problem && <InlineAlert kind="warning">{problem}</InlineAlert>}
      <div className="flex justify-center rounded-lg border bg-muted p-2">
        <iframe
          title="Email preview"
          sandbox=""
          srcDoc={out?.html || ''}
          className={cn('h-[640px] rounded bg-white transition-[width]', width === 'mobile' ? 'w-[375px]' : 'w-full')}
        />
      </div>
      <p className="mt-2 text-xs text-muted-foreground">Shown with a sample customer name. The footer with the unsubscribe link is added to every email.</p>
    </SectionCard>
  );
}

// Audience chooses who gets the campaign: every customer who agreed, or
// the ones picked here (only agreeing customers with an email are listed).
function Audience({ audience, setAudience, selected, setSelected, eligible, error }) {
  const [search, setSearch] = useState('');
  const [page, setPage] = useState(1);
  const [rows, setRows] = useState([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  useEffect(() => {
    if (audience !== 'selected') return undefined;
    let live = true;
    setLoading(true);
    const t = setTimeout(() => {
      const q = new URLSearchParams({ page: String(page), limit: '20' });
      if (search.trim()) q.set('search', search.trim());
      api
        .get(`/api/campaigns/audience?${q}`, { quiet: true })
        .then((r) => {
          if (!live) return;
          setRows(r?.data || []);
          setTotal(r?.pagination?.total ?? 0);
        })
        .catch(() => {})
        .finally(() => live && setLoading(false));
    }, 250);
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, [audience, search, page]);
  const toggle = (c) => {
    const next = new Map(selected);
    if (next.has(c.id)) next.delete(c.id);
    else next.set(c.id, c);
    setSelected(next);
  };
  const allShown = rows.length > 0 && rows.every((c) => selected.has(c.id));
  return (
    <SectionCard title="Who gets it">
      <div className="space-y-3">
        <SegmentedControl
          label="Customers"
          value={audience}
          onChange={setAudience}
          options={[
            { value: 'all', label: `All who agreed${eligible != null ? ` (${eligible})` : ''}` },
            { value: 'selected', label: `Choose customers${selected.size ? ` (${selected.size})` : ''}` },
          ]}
        />
        {audience === 'all' ? (
          <p className="text-sm text-muted-foreground">
            Every active customer with an email address who agreed to offers, counted again when the campaign starts. Customers who unsubscribe
            before then are left out.
          </p>
        ) : (
          <>
            <div className="relative">
              <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
              <input
                type="search"
                aria-label="Search customers"
                placeholder="Search name, email or phone…"
                className="h-11 w-full rounded-lg border border-input bg-card pr-3 pl-9 text-base outline-none focus-visible:border-primary sm:h-9 sm:text-sm"
                value={search}
                onChange={(e) => {
                  setSearch(e.target.value);
                  setPage(1);
                }}
              />
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
              <CheckField
                id="c-all-shown"
                label="Select all shown"
                checked={allShown}
                onChange={(on) => {
                  const next = new Map(selected);
                  rows.forEach((c) => (on ? next.set(c.id, c) : next.delete(c.id)));
                  setSelected(next);
                }}
              />
              {selected.size > 0 && (
                <Button type="button" variant="ghost" size="sm" onClick={() => setSelected(new Map())}>
                  Clear {plural(selected.size, 'customer')}
                </Button>
              )}
            </div>
            {error && <p className="text-xs text-destructive">{error}</p>}
            <ul className="divide-y rounded-lg border">
              {loading && (
                <li className="p-4 text-center">
                  <Loader2 className="mx-auto size-5 animate-spin text-muted-foreground" aria-label="Loading" />
                </li>
              )}
              {!loading && rows.length === 0 && (
                <li className="p-4 text-center text-sm text-muted-foreground">
                  No customers here. Only customers with an email address who agreed to offers can be chosen.
                </li>
              )}
              {!loading &&
                rows.map((c) => (
                  <li key={c.id}>
                    <label className="flex min-h-11 cursor-pointer items-center gap-3 px-3 py-2 hover:bg-accent/40">
                      <input type="checkbox" className="size-4 accent-primary" checked={selected.has(c.id)} onChange={() => toggle(c)} />
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-sm font-medium">{c.name}</span>
                        <span className="block truncate text-xs text-muted-foreground">
                          {c.email}
                          {c.phone ? ` · ${c.phone}` : ''}
                        </span>
                      </span>
                      {selected.has(c.id) && <Check className="size-4 text-primary" aria-hidden="true" />}
                    </label>
                  </li>
                ))}
            </ul>
            <Pagination label="Customers" total={total} page={page} size={20} onPage={setPage} className="rounded-lg border" />
          </>
        )}
      </div>
    </SectionCard>
  );
}

function TemplateItem({ t, onPick, onDelete }) {
  return (
    <li className="flex items-center gap-3 px-3 py-2">
      <span className="min-w-0 flex-1">
        <span className="block truncate text-sm font-medium">{t.name}</span>
        <span className="block truncate text-xs text-muted-foreground">{t.subject}</span>
      </span>
      {onDelete && (
        <Button type="button" variant="ghost" size="sm" onClick={onDelete}>
          Delete
        </Button>
      )}
      <Button type="button" size="sm" variant="outline" onClick={() => onPick(t)}>
        Use
      </Button>
    </li>
  );
}

function TemplatesDialog({ onClose, onPick }) {
  const { hasPermission } = usePermission();
  const [data, setData] = useState(null);
  const [error, setError] = useState(null);
  const load = () => api.get('/api/campaign-templates', { quiet: true }).then(setData).catch(setError);
  useEffect(() => {
    load();
  }, []);
  const remove = async (t) => {
    try {
      await api.delete(`/api/campaign-templates/${t.id}`, { quiet: true });
      load();
    } catch (err) {
      setError(err);
    }
  };
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Templates</DialogTitle>
          <DialogDescription>Using a template replaces the subject and the email; you can change both after.</DialogDescription>
        </DialogHeader>
        {error && <InlineAlert>{error.message}</InlineAlert>}
        {!data ? (
          <Loader2 className="mx-auto size-5 animate-spin text-muted-foreground" aria-label="Loading" />
        ) : (
          <div className="space-y-4">
            <div>
              <h3 className="mb-1 text-sm font-semibold">Ready-made</h3>
              <ul className="divide-y rounded-lg border">
                {data.ready.map((t) => (
                  <TemplateItem key={t.key} t={t} onPick={onPick} />
                ))}
              </ul>
            </div>
            <div>
              <h3 className="mb-1 text-sm font-semibold">Your templates</h3>
              {data.saved.length === 0 ? (
                <p className="text-sm text-muted-foreground">None yet. Use &quot;Save as template&quot; under an email to keep its design.</p>
              ) : (
                <ul className="divide-y rounded-lg border">
                  {data.saved.map((t) => (
                    <TemplateItem key={t.id} t={t} onPick={onPick} onDelete={hasPermission('campaigns', 'manage') ? () => remove(t) : null} />
                  ))}
                </ul>
              )}
            </div>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}

function SaveTemplateDialog({ subject, html, defaultName, onClose }) {
  const [name, setName] = useState(defaultName || '');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(null);
  const save = async (e) => {
    e.preventDefault();
    setBusy(true);
    try {
      await api.post('/api/campaign-templates', { name: name.trim(), subject: subject.trim(), html }, { quiet: true });
      toast.success('Template saved.');
      onClose();
    } catch (err) {
      setError(err);
      setBusy(false);
    }
  };
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={save} className="space-y-4">
          <DialogHeader>
            <DialogTitle>Save as template</DialogTitle>
            <DialogDescription>Keeps this subject and design to start other campaigns from.</DialogDescription>
          </DialogHeader>
          {error && <InlineAlert>{error.fields ? Object.values(error.fields).join(' ') : error.message}</InlineAlert>}
          <TextField id="t-name" label="Template name" value={name} onChange={setName} maxLength={120} autoFocus />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={busy || !name.trim()}>
              {busy && <Loader2 className="size-4 animate-spin" />} Save template
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

// toLocalInput formats a date for <input type="datetime-local">.
const toLocalInput = (d) => {
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
};

function SendDialog({ count, overview, onClose, onSend }) {
  const [when, setWhen] = useState('now');
  const soon = useMemo(() => {
    const d = new Date(Date.now() + 60 * 60 * 1000);
    d.setMinutes(0, 0, 0);
    return d;
  }, []);
  const [at, setAt] = useState(toLocalInput(soon));
  const [busy, setBusy] = useState(false);
  const sender = overview?.sender || {};
  const atDate = new Date(at);
  const badTime = when === 'later' && (Number.isNaN(atDate.getTime()) || atDate.getTime() < Date.now() + 2 * 60 * 1000);
  return (
    <Dialog open onOpenChange={(o) => !o && !busy && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Send this campaign?</DialogTitle>
          <DialogDescription>
            It goes to {plural(count, 'customer')} from {sender.fromEmail || 'your shop email'}. It takes{' '}
            {sendTime(count, { dailyCap: sender.dailyCap, sentLast24h: sender.sentLast24h, perMinute: overview?.perMinute })}.
          </DialogDescription>
        </DialogHeader>
        <div className="space-y-3">
          <SegmentedControl
            label="When"
            value={when}
            onChange={setWhen}
            options={[
              { value: 'now', label: 'Send now' },
              { value: 'later', label: 'Schedule' },
            ]}
          />
          {when === 'later' && (
            <TextField
              id="c-at"
              label="Send at"
              type="datetime-local"
              value={at}
              onChange={setAt}
              min={toLocalInput(new Date())}
              error={badTime ? 'Choose a time at least a few minutes from now.' : ''}
              hint="Your computer's time zone. You can unschedule it until then."
            />
          )}
          <p className="text-xs text-muted-foreground">
            Customers who unsubscribe or are no longer marked as agreeing by the time their email goes are skipped.
          </p>
        </div>
        <DialogFooter>
          <Button type="button" variant="outline" disabled={busy} onClick={onClose}>
            Cancel
          </Button>
          <Button
            type="button"
            disabled={busy || badTime}
            onClick={async () => {
              setBusy(true);
              await onSend(when === 'later' ? atDate.toISOString() : null);
            }}
          >
            {busy && <Loader2 className="size-4 animate-spin" />}
            {when === 'later' ? 'Schedule' : `Send to ${plural(count, 'customer')}`}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
