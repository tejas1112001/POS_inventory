// Partner referral links (https://mintobill.com/?ref=MBPXXXXXX). The code
// is kept in this browser for 30 days, and the demo form sends it along so
// the request is credited to the partner. Browser-only: never call these
// while rendering, only in effects and event handlers.

const KEY = 'mb_partner_ref';
const DAYS = 30;
const CODE = /^MBP[0-9A-Z]{6}$/;

/** Save ?ref= from the current address, if it is a partner code. */
export function captureReferral(search) {
  try {
    const ref = new URLSearchParams(search).get('ref')?.trim().toUpperCase();
    if (ref && CODE.test(ref)) localStorage.setItem(KEY, JSON.stringify({ ref, at: Date.now() }));
  } catch {
    // Storage can be off (private mode): the link then works for this page only.
  }
}

/** The saved partner code, or ''. */
export function savedReferral() {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) || 'null');
    if (v && CODE.test(v.ref) && Date.now() - v.at < DAYS * 864e5) return v.ref;
  } catch {
    // ignore
  }
  return '';
}
