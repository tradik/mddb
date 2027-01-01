import { useState } from 'react';
import { Check, X } from 'lucide-react';
import { useAction } from '@panel/lib/use-action';
import { decisionsFor, findingOf } from '../lib/areas';
import { studyOfSeries } from '../lib/worklist';
import ErrorNote from '../ui/ErrorNote';
import { button, field, icon } from '../ui/styles';

/** Yes and no, in the order of decisionsFor. */
const ICONS = [Check, X];

/** The clinician's decision about an area or another suggestion, stored with the series, or kept from an earlier visit. */
export default function Decision({ station, area, stored }) {
  const { readOnly, saveFinding, subjectId, studies } = station;
  const [note, setNote] = useState('');
  const { busy, error, run } = useAction();
  if (readOnly) return stored ? <p className="whitespace-pre-wrap text-ink-soft">{stored.text}</p> : <p className="text-ink-soft">Your account cannot store a decision here.</p>;
  const { studyInstanceUid } = studyOfSeries(studies, area.seriesKey);
  const decide = (verdict) => run(() => saveFinding(area.seriesKey, findingOf(area, { subjectId, studyInstanceUid }, verdict, note.trim())));
  return (
    <div className="space-y-2">
      {stored && <p className="whitespace-pre-wrap text-ink-soft">{stored.text}</p>}
      <input value={note} maxLength={1000} aria-label="Note" placeholder="Note (optional)" onChange={(e) => setNote(e.target.value)} className={field} />
      <fieldset aria-label="Your decision" className="flex min-w-0 flex-wrap gap-2">
        {decisionsFor(area).map(({ verdict, label }, i) => {
          const Icon = ICONS[i];
          return <button key={verdict} type="button" disabled={busy} aria-pressed={stored?.reviewStatus === verdict} className={button} onClick={() => void decide(verdict)}><Icon {...icon} /> {label}</button>;
        })}
      </fieldset>
      <ErrorNote error={error} />
    </div>
  );
}
