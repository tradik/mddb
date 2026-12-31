/**
 * The request shapes the client modules in this folder share, sent through
 * the MDDB client's authenticated `request()` (so errors become the client's
 * "API Error (<status>): <server message>" with `status` and `body`).
 */

/** POSTs `body` as JSON to `path`; `options` may carry an abort `signal`. */
export function postJson(client, path, body, options = {}) {
  return client.request(path, { ...options, method: 'POST', body: JSON.stringify(body) });
}

/** `path` with the set values of `params` as its query string. */
export function withQuery(path, params) {
  const query = new URLSearchParams();
  for (const [name, value] of Object.entries(params)) {
    if (value !== undefined && value !== null && value !== '') query.set(name, String(value));
  }
  const qs = query.toString();
  return qs ? `${path}?${qs}` : path;
}

/** GETs `path` with `params` as its query string (empty values left out). */
export function getWithQuery(client, path, params = {}, options = {}) {
  return client.request(withQuery(path, params), { ...options, method: 'GET' });
}
