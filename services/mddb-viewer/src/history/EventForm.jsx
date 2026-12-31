import { useState } from 'react';
import { Save } from 'lucide-react';
import { useAction } from '@panel/lib/use-action';
import { CLEARED, DATE_PATTERN, EVENT_ORGANS, KINDS, MAX_NOTE, SIDES, fieldsOf, formOf, isLaboratory, isNote, isResult, mayBeCleared, sideOfOrgan } from '../lib/events';
import { TESTS, UNITS } from '../lib/laboratory';
import ErrorNote from '../ui/ErrorNote';
import { Choice, Labelled } from '../ui/Fields';
import { button, field, icon, primary } from '../ui/styles';
import ResultFields from './ResultFields';

const NAMES = { note: 'note', result: 'result' };
const NOTHING = { studies: [], events: [] };
/** What can be chosen; an entry keeps what it belongs to when nothing here has its name. */
function choicesOf(list, chosen, name) {
  const known = Object.fromEntries(list.map(({ key, title }) => [key, title]));
  return chosen && !known[chosen] ? { ...known, [chosen]: `The ${name} chosen before` } : known;
}

/**
 * What a clinician enters: something that happened besides the scans, a note
 * or a result of another examination. It is new, with the fields of `start`,
 * or a change of `event`. `findings` and `links` are what it can belong to.
 */
export default function EventForm({ event, start = {}, findings, links = NOTHING, onSave, onClose }) {
  const [form, setForm] = useState(() => formOf(event ?? start));
  const { busy, error, run } = useAction();
  const { kind, organ, value } = form;
  const name = NAMES[kind] ?? 'event';
  const title = event ? `Change the ${name}` : `New ${name}`;
  const bind = (of) => ({ value: form[of], onChange: ({ target }) => setForm((now) => ({ ...now, [of]: target.value })) });
  const ownSide = sideOfOrgan(organ);
  /** `[field, label, choices, hint]` of what an entry can belong to. */
  const belongs = [['finding', 'Finding', choicesOf(findings, form.finding, 'finding'), 'Findings with a stored outline or a decision'], ['study', 'Study', choicesOf(links.studies, form.study, 'study')], ['event', 'Event or result', choicesOf(links.events.filter(({ key }) => key !== event?.key), form.event, 'event')]];
  const submit = (submitted) => {
    submitted.preventDefault();
    void run(async () => {
      await onSave(fieldsOf(form), event);
      onClose();
    });
  };
  return (
    <form onSubmit={submit} aria-label={title} className="space-y-3 rounded-sm border border-edge bg-raised p-4">
      <h4 className="font-semibold">{title}</h4>
      <div className="flex flex-wrap gap-3">
        <Labelled text="Date" hint="YYYY-MM-DD, or YYYY-MM or YYYY if no more is known">{(id) => <input id={id} required pattern={DATE_PATTERN} title="YYYY-MM-DD, YYYY-MM or YYYY" autoComplete="off" inputMode="numeric" className={`${field} font-mono`} {...bind('date')} />}</Labelled>
        {name === 'event' && <Choice text="What happened" required empty="Choose" choices={KINDS} {...bind('kind')} />}
        <Choice text="Organ" empty="Not stated" choices={EVENT_ORGANS} {...bind('organ')} />
        <Choice text="Side" empty="Not stated" choices={SIDES} {...bind('side')} value={ownSide ?? form.side} disabled={ownSide !== undefined} />
        {belongs.filter(([, , choices]) => Object.keys(choices).length > 0).map(([of, text, choices, hint]) => <Choice key={of} text={text} hint={hint} empty="None in particular" choices={choices} {...bind(of)} />)}
        {mayBeCleared(kind) && <Choice text="Did a scan afterwards show no stone?" empty="Not stated" choices={CLEARED} {...bind('clearedConfirmedByImaging')} />}
        {isLaboratory(kind) && (
          <>
            <Choice text="Test" required empty="Choose" choices={TESTS} {...bind('test')} />
            <Labelled text="Value" className="w-32">{(id) => <input id={id} type="number" step="any" autoComplete="off" className={`${field} font-mono`} {...bind('value')} />}</Labelled>
            <Choice text="Unit" required={value !== ''} disabled={value === ''} empty="Choose" choices={UNITS} {...bind('unit')} />
          </>
        )}
      </div>
      {isResult(kind) && <ResultFields bind={bind} items={form.items} onItems={(items) => setForm((now) => ({ ...now, items }))} />}
      <Labelled text="Note" className="max-w-2xl" hint="It may hold personal data. It is stored as typed, and everybody who may read this collection can read it.">
        {(id) => <textarea id={id} rows={3} required={isNote(kind)} maxLength={MAX_NOTE} className={`${field} py-1.5`} {...bind('note')} />}
      </Labelled>
      <ErrorNote error={error} />
      {error?.body?.reason === 'changed' && <p className="text-sm">The list now has the current version. If you save again, your entries replace it.</p>}
      <div className="flex gap-2">
        <button type="submit" disabled={busy} className={primary}><Save {...icon} /> Save</button>
        <button type="button" className={button} onClick={onClose}>Cancel</button>
      </div>
    </form>
  );
}
