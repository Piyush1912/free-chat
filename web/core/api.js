// Drift: the HTTP boundary. Every request carries the session token and
// every failure becomes an Error whose message the server wrote for people.

import { state } from './state.js';

export async function api(method, path, body) {
  const headers = {};
  if (state.token) headers.Authorization = `Bearer ${state.token}`;
  const isForm = body instanceof FormData;
  if (body && !isForm) headers['Content-Type'] = 'application/json';
  let res;
  try {
    res = await fetch(path, { method, headers, body: isForm ? body : body && JSON.stringify(body) });
  } catch {
    // fetch only throws when no answer came back; its own text ("Failed
    // to fetch") means nothing to people.
    const err = new Error('Could not reach Drift. Check your internet connection and try again.');
    err.status = 0;
    throw err;
  }
  const text = await res.text();
  let data = null;
  try { data = text ? JSON.parse(text) : null; } catch { /* non-JSON error page */ }
  if (!res.ok) {
    // A server fault says only "internal server error", and a proxy's error
    // page is not JSON: neither tells people anything they can act on.
    const said = res.status < 500 && data?.error;
    const err = new Error(said || 'Something went wrong on our side. Please try again in a moment.');
    err.status = res.status;
    // code names a refusal the page reacts to, such as code_needed: the
    // sign-in card then asks for a two-step code.
    err.code = data?.code || '';
    throw err;
  }
  return data;
}

// IMAGE_TYPES is what the server accepts (SPEC section 2).
export const IMAGE_TYPES = 'image/jpeg,image/png,image/gif,image/webp';

export async function uploadPhoto(file) {
  const fd = new FormData();
  fd.append('image', file);
  return api('POST', '/media/upload', fd);
}
