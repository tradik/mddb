import Dialog from '../ui/Dialog';
import { button, primary } from '../ui/styles';

/** The last minute before the sign-out of somebody who has not used the viewer. */
export default function IdleNotice({ secondsLeft, onStay, onSignOut }) {
  return (
    <Dialog title="Are you still there?" role="alertdialog" onClose={onStay}>
      <p className="text-sm text-ink-soft">
        The viewer has not been used for a while. You will be signed out in {secondsLeft} {secondsLeft === 1 ? 'second' : 'seconds'}.
      </p>
      <div className="mt-5 flex flex-wrap justify-end gap-2">
        <button type="button" className={button} onClick={onSignOut}>Sign out now</button>
        <button type="button" autoFocus className={primary} onClick={onStay}>Stay signed in</button>
      </div>
    </Dialog>
  );
}
