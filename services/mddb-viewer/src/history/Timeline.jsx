import { Calculator, CircleCheck, ClipboardPen, FlaskConical, MessageCircleHeart, MonitorPlay, ScanLine, Stethoscope, StickyNote, Syringe } from 'lucide-react';
import { historyRows } from '../lib/patient-history';
import { button, icon } from '../ui/styles';
import EventActions from './EventActions';

const ICONS = { study: ScanLine, procedure: Syringe, event: Stethoscope, result: FlaskConical, note: StickyNote, decision: CircleCheck, conclusion: ClipboardPen, explanation: MessageCircleHeart, calculation: Calculator };
const small = `${button} min-h-7! px-2! text-xs! print:hidden`;

/** The entries of some `groups`, the oldest first, with the time between. `mayOpen(seriesKey)` says whether a study can be shown, and `onNote(start)` starts a note that belongs to an entry. */
export default function Timeline({ collection, history, groups, events, readOnly, mayOpen, onOpen, onOpenCalculation, onNote, onEdit, onRemove, onAttach, onDetach }) {
  const entries = historyRows(history, groups);
  if (entries.length === 0) return <p className="text-sm">Nothing is stored or entered here yet.</p>;
  return (
    <ol className="text-sm">
      {entries.map(({ ref, type, group, date, gap, title, facts, rows, texts, eventKey, studyKey, seriesKey }) => {
        const Icon = ICONS[group] ?? ICONS[type];
        const event = events.find(({ key }) => key === eventKey);
        const { calculation } = history.entries.find((entry) => entry.ref === ref);
        return (
          <li key={ref}>
            {gap && <p className="ml-3 border-l border-edge py-2 pl-7 text-xs text-ink-soft">{gap}</p>}
            <article aria-label={`${date}, ${title}`} className="flex break-inside-avoid gap-3">
              <span className={`grid h-7 w-7 shrink-0 place-items-center rounded-full border ${type === 'study' ? 'border-mark text-mark' : 'border-edge text-ink-soft'}`}><Icon {...icon} /></span>
              <div className="min-w-0 flex-1 pt-0.5">
                <p className="flex flex-wrap items-center gap-x-3"><span className="font-mono">{date}</span><strong className="font-semibold">{title}</strong>
                  {seriesKey && mayOpen(seriesKey) && <button type="button" className={small} onClick={() => onOpen(seriesKey)}><MonitorPlay {...icon} /> Open</button>}
                  {calculation && onOpenCalculation && <button type="button" className={small} onClick={() => onOpenCalculation(calculation.key)}><Calculator {...icon} /> Open</button>}
                  {onNote && ['study', 'procedure', 'event', 'result'].includes(group) && <button type="button" className={small} aria-label={`Add a note to: ${date}, ${title}`} onClick={() => onNote(studyKey ? { study: studyKey } : { event: eventKey })}><StickyNote {...icon} /> Add a note</button>}
                </p>
                {rows.length > 0 && <dl className="mt-1 grid gap-x-4 gap-y-0.5 text-xs sm:grid-cols-[minmax(12rem,max-content)_1fr]">{rows.map(([name, text], i) => <div key={`${name} ${i}`} className="contents"><dt className="text-ink-soft">{name}</dt><dd>{text}</dd></div>)}</dl>}
                {facts.map((fact) => <p key={fact} className="text-xs text-ink-soft">{fact}</p>)}
                {texts.map((text) => <p key={text} className="mt-1 whitespace-pre-wrap">{text}</p>)}
                {event && <EventActions collection={collection} event={event} readOnly={readOnly} onEdit={onEdit} onRemove={onRemove} onAttach={onAttach} onDetach={onDetach} />}
              </div>
            </article>
          </li>
        );
      })}
    </ol>
  );
}
