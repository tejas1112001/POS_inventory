import { useEffect, useRef, useState } from 'react';
import { ChevronLeft, ChevronRight, ImagePlus, Loader2, Star, Trash2 } from 'lucide-react';
import { AuthImage } from '@/components/shared/auth-image';
import { IMAGE_ACCEPT } from '@/lib/imageCheck';
import { prepareProductPhoto } from '@/lib/imageShrink';
import { fromBlob, MAX_PRODUCT_IMAGES, move } from '@/lib/productImages';
import { thumb } from '@/lib/thumb';
import { cn } from '@/lib/utils';

const iconBtn =
  'flex h-10 flex-1 items-center justify-center text-foreground hover:bg-accent focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring disabled:text-muted-foreground/40 disabled:hover:bg-transparent sm:h-8';

// ProductImagesField: up to 5 pictures of a product with preview, delete,
// reorder (drag, or the arrows) and "make main picture". items is the list
// of lib/productImages; nothing is uploaded until the form is saved.
// onBusy(true) while chosen photos are being made smaller.
export default function ProductImagesField({ id, label = 'Product pictures', items, onChange, error, onBusy, disabled = false }) {
  const input = useRef(null);
  const latest = useRef(items); // photos are prepared one after another
  latest.current = items;
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  const [busy, setBusy] = useState(false);
  const [problems, setProblems] = useState([]);
  const [said, setSaid] = useState(''); // for screen readers
  const [dragged, setDragged] = useState(null);
  const [over, setOver] = useState(null);

  const set = (next) => {
    latest.current = next;
    onChange(next);
  };

  const add = async (files) => {
    if (!files.length) return;
    const room = MAX_PRODUCT_IMAGES - latest.current.length;
    const wrong = files.length > room ? [`A product can have ${MAX_PRODUCT_IMAGES} pictures: ${files.length - room} not added.`] : [];
    setProblems([]);
    setBusy(true);
    onBusy?.(true);
    for (const file of files.slice(0, room)) {
      const { blob, problem } = await prepareProductPhoto(file);
      if (!alive.current) return;
      if (blob) set([...latest.current, fromBlob(blob)]);
      else wrong.push(files.length > 1 ? `${file.name}: ${problem}` : problem);
    }
    setProblems(wrong);
    setBusy(false);
    onBusy?.(false);
  };

  const place = (from, to) => {
    if (from === null || from === to) return;
    set(move(items, from, to));
    setSaid(to === 0 ? `Picture ${from + 1} is now the main picture.` : `Picture ${from + 1} moved to place ${to + 1}.`);
  };
  const remove = (i) => {
    if (items[i].blob) URL.revokeObjectURL(items[i].src);
    set(items.filter((_, k) => k !== i));
    setProblems([]);
    setSaid(`Picture ${i + 1} removed.`);
  };

  const off = disabled || busy;
  const shown = [error, ...problems].filter(Boolean);
  return (
    <div role="group" aria-labelledby={`${id}-label`} aria-describedby={`${id}-rules`}>
      <div className="mb-1 flex items-baseline justify-between gap-2">
        <span id={`${id}-label`} className="text-sm font-medium text-foreground">
          {label}
        </span>
        <span className="text-xs text-muted-foreground tabular-nums">
          {items.length} of {MAX_PRODUCT_IMAGES}
        </span>
      </div>
      <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
        {items.map((it, i) => (
          <li
            key={it.key}
            draggable={!off}
            onDragStart={(e) => {
              e.dataTransfer.effectAllowed = 'move';
              e.dataTransfer.setData('text/plain', String(i)); // Firefox needs data
              setDragged(i);
            }}
            onDragOver={(e) => {
              if (dragged === null) return;
              e.preventDefault();
              setOver(i);
            }}
            onDrop={(e) => {
              e.preventDefault();
              place(dragged, i);
              setDragged(null);
              setOver(null);
            }}
            onDragEnd={() => {
              setDragged(null);
              setOver(null);
            }}
            className={cn(
              'flex min-w-0 flex-col overflow-hidden rounded-xl border bg-card',
              i === 0 && 'border-primary ring-1 ring-primary',
              dragged === i && 'opacity-50',
              over === i && dragged !== i && 'outline-2 outline-dashed outline-primary',
              !off && 'cursor-grab'
            )}
          >
            <div className="relative aspect-square bg-white">
              <AuthImage src={thumb(it.src, 480)} alt={`Picture ${i + 1}`} draggable={false} className="absolute inset-0 size-full object-contain" fallback={<ImagePlus className="absolute inset-0 m-auto size-7 text-gray-400" aria-hidden="true" />} />
              {i === 0 && <span className="absolute top-1.5 left-1.5 rounded-md bg-primary px-1.5 py-0.5 text-[11px] font-semibold text-primary-foreground">Main</span>}
            </div>
            <div className="flex divide-x border-t">
              <button type="button" className={iconBtn} disabled={off || i === 0} onClick={() => place(i, i - 1)} aria-label={`Move picture ${i + 1} earlier`} title="Move earlier">
                <ChevronLeft className="size-4" aria-hidden="true" />
              </button>
              <button type="button" className={iconBtn} disabled={off || i === items.length - 1} onClick={() => place(i, i + 1)} aria-label={`Move picture ${i + 1} later`} title="Move later">
                <ChevronRight className="size-4" aria-hidden="true" />
              </button>
              <button type="button" className={iconBtn} disabled={off || i === 0} onClick={() => place(i, 0)} aria-label={i === 0 ? 'This is the main picture' : `Make picture ${i + 1} the main picture`} title={i === 0 ? 'Main picture' : 'Make main picture'}>
                <Star className={cn('size-4', i === 0 && 'fill-amber-400 text-amber-500')} aria-hidden="true" />
              </button>
              <button type="button" className={cn(iconBtn, 'text-danger')} disabled={off} onClick={() => remove(i)} aria-label={`Remove picture ${i + 1}`} title="Remove">
                <Trash2 className="size-4" aria-hidden="true" />
              </button>
            </div>
          </li>
        ))}
        {items.length < MAX_PRODUCT_IMAGES && (
          <li className={items.length ? undefined : 'col-span-full'}>
            <button
              type="button"
              onClick={() => input.current?.click()}
              disabled={off}
              className={cn(
                'flex size-full min-h-32 flex-col items-center justify-center gap-1.5 rounded-xl border-2 border-dashed border-input px-2 text-center text-sm font-semibold hover:border-primary hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring disabled:opacity-60'
              )}
            >
              {busy ? <Loader2 className="size-6 animate-spin text-primary" aria-hidden="true" /> : <ImagePlus className="size-6 text-primary" aria-hidden="true" />}
              {busy ? 'Preparing…' : items.length ? 'Add more' : 'Add pictures'}
            </button>
          </li>
        )}
      </ul>
      <input
        ref={input}
        id={id}
        type="file"
        multiple
        accept={IMAGE_ACCEPT}
        className="hidden"
        aria-label={label}
        onChange={(e) => {
          const files = [...e.target.files];
          e.target.value = ''; // the same file can be chosen again
          add(files);
        }}
      />
      <p id={`${id}-rules`} className="mt-2 text-xs text-muted-foreground">
        Up to {MAX_PRODUCT_IMAGES} pictures, 3 MB each: JPG, PNG or WebP. Large photos are made smaller automatically.
        {items.length > 1 && ' Drag to change the order; the first is the main picture.'}
      </p>
      <p role="status" className="sr-only">
        {said}
      </p>
      {shown.length > 0 && (
        <div role="alert" className="mt-1 text-sm text-danger">
          {shown.map((m) => (
            <p key={m}>{m}</p>
          ))}
        </div>
      )}
    </div>
  );
}
