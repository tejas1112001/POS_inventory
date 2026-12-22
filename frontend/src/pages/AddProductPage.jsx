import { useCallback, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import SegmentedControl from '@/components/kit/SegmentedControl';
import { useConfirm } from '@/components/feedback/ConfirmDialog';
import QuickAddProductForm from '@/components/products/QuickAddProductForm';
import AddProduct from './AddProduct';

const MODES = [
  { value: 'full', label: 'Full form' },
  { value: 'quick', label: 'Quick add' },
];

// AddProductPage (/add-product): the full Add Product form (the default,
// unchanged) or Quick add (?mode=quick). Leaving a form with something
// typed in it asks first.
export default function AddProductPage() {
  const [params, setParams] = useSearchParams();
  const mode = params.get('mode') === 'quick' ? 'quick' : 'full';
  const [dirty, setDirty] = useState(false);
  const confirm = useConfirm();
  const markDirty = useCallback(() => setDirty(true), []);

  const switchTo = async (next) => {
    if (next === mode) return;
    if (
      dirty &&
      !(await confirm({
        title: next === 'quick' ? 'Switch to Quick add?' : 'Switch to the full form?',
        body: 'What you typed in this form is not saved and will be lost.',
        confirmLabel: 'Switch',
        destructive: true,
      }))
    )
      return;
    setDirty(false);
    setParams(next === 'quick' ? { mode: 'quick' } : {}, { replace: true });
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-2">
      <SegmentedControl label="Add product form" options={MODES} value={mode} onChange={switchTo} className="self-start" />
      {mode === 'quick' ? (
        <QuickAddProductForm key="quick" onDirtyChange={setDirty} />
      ) : (
        // The full form is used as it is; typing in it is noticed here.
        <div key="full" className="flex min-h-0 flex-1 flex-col" onInputCapture={markDirty} onChangeCapture={markDirty}>
          <AddProduct />
        </div>
      )}
    </div>
  );
}
