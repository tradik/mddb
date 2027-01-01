import { useId } from 'react';
import { FIELDS, factorGroups, problemOf, shareText } from '../lib/hypotheses';
import { field, label } from '../ui/styles';
import ClassMark from './ClassMark';

/** What the server says of an input that rests on the clinician alone, which the page shows by itself. */
const ENTERED = new Set(['not entered', 'entered by the clinician']);

/** Three fields for a share in per cent. They are empty until a clinician fills them in. */
function Fields({ factor: { id, name }, typed = {}, onChange }) {
  const base = useId();
  const problem = problemOf(typed);
  return (
    <fieldset aria-label={name} className="flex min-w-0 flex-wrap items-end gap-2">
      {FIELDS.map(([part, title]) => (
        <div key={part} className="w-24">
          <label htmlFor={`${base} ${part}`} className={label}>{title}, %</label>
          <input id={`${base} ${part}`} type="number" min={0} max={100} step="any" inputMode="decimal" autoComplete="off" value={typed[part] ?? ''} aria-invalid={problem !== null} aria-describedby={problem ? `${base} problem` : undefined}
            onChange={(event) => onChange(id, part, event.target.value)} className={`${field} font-mono aria-invalid:border-danger`} />
        </div>
      ))}
      {problem && <p id={`${base} problem`} className="basis-full text-xs text-danger">{problem}</p>}
    </fieldset>
  );
}

const Hint = ({ children }) => children && <p className="max-w-prose text-xs text-ink-soft">{children}</p>;

/** The inputs of a calculation: those to enter with what to look for, those from scans and studies, and those that do not count here. */
export default function Factors({ result, inputs, readOnly, onChange }) {
  const { asked, given, unused } = factorGroups(result);
  return (
    <div className="space-y-4 text-sm">
      {asked.length > 0 && (
        <section aria-label="Your inputs">
          <h4 className="font-semibold">Your inputs</h4>
          <Hint>{readOnly ? 'What was entered. You can try other numbers here; your account cannot store them.' : 'Nobody has measured or published these for this patient. A value without a range counts as exact.'}</Hint>
          <ul className="mt-1 divide-y divide-line">
            {asked.map((factor) => (
              <li key={factor.id} className="space-y-2 py-3">
                <p className="flex flex-wrap items-baseline justify-between gap-x-4"><span className="font-medium">{factor.name}</span>{result.missing.includes(factor.id) ? <span className="text-xs font-semibold text-warn">To be entered</span> : <ClassMark kind={factor.class} />}</p>
                <Hint>{factor.hint}</Hint>
                {!ENTERED.has(factor.basis) && <Hint>Basis: {factor.basis}.</Hint>}
                <Fields factor={factor} typed={inputs[factor.id]} onChange={onChange} />
              </li>
            ))}
          </ul>
        </section>
      )}
      {given.length > 0 && (
        <section aria-label="From the scans and from studies">
          <h4 className="font-semibold">From the scans and from studies</h4>
          <ul className="mt-1 divide-y divide-line">
            {given.map((factor) => (
              <li key={factor.id} className="space-y-1 py-2">
                <p className="flex flex-wrap items-baseline justify-between gap-x-4"><span className="font-medium">{factor.name}</span><ClassMark kind={factor.class} /></p>
                <p className="font-mono text-xs">{shareText(factor)}</p>
                <Hint>Basis: {factor.basis}.</Hint>
                {factor.class === 'published' && <details open={inputs[factor.id] ? true : undefined}><summary className="cursor-pointer text-xs focus-visible:outline-2 focus-visible:outline-mark">Use your own value instead</summary><div className="mt-2 space-y-2"><Hint>{factor.hint}</Hint><Fields factor={factor} typed={inputs[factor.id]} onChange={onChange} /></div></details>}
              </li>
            ))}
          </ul>
        </section>
      )}
      {unused.length > 0 && <details className="text-xs"><summary className="cursor-pointer focus-visible:outline-2 focus-visible:outline-mark">Not used here ({unused.length})</summary><ul className="mt-1 list-disc pl-5 text-ink-soft">{unused.map(({ id, name }) => <li key={id}>{name}</li>)}</ul></details>}
    </div>
  );
}
