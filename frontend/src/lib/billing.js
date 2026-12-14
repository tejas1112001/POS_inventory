// Plan prices are in minor units (paise, cents) of the plan's currency.
export function money(minor, currency) {
  try {
    return new Intl.NumberFormat('en-IN', { style: 'currency', currency: currency || 'INR' }).format((Number(minor) || 0) / 100);
  } catch {
    return `${(Number(minor) || 0) / 100} ${currency || ''}`;
  }
}

// Only https links from the billing provider are followed.
export const safeUrl = (u) => (typeof u === 'string' && /^https:\/\/[^\s"<>]+$/i.test(u) ? u : null);

export const failText = (err) => (err.status === 503 ? 'The payment service is not answering. Try again in a few minutes.' : err.message);
