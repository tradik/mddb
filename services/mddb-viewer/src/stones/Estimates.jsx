import { estimatesOf, needsAge } from '../lib/stone-facts';
import Citation from '../ui/Citation';

/** What published models counted in their study groups, one beside the other. The numbers have no colour of good or bad. `onEnter` opens the form for the facts of the patient. */
export default function Estimates({ facts, onEnter }) {
  return (
    <div className="space-y-3">
      <ul className="space-y-3 text-xs">
        {estimatesOf(facts).map(({ id, name, about, rate, score, reason, notes, inputs, group, citation, checkedAgainst }) => (
          <li key={id} className="break-inside-avoid space-y-1 border-l border-line pl-2">
            <p className="text-sm font-medium">{name}</p>
            <p>{about}</p>
            {rate ? <p>Success in the study group: <span className="font-mono text-sm">{rate}</span>. {score}.</p> : <p>{reason}</p>}
            {notes.map((note) => <p key={note}>{note}</p>)}
            <ul className="list-inside list-disc text-ink-soft">{inputs.map((input) => <li key={input}>{input}</li>)}</ul>
            <p className="text-ink-soft">{group}</p>
            <Citation citation={citation} checkedAgainst={checkedAgainst} />
          </li>
        ))}
      </ul>
      {onEnter && needsAge(facts) && <button type="button" onClick={onEnter} className="text-xs underline underline-offset-2 hover:text-mark focus-visible:outline-2 focus-visible:outline-mark print:hidden">Enter year of birth</button>}
      <p className="border-l-2 border-line pl-2 text-xs">{facts.statement}</p>
    </div>
  );
}
