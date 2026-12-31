import { useCallback, useEffect, useState } from 'react';
import { authManager } from '@panel/lib/auth';
import { resetFeatures } from '@panel/lib/features';
import mddbClient from '@panel/lib/mddb-client';
import { onSessionRejected } from '@panel/lib/session-events';
import { clearClock, sessionState, startClock } from './session-clock';

/** What the sign-in form says about the session before it. */
const NOTICES = {
  signedOut: 'You are signed out.',
  idle: 'You were signed out because the viewer was not used for a while.',
  expired: 'Your session has ended. Sign in again.',
};

/**
 * Who may see what. `status` is `checking`, `signIn` (with `notice`),
 * `signedIn`, `noAuth` for a server that asks nobody to sign in, or
 * `unreachable` (with `error`).
 *
 * `end` forgets the token and everything the app has read: the pictures and
 * models live in the components of the signed-in page, which close and drop
 * them as they leave the screen.
 */
export function useSession() {
  const [session, setSession] = useState({ status: 'checking' });

  const end = useCallback((reason) => {
    authManager.clearToken();
    clearClock();
    resetFeatures();
    // Several requests can be refused at once; the first one says why.
    setSession((s) => (s.status === 'signIn' ? s : { status: 'signIn', notice: NOTICES[reason] }));
  }, []);

  const check = useCallback(async () => {
    const token = authManager.getToken();
    const over = token && sessionState(token).over;
    if (over) {
      end(over);
      return;
    }
    try {
      const { authEnabled } = await mddbClient.getConfig();
      if (!authEnabled) setSession({ status: 'noAuth' });
      else setSession({ status: authManager.isAuthenticated() ? 'signedIn' : 'signIn' });
    } catch (error) {
      // A 401 has come through onSessionRejected already.
      if (error.status !== 401) setSession({ status: 'unreachable', error });
    }
  }, [end]);

  useEffect(() => onSessionRejected(() => end(authManager.isAuthenticated() ? 'expired' : undefined)), [end]);
  useEffect(() => void check(), [check]);

  const onSignedIn = useCallback(() => {
    startClock();
    void check();
  }, [check]);

  return { ...session, end, check, onSignedIn };
}
