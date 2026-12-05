import { useEffect, useId, useState } from 'react';
import { Link } from 'react-router-dom';
import { AlertTriangle, Loader2 } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { InlineAlert } from '@/components/feedback/InlineAlert';
import { usePermission } from '@/context/PermissionContext';
import { api } from '@/services/api';
import { toast } from '../../../shared/toast/store';

// InUseDialog: a delete refused because products still use the record
// (the server answers 409 IN_USE too). It says how many, links to them
// and, for a category (config.canMove), moves them to another category
// and deletes the emptied one in a single step.
export default function InUseDialog({ config, row, onOpenChange, onDone }) {
  const { hasPermission } = usePermission();
  const uid = useId();
  const [targets, setTargets] = useState(null);
  const [to, setTo] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const open = !!row;
  const count = Number(row?.productCount) || 0;
  const noun = config.noun.toLowerCase();
  const canMove = !!config.canMove && hasPermission('products', 'edit');
  const link = config.productsLink?.(row || {});

  useEffect(() => {
    if (!open || !canMove) return;
    setTo('');
    setError('');
    setTargets(null);
    api
      .get(config.endpoint, { quiet: true })
      .then((list) => setTargets((Array.isArray(list) ? list : list?.data || []).filter((c) => c.id !== row.id)))
      .catch(() => setTargets([]));
  }, [open, canMove, config.endpoint, row?.id]);

  const move = async () => {
    if (!to) {
      setError(`Choose the ${noun} to move the products to.`);
      return;
    }
    setBusy(true);
    setError('');
    try {
      const r = await api.post(`${config.endpoint}/${row.id}/move-products`, { toCategoryId: Number(to), delete: true }, { quiet: true });
      const target = targets.find((c) => String(c.id) === String(to));
      toast.success(`${r.moved} product${r.moved === 1 ? '' : 's'} moved to "${target?.name}"${r.deleted ? `, and "${row.name}" deleted` : ''}.`);
      onOpenChange(false);
      onDone?.();
    } catch (err) {
      setError(err?.fields?.toCategoryId || err.message || 'The products could not be moved.');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={(o) => !busy && onOpenChange(o)}>
      {open && (
        <DialogContent sheet className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <AlertTriangle className="size-5 text-warning-fg" aria-hidden="true" />
              {`"${row.name}" cannot be deleted yet`}
            </DialogTitle>
            <DialogDescription>
              {count === 1 ? '1 product uses' : `${count} products use`} this {noun}. A {noun} that products use cannot be deleted, or those products could no longer be edited.
              {canMove ? ` Move them to another ${noun} first, or change them one by one.` : ` Give those products another ${noun} first.`}
            </DialogDescription>
          </DialogHeader>
          {error && <InlineAlert>{error}</InlineAlert>}
          {canMove && (
            <div className="grid gap-1.5">
              <label htmlFor={`move-${uid}`} className="text-sm font-medium">
                Move the products to
              </label>
              {targets === null ? (
                <p className="flex items-center gap-2 text-sm text-muted-foreground">
                  <Loader2 className="size-4 animate-spin" aria-hidden="true" /> Loading categories…
                </p>
              ) : targets.length === 0 ? (
                <p className="text-sm text-muted-foreground">There is no other category yet. Add one first.</p>
              ) : (
                <select
                  id={`move-${uid}`}
                  value={to}
                  onChange={(e) => setTo(e.target.value)}
                  aria-describedby={`move-${uid}-hint`}
                  className="h-11 w-full rounded-lg border border-input bg-card px-3 text-base outline-none focus-visible:border-primary focus-visible:ring-[3px] focus-visible:ring-ring/25 sm:h-9 sm:text-sm"
                >
                  <option value="">Choose a category</option>
                  {targets.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </select>
              )}
              <p id={`move-${uid}-hint`} className="text-xs text-muted-foreground">
                Their sub-category is cleared (it belongs to this category). Then &quot;{row.name}&quot; is deleted.
              </p>
            </div>
          )}
          <DialogFooter className="gap-2">
            {link && (
              <Button asChild variant="outline" className="max-sm:h-11">
                <Link to={link}>View products</Link>
              </Button>
            )}
            <Button type="button" variant="outline" className="max-sm:h-11" disabled={busy} onClick={() => onOpenChange(false)}>
              {canMove ? 'Cancel' : 'Close'}
            </Button>
            {canMove && !!targets?.length && (
              <Button type="button" variant="destructive" className="max-sm:h-11" disabled={busy} onClick={move}>
                {busy && <Loader2 className="size-4 animate-spin" aria-hidden="true" />}
                Move and delete
              </Button>
            )}
          </DialogFooter>
        </DialogContent>
      )}
    </Dialog>
  );
}
