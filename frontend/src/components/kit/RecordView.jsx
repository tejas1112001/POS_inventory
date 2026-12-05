import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { Loader2 } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { AuthImage } from '@/components/shared/auth-image';
import { InlineAlert } from '@/components/feedback/InlineAlert';
import { api } from '@/services/api';

// RecordView: a read-only sheet for one record of a RecordsPage list
// (categories, brands, units). It loads the record again, so the product
// count is current. config.view(record) gives the rows ({ label, value });
// config.productsLink(record) the address of its products, if any.
export default function RecordView({ config, row, onOpenChange, onEdit }) {
  const [state, setState] = useState({ record: null, loading: false, error: '' });
  const open = !!row;

  useEffect(() => {
    if (!row?.id) return undefined;
    let live = true;
    setState({ record: row, loading: true, error: '' });
    api
      .get(`${config.endpoint}/${row.id}`, { quiet: true })
      .then((record) => live && setState({ record, loading: false, error: '' }))
      .catch((err) => live && setState({ record: row, loading: false, error: err.message || 'Could not load the latest details.' }));
    return () => {
      live = false;
    };
  }, [row, config.endpoint]);

  const r = state.record || row || {};
  const link = config.productsLink?.(r);
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      {open && (
        <DialogContent sheet className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-3">
              {'image' in r && (
                <AuthImage
                  src={r.image}
                  alt=""
                  className="size-12 shrink-0 rounded-lg object-cover ring-1 ring-border"
                  fallback={<span className="flex size-12 shrink-0 items-center justify-center rounded-lg bg-muted text-base font-medium text-muted-foreground ring-1 ring-border">{(r.name || '?').charAt(0).toUpperCase()}</span>}
                />
              )}
              <span className="min-w-0 truncate">{r.name}</span>
            </DialogTitle>
            <DialogDescription>{config.noun} details</DialogDescription>
          </DialogHeader>
          {state.error && <InlineAlert>{state.error}</InlineAlert>}
          <dl className="grid grid-cols-[minmax(0,10rem)_1fr] gap-x-4 gap-y-2 text-sm">
            {config.view(r).map(({ label, value }) => (
              <div key={label} className="contents">
                <dt className="text-muted-foreground">{label}</dt>
                <dd className="min-w-0 break-words">
                  {label === 'Products' && state.loading ? <Loader2 className="size-4 animate-spin" aria-label="Loading" /> : value ?? '—'}
                </dd>
              </div>
            ))}
          </dl>
          <DialogFooter className="gap-2">
            {link && Number(r.productCount) > 0 && (
              <Button asChild variant="outline" className="max-sm:h-11">
                <Link to={link}>View products</Link>
              </Button>
            )}
            {onEdit && (
              <Button type="button" variant="outline" className="max-sm:h-11" onClick={() => onEdit(r)}>
                Edit
              </Button>
            )}
            <Button type="button" className="max-sm:h-11" onClick={() => onOpenChange(false)}>
              Close
            </Button>
          </DialogFooter>
        </DialogContent>
      )}
    </Dialog>
  );
}
