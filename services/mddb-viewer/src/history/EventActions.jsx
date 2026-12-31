import { useState } from 'react';
import { Pencil, Trash2 } from 'lucide-react';
import { useAction } from '@panel/lib/use-action';
import { eventText } from '../lib/events';
import { writtenAt } from '@panel/lib/dicom-description';
import ErrorNote from '../ui/ErrorNote';
import { button, icon } from '../ui/styles';
import Attachments from './Attachments';

const writtenBy = (name, at) => [name, writtenAt(at)].filter(Boolean).join(', ');

/** Who entered an event, what it said before, and with write access its change and removal. */
export default function EventActions({ collection, event, readOnly, onEdit, onRemove, onAttach, onDetach }) {
  const [isAsking, setAsking] = useState(false);
  const { busy, error, run } = useAction();
  const { createdBy, createdAt, changedBy, changedAt, versions = [], attachments = [] } = event;
  const what = attachments.length > 0 ? 'versions and files' : 'versions';
  return (
    <div className="mt-1 space-y-1 text-xs">
      <p className="text-ink-soft">Entered by {writtenBy(createdBy, createdAt)}{changedAt ? `. Changed by ${writtenBy(changedBy, changedAt)}` : ''}</p>
      {versions.length > 0 && (
        <details>
          <summary className="cursor-pointer focus-visible:outline-2 focus-visible:outline-mark">Earlier versions ({versions.length})</summary>
          <ul className="mt-1 space-y-1 border-l border-line pl-3">
            {versions.map((version) => <li key={`${version.changedAt} ${version.createdAt}`} className="whitespace-pre-wrap"><span className="font-mono">{version.date}</span> {eventText(version)}<span className="block text-ink-soft">{writtenBy(version.changedBy ?? version.createdBy, version.changedAt ?? version.createdAt)}</span></li>)}
          </ul>
        </details>
      )}
      <Attachments collection={collection} files={attachments} onAdd={readOnly ? undefined : onAttach && ((files) => onAttach(event, files))} onRemove={readOnly ? undefined : onDetach} />
      {!readOnly && (
        <div className="flex flex-wrap gap-2 print:hidden">
          <button type="button" className={`${button} min-h-7! px-2! text-xs!`} onClick={() => onEdit(event)}><Pencil {...icon} /> Change</button>
          <button type="button" disabled={busy} className={`${button} min-h-7! px-2! text-xs!`} onClick={() => (isAsking ? void run(() => onRemove(event)) : setAsking(true))}><Trash2 {...icon} /> {isAsking ? `Delete it with its ${what}?` : 'Delete'}</button>
          {isAsking && <button type="button" className={`${button} min-h-7! px-2! text-xs!`} onClick={() => setAsking(false)}>Keep it</button>}
        </div>
      )}
      <ErrorNote error={error} />
    </div>
  );
}
