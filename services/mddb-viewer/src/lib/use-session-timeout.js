import { useCallback, useEffect, useState } from 'react';
import { authManager } from '@panel/lib/auth';
import { recordUse, sessionState } from './session-clock';

const USES = ['pointerdown', 'pointermove', 'keydown', 'wheel'];
/** Moving the pointer is recorded this often at most. */
const RECORD_EVERY_MS = 1000;

/**
 * Watches the session while somebody is signed in and calls `onOver(reason)`
 * when it is over. Returns the seconds left during the last minute, else
 * null, and `stay()`, which starts the idle time again. During that minute
 * only `stay` does: a touch of the mouse must not take the notice away before
 * it was read.
 */
export function useSessionTimeout(onOver) {
  const [secondsLeft, setSecondsLeft] = useState(null);

  /** Looks at the clock; true when the session goes on without a notice. */
  const check = useCallback(() => {
    const state = sessionState(authManager.getToken());
    if (state.over) onOver(state.over);
    setSecondsLeft(state.secondsLeft);
    return !state.over && state.secondsLeft === null;
  }, [onOver]);

  const stay = useCallback(() => {
    recordUse();
    check();
  }, [check]);

  useEffect(() => {
    let recordedAt = 0;
    // The clock is read before a use counts: a computer that slept through
    // the idle time is not signed in again by the first key.
    const onUse = () => {
      if (Date.now() - recordedAt < RECORD_EVERY_MS || !check()) return;
      recordedAt = Date.now();
      recordUse();
    };
    const timer = setInterval(check, 1000);
    const options = { capture: true, passive: true };
    USES.forEach((type) => window.addEventListener(type, onUse, options));
    document.addEventListener('visibilitychange', check);
    check();
    return () => {
      clearInterval(timer);
      USES.forEach((type) => window.removeEventListener(type, onUse, options));
      document.removeEventListener('visibilitychange', check);
    };
  }, [check]);

  return { secondsLeft, stay };
}
