import { useState } from 'react';
import { FlaskConical, StickyNote } from 'lucide-react';
import { linksOf, today } from '../lib/events';
import Dialog from '../ui/Dialog';
import { button, icon } from '../ui/styles';
import EventForm from './EventForm';

/**
 * Adds a note or a result from the station. `belongs` is what the entry is
 * about, such as `{ study }` or `{ finding }`; `findings` names the finding.
 */
export default function AddEntry({ station: { readOnly, entries, studies }, belongs, findings = [] }) {
  const [start, setStart] = useState(null);
  if (readOnly || !entries.isOn) return null;
  const links = linksOf(studies.map(({ key, studyDate }) => ({ key, date: studyDate })), entries.events);
  const close = () => setStart(null);
  return (
    <div className="flex flex-wrap gap-2 print:hidden">
      <button type="button" className={button} onClick={() => setStart({ kind: 'note', date: today(), ...belongs })}><StickyNote {...icon} /> Add a note</button>
      <button type="button" className={button} onClick={() => setStart({ kind: 'result', ...belongs })}><FlaskConical {...icon} /> Add a result</button>
      {start && <Dialog title={start.kind === 'note' ? 'Add a note' : 'Add a result of another examination'} className="w-[min(56rem,94vw)]" onClose={close}><EventForm start={start} findings={findings} links={links} onSave={entries.add} onClose={close} /></Dialog>}
    </div>
  );
}
