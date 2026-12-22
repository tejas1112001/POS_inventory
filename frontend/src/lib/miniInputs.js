// Shared attributes of the variant-row inputs (Edit Product, Quick add).

// Big enough to tap on a phone, compact on a wide screen.
export const miniInputCls =
  'h-11 w-full min-w-0 rounded-lg border border-input bg-card px-3 text-base outline-none focus-visible:border-primary focus-visible:ring-[3px] focus-visible:ring-ring/25 aria-[invalid=true]:border-danger disabled:bg-muted disabled:text-muted-foreground sm:h-9 sm:text-sm';

// inputProps are the shared attributes of a MiniField input.
export function inputProps(id, error, warning) {
  return {
    id,
    className: miniInputCls,
    'aria-invalid': error ? true : undefined,
    'aria-describedby': error || warning ? `${id}-note` : undefined,
  };
}

// Decimal and whole-number keypads on phones.
export const moneyAttrs = { type: 'text', inputMode: 'decimal', autoComplete: 'off' };
export const qtyAttrs = (fractional) => ({ type: 'text', inputMode: fractional ? 'decimal' : 'numeric', autoComplete: 'off' });
