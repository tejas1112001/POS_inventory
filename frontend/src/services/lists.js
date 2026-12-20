import { api } from './api';
import { toast } from '../../shared/toast/store';

// loadLists gets the lists behind a form's dropdowns, in the order of
// paths. Each loads on its own: one that fails comes back empty and the
// others still work (a role without "View suppliers" used to empty every
// dropdown of the form). Missing permission is normal and stays quiet.
export async function loadLists(paths) {
  const results = await Promise.allSettled(paths.map((p) => api.get(p, { quiet: true })));
  if (results.some((r) => r.status === 'rejected' && r.reason?.status !== 403)) {
    toast.error('Some lists did not load. Check your connection and reload the page.');
  }
  return results.map((r) => (r.status === 'fulfilled' && Array.isArray(r.value) ? r.value : []));
}
