import { useEffect, useId, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { CalendarPlus, FlaskConical, LoaderCircle, Printer, Search, StickyNote, X } from 'lucide-react';
import { linksOf, organText, today } from '../lib/events';
import { GROUPS, STATEMENTS, findingChoices, newestOutlines } from '../lib/patient-history';
import { useHistory } from '../lib/use-history';
import EventForm from '../history/EventForm';
import Timeline from '../history/Timeline';
import HypothesesDialog from '../hypotheses/HypothesesDialog';
import ErrorNote from '../ui/ErrorNote';
import IconButton from '../ui/IconButton';
import { button, icon } from '../ui/styles';
import AboutPatient from './AboutPatient';
import ExportCard from './ExportCard';
import ImagingOverTime from './ImagingOverTime';
import OtherResults from './OtherResults';

const Busy = ({ children }) => <p role="status" className="flex items-center gap-2 text-sm"><LoaderCircle {...icon} className="h-4 w-4 animate-spin text-mark motion-reduce:animate-none" /> {children}</p>;
const ALL = Object.keys(GROUPS);
/** What can be entered; a server without the card knows events only. */
const ADD = [
  { label: 'Add a note', icon: StickyNote, start: () => ({ kind: 'note', date: today() }), isNew: true }, { label: 'Add a result', icon: FlaskConical, start: () => ({ kind: 'result' }), isNew: true },
  { label: 'Add an event', icon: CalendarPlus, start: () => ({}) },
];

function Section({ title, className = '', children }) {
  return <section aria-label={title} data-section={title} className={`${className} results-section scroll-mt-16 border-t border-edge pt-4`}><h3 className="mb-3 text-lg font-semibold">{title}</h3>{children}</section>;
}

/** Chooses one group of the timeline, or all. */
function Filter({ group, groups, onChange }) {
  return (
    <div role="group" aria-label="Show in the timeline" className="mb-3 flex flex-wrap gap-2 print:hidden">
      {[[null, 'Everything'], ...groups.map((id) => [id, GROUPS[id]])].map(([id, name]) => <button key={name} type="button" aria-pressed={group === id} className={button} onClick={() => onChange(id)}>{name}</button>)}
    </div>
  );
}

/**
 * All that is known about a patient on one page: facts, what happened in order
 * of time, what the scans show on every date, results of other examinations,
 * and what clinicians decided. `can` says what the server offers. Series in
 * `seriesKeys` can be opened, through `onOpen(seriesKey, centre)`.
 */
export default function PatientCard({ patient, facts, can, seriesKeys, onOpen, onClose }) {
  const { collection, subjectId, readOnly } = patient;
  const id = useId();
  const ref = useRef(null);
  const { data, error, busy, load, save, remove, attach, detach, analyse, at, analysisError } = useHistory({ collection, subjectId, can });
  /** The entry in the form: `{ start }` for a new one, `{ key }` for a change. */
  const [edited, setEdited] = useState(null);
  const [calculation, setCalculation] = useState(null);
  const [group, setGroup] = useState(null);
  useEffect(() => {
    const dialog = ref.current;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  const mayOpen = (key) => seriesKeys.includes(key);
  const open = (...place) => {
    onClose();
    onOpen(...place);
  };
  const edit = (next) => {
    setEdited(next);
    ref.current.scrollTop = 0;
  };
  const { history, events = [], results } = data ?? {};
  /** The current version, which a refused change is made to the next time. */
  const event = events.find(({ key }) => key === edited?.key);
  /** A fact changes the values calculated from it. */
  const andLoad = (change) => async (value) => {
    await change(value);
    if (can.events) await load();
  };
  const canAdd = !readOnly && can.events;
  const links = history && linksOf(history.entries.filter(({ study }) => study?.key).map(({ study: { key }, date }) => ({ key, date })), events);
  const form = history && (edited?.start || event) && <EventForm key={JSON.stringify(edited)} event={event} start={edited.start} findings={findingChoices(history)} links={can.card ? links : undefined} onSave={save} onClose={() => setEdited(null)} />;
  const shared = history && { collection, history, events, readOnly, mayOpen, onOpen: open, onOpenCalculation: can.weigh && setCalculation, onNote: canAdd && can.card && ((belongs) => edit({ start: { kind: 'note', date: today(), ...belongs } })), onEdit: ({ key }) => edit({ key }), onRemove: remove, onAttach: can.attach && attach, onDetach: can.attach && detach };
  const sections = [facts.isOn && 'Patient', ...(history ? ['Timeline', 'Imaging over time', can.card && 'Other results', 'Decisions and texts'] : [])].filter(Boolean);
  const goTo = (title) => ref.current.querySelector(`[data-section="${title}"]`).scrollIntoView();
  return createPortal(
    <dialog ref={ref} aria-labelledby={id} onCancel={(cancel) => { cancel.preventDefault(); onClose(); }} className="results-sheet m-0 h-dvh max-h-none w-screen max-w-none overflow-y-auto bg-page p-0 text-ink">
      <div className="sticky top-0 z-10 flex flex-wrap items-center gap-2 border-b border-line bg-panel px-4 py-2 print:hidden">
        <IconButton icon={X} label="Close the patient card" place="end" onClick={onClose} />
        {canAdd && ADD.filter(({ isNew }) => can.card || !isNew).map(({ label, icon: Icon, start }) => <button key={label} type="button" disabled={!history || Boolean(form)} className={button} onClick={() => edit({ start: start() })}><Icon {...icon} /> {label}</button>)}
        {can.review && history && newestOutlines(history).length > 0 && <button type="button" disabled={Boolean(at)} className={button} onClick={() => void analyse()}><Search {...icon} /> Look for findings on all dates</button>}
        <button type="button" disabled={busy} className={button} onClick={() => window.print()}><Printer {...icon} /> Print or save as PDF</button>
      </div>
      <article className="mx-auto max-w-5xl space-y-6 px-6 py-6">
        <div>
          <h2 id={id} className="text-2xl font-semibold">Patient card of {subjectId}</h2>
          <p className="mt-3 border-l-2 border-warn pl-3 text-sm">What is stored and entered about this patient, for a clinician to assess. &quot;Not measured yet&quot; says nothing about what a scan shows.</p>
          {history?.truncated && <p className="mt-2 text-sm text-warn">The patient has {history.studiesTotal} studies. The oldest are left out.</p>}
          {readOnly && can.events && <p className="mt-2 text-sm text-ink-soft print:hidden">Your account can read this card but not add to it.</p>}
          <nav aria-label="Parts of the card" className="mt-3 flex flex-wrap gap-2 print:hidden">{sections.map((title) => <button key={title} type="button" className={button} onClick={() => goTo(title)}>{title}</button>)}</nav>
        </div>
        {can.events && !history && busy && <Busy>Loading the history…</Busy>}
        {at && <Busy>Looking for findings in: {organText(at).toLowerCase()}. This can take a minute.</Busy>}
        <ErrorNote error={error} onRetry={() => void load()} />
        <ErrorNote error={analysisError} />
        {form && <div className="print:hidden">{form}</div>}
        {facts.isOn && <Section title="Patient"><AboutPatient facts={{ ...facts, save: andLoad(facts.save), remove: andLoad(facts.remove) }} history={history} readOnly={readOnly} /></Section>}
        {history && (
          <>
            <Section title="Timeline">
              <Filter group={group} groups={can.card ? ALL : ALL.filter((name) => name !== 'note')} onChange={setGroup} />
              <Timeline groups={group ? [group] : ALL} {...shared} />
            </Section>
            <Section title="Imaging over time"><ImagingOverTime history={history} mayOpen={mayOpen} onOpen={open} /></Section>
            {can.card && <Section title="Other results"><OtherResults results={results} /></Section>}
            <Section title="Decisions and texts"><Timeline groups={[STATEMENTS]} {...shared} /></Section>
            {can.card && <Section title="Give the card to a language model" className="print:hidden"><div className="flex flex-wrap items-center gap-2"><ExportCard patient={patient} version={JSON.stringify([events, facts.version])} /></div></Section>}
          </>
        )}
      </article>
      {calculation && <HypothesesDialog collection={collection} subjectId={subjectId} readOnly={readOnly} storedKey={calculation} onClose={() => { setCalculation(null); void load(); }} />}
    </dialog>,
    document.body,
  );
}
