import { useState } from 'react';
import { createPortal } from 'react-dom';
import ConfirmDialog from '@panel/components/ConfirmDialog';

/**
 * The last minute before an idle sign-out. It stands above the open viewer,
 * which makes the page behind it inert and can fill the screen; only what is
 * inside the element that fills the screen is visible then.
 */
export default function IdleNotice({ secondsLeft, onStay, onSignOut }) {
  const [host] = useState(() => document.fullscreenElement ?? document.body);
  return createPortal(
    <ConfirmDialog title="Are you still there?" cancelLabel="Stay signed in" confirmLabel="Sign out now" onCancel={onStay} onConfirm={onSignOut}
      message={`The viewer has not been used for a while. You will be signed out in ${secondsLeft} ${secondsLeft === 1 ? 'second' : 'seconds'}.`} />,
    host,
  );
}
