import { useEffect, useState } from 'react';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import EditProductForm from '@/components/forms/EditProductForm';
import { ErrorState } from '@/components/kit/States';
import { api } from '@/services/api';

// EditProductSheet: the product edit form in a sheet (S8). The product is
// loaded again when the sheet opens, so the form starts from what is saved
// now (a list row can be minutes old).
export default function EditProductSheet({ product, onClose, onSaved }) {
  const [fresh, setFresh] = useState(null);
  const [error, setError] = useState('');
  const [attempt, setAttempt] = useState(0);
  const id = product?.id;

  useEffect(() => {
    setFresh(null);
    setError('');
    if (!id) return undefined;
    let active = true;
    api
      .get(`/api/products/${id}`, { quiet: true })
      .then((p) => active && setFresh(p))
      .catch((err) => active && setError(err.status === 404 ? 'This product does not exist or was deleted.' : err.message || 'The product could not be loaded.'));
    return () => {
      active = false;
    };
  }, [id, attempt]);

  return (
    <Dialog open={!!product} onOpenChange={(o) => !o && onClose()}>
      {product && (
        <DialogContent sheet className="sm:max-w-3xl">
          <DialogHeader>
            <DialogTitle>Edit product</DialogTitle>
            <DialogDescription>{product.name}</DialogDescription>
          </DialogHeader>
          {error ? (
            <ErrorState message={error} onRetry={() => setAttempt((n) => n + 1)} />
          ) : !fresh ? (
            <div className="h-40 animate-pulse rounded-lg bg-muted" aria-busy="true" aria-label="Loading the product" />
          ) : (
            <EditProductForm
              product={fresh}
              onSaved={() => {
                onSaved?.();
                onClose();
              }}
              onCancel={onClose}
            />
          )}
        </DialogContent>
      )}
    </Dialog>
  );
}
