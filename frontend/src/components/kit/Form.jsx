import { createContext, useContext, useEffect, useId, useRef, useState } from 'react';
import { Controller, FormProvider, useForm, useFormContext } from 'react-hook-form';
import { ImagePlus, Loader2, X } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { InlineAlert, FieldError } from '@/components/feedback/InlineAlert';
import { useImageSrc } from '@/components/shared/auth-image';
import { cn } from '@/lib/utils';
import SearchSelect from './SearchSelect';
import { IMAGE_ACCEPT } from '@/lib/imageCheck';
import { PHOTO_RULES_TEXT, preparePhoto } from '@/lib/imageShrink';

const inputCls =
  'h-11 w-full rounded-lg border border-input bg-card px-3 text-base outline-none focus-visible:border-primary focus-visible:ring-[3px] focus-visible:ring-ring/25 aria-[invalid=true]:border-danger sm:h-9 sm:text-sm';

// An ImageField tells its FormSheet while it makes a photo ready, so that
// saving waits for it.
const PreparingContext = createContext(() => {});

// FormSheet: a form in a dialog (a bottom sheet on phones). onSubmit gets
// the values and returns a promise; server field errors ({ fields }) are
// shown under the matching fields, other errors at the top.
export function FormSheet({ open, onOpenChange, title, description, defaultValues, onSubmit, submitLabel = 'Save', children }) {
  const form = useForm({ defaultValues, mode: 'onTouched' });
  const [error, setError] = useState('');
  const [preparing, setPreparing] = useState(false);

  useEffect(() => {
    if (open) {
      form.reset(defaultValues);
      setError('');
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- reset only when the sheet opens
  }, [open]);

  const submit = form.handleSubmit(async (values) => {
    setError('');
    try {
      await onSubmit(values);
      onOpenChange(false);
    } catch (err) {
      const fields = err?.fields || {};
      const known = Object.keys(fields).filter((k) => k in (defaultValues || {}));
      known.forEach((k, i) => form.setError(k, { message: fields[k] }, { shouldFocus: i === 0 }));
      setError(known.length ? 'Please correct the highlighted fields.' : err?.message || 'Could not save. Try again.');
    }
  });

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent sheet className="sm:max-w-lg">
        <FormProvider {...form}>
          <form onSubmit={submit} noValidate className="grid gap-4">
            <DialogHeader>
              <DialogTitle>{title}</DialogTitle>
              {description && <DialogDescription>{description}</DialogDescription>}
            </DialogHeader>
            {error && <InlineAlert>{error}</InlineAlert>}
            <div className="grid gap-3 sm:grid-cols-2">
              <PreparingContext.Provider value={setPreparing}>{children}</PreparingContext.Provider>
            </div>
            {/* The footer sticks: actions stay visible while long forms scroll. */}
            <DialogFooter className="gap-2">
              <Button type="button" variant="outline" className="max-sm:h-11" onClick={() => onOpenChange(false)}>
                Cancel
              </Button>
              <Button type="submit" className="max-sm:h-11" disabled={form.formState.isSubmitting || preparing}>
                {form.formState.isSubmitting && <Loader2 className="size-4 animate-spin" aria-hidden="true" />}
                {submitLabel}
              </Button>
            </DialogFooter>
          </form>
        </FormProvider>
      </DialogContent>
    </Dialog>
  );
}

// Field: label linked to its control, hint, error under it.
function Field({ name, label, required, hint, wide, children }) {
  const { formState } = useFormContext();
  const uid = useId();
  const id = `f-${name}-${uid}`;
  const message = formState.errors[name]?.message;
  const described = [hint && `${id}-hint`, message && `${id}-err`].filter(Boolean).join(' ') || undefined;
  return (
    <div className={cn('grid content-start gap-1.5', wide && 'sm:col-span-2')}>
      <label htmlFor={id} className="text-sm font-medium">
        {label}
        {required && <span className="text-danger"> *</span>}
      </label>
      {children({ id, invalid: !!message, describedBy: described })}
      {hint && (
        <p id={`${id}-hint`} className="text-xs text-muted-foreground">
          {hint}
        </p>
      )}
      <FieldError id={`${id}-err`}>{message}</FieldError>
    </div>
  );
}

export function TextField({ name, label, required, hint, wide, type = 'text', rules = {}, ...rest }) {
  const { register } = useFormContext();
  return (
    <Field name={name} label={label} required={required} hint={hint} wide={wide}>
      {({ id, invalid, describedBy }) => (
        <input
          id={id}
          type={type}
          className={inputCls}
          aria-invalid={invalid}
          aria-describedby={describedBy}
          {...register(name, { required: required ? `${label} is required.` : false, ...rules })}
          {...rest}
        />
      )}
    </Field>
  );
}

