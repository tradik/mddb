/** Statuses that ask to come back later. */
const BUSY = new Set([429, 503]);
const TRIES = 6;
const DEFAULT_WAIT_S = 2;
const MAX_WAIT_S = 20;

/** Resolves after `seconds`, or rejects at once when `signal` is aborted. */
export function pause(seconds, signal) {
  return new Promise((resolve, reject) => {
    const timer = setTimeout(resolve, seconds * 1000);
    signal?.addEventListener('abort', () => {
      clearTimeout(timer);
      reject(signal.reason);
    }, { once: true });
  });
}

/** Asks again for as long as the server says that it is busy, a few times. */
export async function whenFree(ask, signal) {
  for (let left = TRIES; ; left -= 1) {
    try {
      return await ask();
    } catch (error) {
      const { status, retryAfter = DEFAULT_WAIT_S } = error.cause ?? error;
      if (left === 0 || !BUSY.has(status)) throw error;
      await pause(Math.min(MAX_WAIT_S, retryAfter), signal);
    }
  }
}
