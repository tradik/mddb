import { evidenceTexts, sourcesOf } from '../lib/hypotheses';

const list = 'list-disc space-y-0.5 pl-5';

/** What the calculation starts from: the scans, the entered events, used or not, and the distance. */
export function Evidence({ evidence }) {
  const { dates, events, distance, notes } = evidenceTexts(evidence);
  return (
    <div className="space-y-2 text-sm">
      <ul aria-label="Scans" className={list}>{dates.map((text) => <li key={text}>{text}</li>)}</ul>
      {events.length === 0 && <p>No treatment is entered for this patient. Add it in the history of the patient.</p>}
      <ul aria-label="Events" className={list}>{events.map(({ key, text, isUsed }) => <li key={key} className={isUsed ? '' : 'text-ink-soft'}>{text}</li>)}</ul>
      <p>{distance}</p>
      {notes.map((note) => <p key={note} className="text-ink-soft">{note}</p>)}
    </div>
  );
}

/** The studies the published inputs come from. */
export function Sources({ result }) {
  const sources = sourcesOf(result);
  if (sources.length === 0) return <p className="text-sm">No published input is used.</p>;
  return (
    <ul className="space-y-3 text-sm">
      {sources.map(({ id, doi, text, rates, about }) => (
        <li key={id}><p>{text} <a href={`https://doi.org/${doi}`} target="_blank" rel="noreferrer" className="underline underline-offset-2 hover:text-mark focus-visible:outline-2 focus-visible:outline-mark">doi:{doi}</a></p><p className="font-mono text-xs">{rates}</p><p className="max-w-prose text-xs text-ink-soft">{about}</p></li>
      ))}
    </ul>
  );
}
