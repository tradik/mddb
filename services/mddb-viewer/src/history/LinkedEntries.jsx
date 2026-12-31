import { FlaskConical, StickyNote } from 'lucide-react';
import { eventRows, eventTitle, groupOf } from '../lib/events';
import { icon } from '../ui/styles';
import Attachments from './Attachments';

const ICONS = { note: StickyNote, result: FlaskConical };

/** Notes and results a clinician entered, as they stand: nothing is concluded from them. */
export default function LinkedEntries({ collection, entries }) {
  if (entries.length === 0) return null;
  return (
    <ul aria-label="Entered by clinicians" className="space-y-2 text-xs">
      {entries.map((entry) => {
        const Icon = ICONS[groupOf(entry.kind)];
        return (
          <li key={entry.key} className="flex gap-2 border-l-2 border-edge pl-2">
            <Icon {...icon} />
            <div className="min-w-0">
              <p><span className="font-mono">{entry.date}</span> <span className="font-medium">{eventTitle(entry)}</span></p>
              {eventRows(entry).map(([name, text], at) => <p key={`${name} ${at}`}>{name}: {text}</p>)}
              {[entry.conclusion, entry.note].filter(Boolean).map((text) => <p key={text} className="whitespace-pre-wrap">{text}</p>)}
              <Attachments collection={collection} files={entry.attachments} />
              {entry.createdBy && <p className="text-ink-soft">Entered by {entry.createdBy}</p>}
            </div>
          </li>
        );
      })}
    </ul>
  );
}
