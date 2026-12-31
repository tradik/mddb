import { useState } from 'react';
import { ArrowRight, Save } from 'lucide-react';
import { useAction } from '@panel/lib/use-action';
import { factName, factOf, neededGroups, typedOf, unlockText } from '../lib/facts';
import Dialog from '../ui/Dialog';
import ErrorNote from '../ui/ErrorNote';
import { button, icon, primary } from '../ui/styles';
import FactField from './FactField';

const EMPTY = typedOf();

function Item({ need, readOnly, typed, onChange }) {
  const { fact, unlocks, references = [], studies = [], maxDays } = need;
  return (
    <li className="space-y-1 py-3">
      {readOnly ? <p className="font-medium">{factName(fact)}</p> : <FactField kind={need} typed={typed} onChange={onChange} />}
      {unlocks.length > 0 && <p className="text-xs text-ink-soft">Adds: {unlockText(unlocks)}.</p>}
      {references.length > 0 && <p className="text-xs text-ink-soft">Needed to compare with {references.length} published reference {references.length === 1 ? 'value' : 'values'}.</p>}
      {studies.length > 0 && <p className="text-xs text-ink-soft">Missing for the studies of {studies.map(({ studyDate = 'an unknown date' }) => studyDate).join(', ')}.{maxDays ? ` One taken up to ${maxDays} days before or after a study counts for it.` : ''}</p>}
    </li>
  );
}

/** What nobody has told about the patient and a report would gain from. It can be entered here or left out. */
export default function NeededFacts({ needed, readOnly, onSave, onContinue, onClose }) {
  const [typed, setTyped] = useState({});
  const { busy, error, run } = useAction();
  const { values, background } = neededGroups(needed);
  const entered = needed.map((need) => factOf(need, typed[need.fact] ?? EMPTY)).filter(Boolean);
  const itemOf = (need) => <Item key={need.fact} need={need} readOnly={readOnly} typed={typed[need.fact] ?? EMPTY} onChange={(next) => setTyped((all) => ({ ...all, [need.fact]: next }))} />;
  const submit = (event) => {
    event.preventDefault();
    void run(async () => {
      await onSave(entered);
      onContinue();
    });
  };
  return (
    <Dialog title="These details would add to the report" onClose={onClose}>
      <form onSubmit={submit} className="space-y-3 text-sm">
        {readOnly && <p>Nobody has entered them yet. An account with write access to this collection can do it.</p>}
        <ul className="divide-y divide-line">{values.map(itemOf)}</ul>
        {background.length > 0 && <details><summary className="cursor-pointer font-medium focus-visible:outline-2 focus-visible:outline-mark">Operations and conditions ({background.length})</summary><p className="mt-1 text-xs text-ink-soft">They explain what a scan shows, such as an organ that is not there.</p><ul className="divide-y divide-line">{background.map(itemOf)}</ul></details>}
        <ErrorNote error={error} />
        <div className="flex flex-wrap gap-2">
          {!readOnly && <button type="submit" disabled={busy || entered.length === 0} className={primary}><Save {...icon} /> Save and continue</button>}
          <button type="button" className={button} onClick={onContinue}><ArrowRight {...icon} /> Continue without</button>
        </div>
      </form>
    </Dialog>
  );
}
