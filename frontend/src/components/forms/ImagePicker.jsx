import { useRef } from 'react';
import { ImagePlus, RefreshCw, Trash2, Upload } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { AuthImage } from '@/components/shared/auth-image';
import { IMAGE_ACCEPT, IMAGE_RULES_TEXT } from '@/lib/imageCheck';

// ImagePicker: one picture with Upload, Replace and Remove, which are always
// shown; Replace and Remove are greyed out while there is no picture. value
// is the picture in the form, saved the one on the server: a line says when
// they differ, because nothing changes until the form is saved.
export default function ImagePicker({ id, label, value, saved, error, onFile, onRemove }) {
  const input = useRef(null);
  const choose = () => input.current?.click();
  const note = value === saved ? '' : value ? 'New image chosen. Save to keep it.' : 'The image will be removed when you save.';
  const empty = <ImagePlus className="size-7 text-gray-400" aria-hidden="true" />;
  return (
    <div role="group" aria-labelledby={`${id}-label`} aria-describedby={`${id}-rules${error ? ` ${id}-err` : ''}`}>
      <span id={`${id}-label`} className="mb-1 block text-sm font-medium text-gray-700">
        {label}
      </span>
      <input
        ref={input}
        id={id}
        type="file"
        accept={IMAGE_ACCEPT}
        className="hidden"
        onChange={(e) => {
          onFile(e.target.files?.[0]);
          e.target.value = ''; // the same file can be chosen again
        }}
      />
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
        <div className="flex size-24 shrink-0 items-center justify-center overflow-hidden rounded-lg border border-gray-300 bg-white">
          {value ? <AuthImage src={value} alt="Product image preview" className="size-full object-contain" fallback={empty} /> : empty}
        </div>
        <div className="min-w-0">
          <div className="flex flex-wrap gap-2">
            <Button type="button" variant="outline" className="max-sm:h-11" onClick={choose}>
              <Upload className="size-4" aria-hidden="true" /> Upload Image
            </Button>
            <Button type="button" variant="outline" className="max-sm:h-11" onClick={choose} disabled={!value}>
              <RefreshCw className="size-4" aria-hidden="true" /> Replace Image
            </Button>
            <Button type="button" variant="outline" className="text-danger hover:text-danger max-sm:h-11" onClick={onRemove} disabled={!value}>
              <Trash2 className="size-4" aria-hidden="true" /> Remove Image
            </Button>
          </div>
          <p id={`${id}-rules`} className="mt-2 text-xs text-gray-500">
            {IMAGE_RULES_TEXT}
          </p>
          <p role="status" className="text-sm text-gray-700 empty:hidden">
            {note}
          </p>
        </div>
      </div>
      {error && (
        <p id={`${id}-err`} role="alert" className="mt-1 text-sm text-red-600">
          {error}
        </p>
      )}
    </div>
  );
}
