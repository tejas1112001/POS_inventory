import { useEffect, useState } from 'react';
import { ArrowDown, ArrowUp, Pencil, Plus } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Switch } from '@/components/ui/switch';
import { SectionCard } from '@/components/shared/section-card';
import ChoiceButton from '@/components/kit/ChoiceButton';
import { METHOD_ICONS, methodIcon } from '@/components/pos/methodIcons';
import { setPaymentMethods, usePaymentMethods } from '@/hooks/usePaymentMethods';
import { api } from '@/services/api';
import { cn } from '@/lib/utils';
import { CheckField, Notice, SaveButton, TextField } from './FormKit';

const NOTES = {
  cash: 'Always on.',
  credit: "Goes on the customer's account. Needs a named customer with a credit limit.",
  points: 'Only recorded on the sale. No points balance is kept.',
};

// PaymentMethodSettings: the payment methods this shop's tills offer, in
// order. A method is turned off, never deleted, so old sales keep theirs.
export default function PaymentMethodSettings({ canEdit }) {
  const { methods, error, reload } = usePaymentMethods();
  const [editing, setEditing] = useState(null); // a method, or {} for a new one
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState(null);

  useEffect(() => {
    reload();
  }, [reload]);

  // change runs one request; every answer is the whole list.
  const change = async (request, done) => {
    if (busy) return;
    setBusy(true);
    setNotice(null);
    try {
      setPaymentMethods(await request());
      setNotice({ kind: 'ok', text: done });
    } catch (err) {
      setNotice({ kind: 'error', text: err.message });
    } finally {
      setBusy(false);
    }
  };

  const toggle = (m) => change(() => api.put(`/api/payment-methods/${m.id}`, { active: !m.active }, { quiet: true }), `${m.name} is ${m.active ? 'off' : 'on'}.`);
  const move = (i, by) => {
    const ids = methods.map((m) => m.id);
    [ids[i], ids[i + by]] = [ids[i + by], ids[i]];
    change(() => api.put('/api/payment-methods/order', { ids }, { quiet: true }), 'Order saved.');
  };

  return (
    <SectionCard
      title="Payment methods"
      action={
        canEdit && methods ? (
          <Button type="button" size="sm" onClick={() => setEditing({})}>
            <Plus className="size-4" aria-hidden="true" /> Add payment method
          </Button>
        ) : null
      }
    >
      <div className="space-y-3">
        <p className="text-sm text-muted-foreground">
          The tills of all your stores offer the methods that are on, in this order. Changes do not affect past sales, receipts or reports.
        </p>
        <Notice notice={notice || (error ? { kind: 'error', text: error.message } : null)} />
        {!methods && !error && <p className="text-sm text-muted-foreground">Loading…</p>}
        {methods && (
          <ul className="divide-y rounded-xl border">
            {methods.map((m, i) => {
              const Icon = methodIcon(m.icon);
              const note = NOTES[m.code] || (m.askReference ? 'Asks for a reference.' : '');
              return (
                <li key={m.id} className="flex items-center gap-2 px-3 py-2.5 sm:gap-3">
                  {canEdit && (
                    <div className="flex shrink-0">
                      <MoveButton icon={ArrowUp} label={`Move ${m.name} up`} disabled={busy || i === 0} onClick={() => move(i, -1)} />
                      <MoveButton icon={ArrowDown} label={`Move ${m.name} down`} disabled={busy || i === methods.length - 1} onClick={() => move(i, 1)} />
                    </div>
                  )}
                  <Icon className={cn('size-5 shrink-0', m.active ? 'text-primary' : 'text-muted-foreground')} aria-hidden="true" />
                  <div className="min-w-0 flex-1">
                    <p className={cn('text-sm font-semibold break-words', !m.active && 'text-muted-foreground')}>{m.name}</p>
                    {note && <p className="text-xs text-muted-foreground">{note}</p>}
                  </div>
                  {canEdit && (
                    <Button type="button" variant="ghost" size="sm" onClick={() => setEditing(m)} disabled={busy} aria-label={`Edit ${m.name}`}>
                      <Pencil className="size-4" aria-hidden="true" /> <span className="max-sm:sr-only">Edit</span>
                    </Button>
                  )}
                  <Switch checked={m.active} disabled={!canEdit || busy || m.code === 'cash'} onCheckedChange={() => toggle(m)} aria-label={`${m.name} on`} />
                </li>
              );
            })}
          </ul>
        )}
      </div>
      {editing && (
        <MethodDialog
          method={editing}
          onClose={() => setEditing(null)}
          onSaved={(list, text) => {
            setPaymentMethods(list);
            setNotice({ kind: 'ok', text });
            setEditing(null);
          }}
        />
      )}
    </SectionCard>
  );
}

function MoveButton({ icon: Icon, label, ...rest }) {
  return (
    <button type="button" aria-label={label} title={label} className="rounded-md p-1.5 text-muted-foreground hover:bg-accent disabled:opacity-30" {...rest}>
      <Icon className="size-4" aria-hidden="true" />
    </button>
  );
}

function MethodDialog({ method, onClose, onSaved }) {
  const isNew = !method.id;
  const [name, setName] = useState(method.name || '');
  const [icon, setIcon] = useState(method.icon || 'wallet');
  const [ask, setAsk] = useState(!!method.askReference);
  const [busy, setBusy] = useState(false);
  const [fields, setFields] = useState({});
  const [error, setError] = useState('');
  const canAsk = method.code !== 'cash' && method.code !== 'credit';

  const save = async (e) => {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setFields({});
    setError('');
    const body = { name, icon, ...(canAsk ? { askReference: ask } : {}) };
    try {
      const list = isNew ? await api.post('/api/payment-methods', body, { quiet: true }) : await api.put(`/api/payment-methods/${method.id}`, body, { quiet: true });
      onSaved(list, isNew ? `${name.trim()} added.` : 'Saved.');
    } catch (err) {
      setFields(err.fields || {});
      if (!err.fields?.name) setError(err.message);
      setBusy(false);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && !busy && onClose()}>
      <DialogContent sheet className="sm:max-w-md">
        <form onSubmit={save} noValidate className="grid gap-4">
          <DialogHeader>
            <DialogTitle>{isNew ? 'Add payment method' : `Edit ${method.name}`}</DialogTitle>
            <DialogDescription>{isNew ? 'It is on as soon as you add it.' : 'A new name is used from the next sale. Old receipts keep the old one.'}</DialogDescription>
          </DialogHeader>
          {error && <Notice notice={{ kind: 'error', text: error }} />}
          <TextField id="pm-name" label="Name" value={name} onChange={setName} error={fields.name} maxLength={40} placeholder="Paytm, Gift card…" autoComplete="off" />
          <div className="space-y-1.5">
            <p className="text-sm font-medium">Icon</p>
            <div className="grid grid-cols-5 gap-2" role="radiogroup" aria-label="Icon">
              {Object.entries(METHOD_ICONS).map(([key, x]) => (
                <ChoiceButton key={key} selected={icon === key} icon={x.icon} onClick={() => setIcon(key)} aria-label={x.label} title={x.label} />
              ))}
            </div>
          </div>
          {canAsk && <CheckField id="pm-ask" label="Ask for a reference" hint="An optional box at the till for a transaction ID or cheque number." checked={ask} onChange={setAsk} />}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose} disabled={busy}>
              Cancel
            </Button>
            <SaveButton busy={busy}>{isNew ? 'Add' : 'Save'}</SaveButton>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