export function SelectField({ name, label, required, hint, wide, options }) {
  const { register } = useFormContext();
  return (
    <Field name={name} label={label} required={required} hint={hint} wide={wide}>
      {({ id, invalid, describedBy }) => (
        <select id={id} className={inputCls} aria-invalid={invalid} aria-describedby={describedBy} {...register(name, { required: required ? `${label} is required.` : false })}>
          {options.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      )}
    </Field>
  );
}

// SearchSelectField: a select with a search box, for long lists
// (options: [{ value, label, keywords? }]).
export function SearchSelectField({ name, label, required, hint, wide, options, placeholder, searchPlaceholder, emptyText }) {
  const { control } = useFormContext();
  return (
    <Field name={name} label={label} required={required} hint={hint} wide={wide}>
      {({ id, invalid, describedBy }) => (
        <Controller
          name={name}
          control={control}
          rules={{ required: required ? `${label} is required.` : false }}
          render={({ field }) => (
            <SearchSelect
              ref={field.ref}
              id={id}
              value={field.value}
              onChange={field.onChange}
              onBlur={field.onBlur}
              options={options}
              placeholder={placeholder}
              searchPlaceholder={searchPlaceholder}
              emptyText={emptyText}
              invalid={invalid}
              describedBy={describedBy}
            />
          )}
        />
      )}
    </Field>
  );
}

export function TextAreaField({ name, label, hint, rows = 3, wide = true }) {
  const { register } = useFormContext();
  return (
    <Field name={name} label={label} hint={hint} wide={wide}>
      {({ id, invalid, describedBy }) => (
        <textarea id={id} rows={rows} className={cn(inputCls, 'h-auto py-2')} aria-invalid={invalid} aria-describedby={describedBy} {...register(name)} />
      )}
    </Field>
  );
}

// CheckboxField: one tick box with its label beside it and a hint under.
export function CheckboxField({ name, label, hint, wide = true }) {
  const { register } = useFormContext();
  const uid = useId();
  const id = `f-${name}-${uid}`;
  return (
    <div className={cn('grid content-start gap-1', wide && 'sm:col-span-2')}>
      <label htmlFor={id} className="flex min-h-11 cursor-pointer items-center gap-2 text-sm font-medium sm:min-h-9">
        <input id={id} type="checkbox" className="size-4 accent-primary" aria-describedby={hint ? `${id}-hint` : undefined} {...register(name)} />
        {label}
      </label>
      {hint && (
        <p id={`${id}-hint`} className="text-xs text-muted-foreground">
          {hint}
        </p>
      )}
    </div>
  );
}

// ImageField: the value is undefined (keep), '' (remove) or a data URL (new).
export function ImageField({ name, label, current }) {
  const { setValue, watch, setError, clearErrors } = useFormContext();
  const value = watch(name);
  const shownCurrent = useImageSrc(value === undefined ? current : null);
  const preview = typeof value === 'string' && value ? value : value === undefined ? shownCurrent : null;
  const [busy, setBusy] = useState(false);
  const setPreparing = useContext(PreparingContext);
  // The form may be closed while a photo is made ready: the photo is then
  // dropped, so it never lands on the next record opened.
  const open = useRef(false);
  useEffect(() => {
    open.current = true;
    return () => {
      open.current = false;
      setPreparing(false);
    };
  }, [setPreparing]);
  // A photo over the server's limits is made smaller; what cannot be used
  // gets a message.
  const pick = async (file) => {
    if (!file) return;
    setBusy(true);
    setPreparing(true);
    const { dataUrl, problem } = await preparePhoto(file);
    if (!open.current) return;
    setBusy(false);
    setPreparing(false);
    if (problem) {
      setError(name, { message: problem });
      return;
    }
    clearErrors(name);
    setValue(name, dataUrl, { shouldDirty: true });
  };
  return (
    <Field name={name} label={label} hint={PHOTO_RULES_TEXT} wide>
      {({ id, describedBy }) => (
        <div className="flex items-center gap-3">
          <div className="flex size-14 shrink-0 items-center justify-center overflow-hidden rounded-md border bg-muted">
            {preview ? <img src={preview} alt="" className="size-full object-cover" /> : <ImagePlus className="size-5 text-muted-foreground" aria-hidden="true" />}
          </div>
          <label htmlFor={id} className="inline-flex min-h-11 cursor-pointer items-center rounded-lg border px-3 text-sm font-medium hover:bg-accent sm:min-h-9">
            {busy ? 'Preparing the photo…' : preview ? 'Change picture' : 'Choose picture'}
            <input
              id={id}
              type="file"
              accept={IMAGE_ACCEPT}
              disabled={busy}
              className="sr-only"
              aria-describedby={describedBy}
              onChange={(e) => {
                pick(e.target.files?.[0]);
                e.target.value = '';
              }}
            />
          </label>
          {preview && (
            <Button type="button" variant="ghost" className="min-h-11 sm:min-h-9" disabled={busy} onClick={() => setValue(name, '', { shouldDirty: true })}>
              <X className="size-4" aria-hidden="true" /> Remove
            </Button>
          )}
        </div>
      )}
    </Field>
  );
}

export const STATUS_OPTIONS = [
  { value: 'Active', label: 'Active' },
  { value: 'Inactive', label: 'Inactive' },
];
