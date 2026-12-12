// Partner portal API (backend/internal/partners, /api/partners on the main
// address). The session is an HttpOnly cookie; every request carries the
// X-Requested-With header the server's CSRF check asks for.

export class ApiError extends Error {
  constructor(message, { status = 0, code = '', fields = null, retryAfter = null } = {}) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.fields = fields;
    this.retryAfter = retryAfter;
  }
}

export async function partnerApi(method, path, body) {
  const headers = { Accept: 'application/json', 'X-Requested-With': 'fetch' };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  let res;
  try {
    res = await fetch(`/api/partners${path}`, {
      method,
      headers,
      credentials: 'same-origin',
      cache: 'no-store',
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError('Cannot reach the server. Check your internet connection and try again.', { code: 'NETWORK' });
  }
  if (res.status === 204) return null;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const retry = Number(res.headers.get('Retry-After'));
    let msg = data.error || `Request failed (${res.status})`;
    if (res.status === 429) {
      msg = data.code === 'ACCOUNT_LOCKED'
        ? 'Too many wrong passwords. Your account is locked for a few minutes; try again later or reset your password.'
        : 'Too many attempts. Please wait a few minutes and try again.';
    }
    throw new ApiError(msg, { status: res.status, code: data.code || '', fields: data.fields || null, retryAfter: retry > 0 ? retry : null });
  }
  return data;
}

export const api = {
  get: (p) => partnerApi('GET', p),
  post: (p, b) => partnerApi('POST', p, b ?? {}),
};
