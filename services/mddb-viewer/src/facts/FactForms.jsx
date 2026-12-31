import { useState } from 'react';
import { Save, Trash2 } from 'lucide-react';
import { useAction } from '@panel/lib/use-action';
import { factName, factOf, factText, sourceText, typedOf } from '../lib/facts';
import ErrorNote from '../ui/ErrorNote';
import { button, icon, primary } from '../ui/styles';
import FactField from './FactField';

/** What does not change with time, or only once. Everything typed is saved together, and an emptied field deletes its fact. */
export function SingleFacts({ groups, onSave, onRemove }) {
  /** Only what was typed, by fact, so that what is loaded meanwhile shows in the other fields. */
  const [edits, setEdits] = useState({});
  const typed = Object.fromEntries(groups.map(({ kind, entered }) => [kind.fact, edits[kind.fact] ?? typedOf(entered)]));
  const { busy, error, run } = useAction();
  const changed = groups.filter(({ kind, entered }) => JSON.stringify(typed[kind.fact]) !== JSON.stringify(typedOf(entered)));
  const submit = (event) => {
    event.preventDefault();
    void run(async () => {
      const facts = changed.map(({ kind }) => factOf(kind, typed[kind.fact])).filter(Boolean);
      for (const { entered } of changed.filter(({ kind }) => typed[kind.fact].text === '')) await onRemove(entered);
      if (facts.length > 0) await onSave(facts);
      // What was typed during the save stays.
      setEdits((now) => Object.fromEntries(Object.entries(now).filter(([fact, value]) => value !== edits[fact])));
    });
  };
  return (
    <form onSubmit={submit} aria-label="About the patient" className="space-y-3">
      {groups.map(({ kind, entered, stated }) => (
        <div key={kind.fact}>
          <FactField kind={kind} typed={typed[kind.fact]} onChange={(next) => setEdits((all) => ({ ...all, [kind.fact]: next }))} />
          {stated && <p className="mt-0.5 text-xs text-ink-soft">The study states: {factText(stated, kind.unit)}.{entered ? '' : ' It is used as long as nothing is entered.'}</p>}
        </div>
      ))}
      <ErrorNote error={error} />
      <button type="submit" disabled={busy || changed.length === 0} className={primary}><Save {...icon} /> Save</button>
    </form>
  );
}

/** A fact with a day, such as the weight: its entries and the fields for another one. */
export function DatedFact({ group: { kind, entries }, readOnly, onSave, onRemove }) {
  const [typed, setTyped] = useState(typedOf());
  const { busy, error, run } = useAction();
  const submit = (event) => {
    event.preventDefault();
    void run(async () => {
      await onSave([factOf(kind, typed)]);
      // A value typed during the save stays.
      setTyped((now) => (now === typed ? typedOf() : now));
    });
  };
  return (
    <section aria-label={factName(kind.fact)} className="space-y-2">
      <h4 className="text-sm font-semibold">{factName(kind.fact)}</h4>
      {entries.length === 0 && <p className="text-xs text-ink-soft">Not entered.</p>}
      <ul className="space-y-1">
        {entries.map((entry) => (
          <li key={entry.key ?? entry.studyKey} className="flex flex-wrap items-center gap-x-3 text-xs">
            <span className="font-mono">{entry.date}</span><span className="font-mono">{factText(entry, kind.unit)}</span><span className="text-ink-soft">{sourceText(entry.source)}</span>
            {!readOnly && entry.key && <button type="button" disabled={busy} aria-label={`Delete the entry of ${entry.date}`} className={`${button} min-h-7! px-2! text-xs! print:hidden`} onClick={() => void run(() => onRemove(entry))}><Trash2 {...icon} /> Delete</button>}
          </li>
        ))}
      </ul>
      {!readOnly && <form onSubmit={submit} className="flex flex-wrap items-end gap-2 print:hidden"><FactField kind={kind} typed={typed} onChange={setTyped} /><button type="submit" disabled={busy || typed.text === ''} className={button}><Save {...icon} /> Add</button></form>}
      <ErrorNote error={error} />
    </section>
  );
}
