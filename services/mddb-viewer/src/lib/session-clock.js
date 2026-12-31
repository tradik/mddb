/**
 * How long a sign-in lasts: until nobody has used the app for IDLE_MS, or
 * until the lifetime of the token is over. The two times are kept in
 * sessionStorage, so a tab that is reloaded, or opened again after it was
 * closed, does not start a new period. Nothing else is stored.
 */

/** Signed out after this long without a key, a click, a touch or the wheel. */
export const IDLE_MS = 15 * 60_000;
/** The notice appears this long before that. */
export const WARNING_MS = 60_000;

const CLOCK_KEY = 'mddbViewer.clock';

function readClock() {
  try {
    return JSON.parse(sessionStorage.getItem(CLOCK_KEY));
  } catch {
    return null;
  }
}

const writeClock = (clock) => sessionStorage.setItem(CLOCK_KEY, JSON.stringify(clock));

/** Starts the times at a sign-in. */
export function startClock() {
  writeClock({ startedAt: Date.now(), usedAt: Date.now() });
}

/** Remembers that somebody used the app just now. */
export function recordUse() {
  writeClock({ ...readClock(), usedAt: Date.now() });
}

export function clearClock() {
  sessionStorage.removeItem(CLOCK_KEY);
}

/**
 * The lifetime the server gave a token, in milliseconds. It is counted from
 * the sign-in on this computer, whose clock may be wrong. Infinity when the
 * token does not say; the server then ends the session with a 401.
 */
export function tokenLifetime(token) {
  try {
    const { iat, exp } = JSON.parse(atob(token.split('.')[1].replaceAll('-', '+').replaceAll('_', '/')));
    return exp > iat ? (exp - iat) * 1000 : Infinity;
  } catch {
    return Infinity;
  }
}

/**
 * Where a session stands: `{ over }` is `expired`, `idle` or null, and
 * `secondsLeft` is set during the last minute before an idle sign-out. A
 * session without stored times starts now.
 */
export function sessionState(token) {
  if (!readClock()?.usedAt) startClock();
  const { startedAt, usedAt } = readClock();
  const now = Date.now();
  if (now - startedAt >= tokenLifetime(token)) return { over: 'expired', secondsLeft: null };
  const left = usedAt + IDLE_MS - now;
  if (left <= 0) return { over: 'idle', secondsLeft: null };
  return { over: null, secondsLeft: left <= WARNING_MS ? Math.ceil(left / 1000) : null };
}
