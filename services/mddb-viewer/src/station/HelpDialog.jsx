import { KEY_HELP } from '../lib/tools';
import Dialog from '../ui/Dialog';
import { primary } from '../ui/styles';

/** Every key and mouse action of the station. */
export default function HelpDialog({ onClose }) {
  return (
    <Dialog title="Mouse and keys" onClose={onClose}>
      <p className="text-sm text-ink-soft">
        The wheel moves through the images, and with Ctrl it zooms. A drag does what the chosen tool says. A double click fills the station with a pane, and another one brings the others back. The slider beside an image moves through the images too.
      </p>
      <dl className="mt-4 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-sm">
        {KEY_HELP.map(([keys, action]) => (
          <div key={keys} className="contents"><dt className="font-mono text-mark">{keys}</dt><dd>{action}</dd></div>
        ))}
      </dl>
      <button type="button" autoFocus className={`${primary} mt-5`} onClick={onClose}>Close</button>
    </Dialog>
  );
}
