/**
 * Tells whoever cares that the server refused the session token (401). The
 * client reports it for every request; the imaging viewer app signs out on it.
 */
const listeners = new Set();

/** Calls `listener` on every refusal; returns the way to stop. */
export function onSessionRejected(listener) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function reportSessionRejected() {
  listeners.forEach((listener) => listener());
}
