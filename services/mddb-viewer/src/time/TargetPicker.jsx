import { useId } from 'react';
import { findingTitle, organChoices } from '../lib/time-target';
import { WHOLE } from '../lib/time-dates';
import { field } from '../ui/styles';

const PLACE = 'place';
const FINDING = 'finding ';
/** The list of findings can be long; the first ones are the most important. */
const MOST_FINDINGS = 30;

/** What is shown on every date: an organ, a finding of the review, the whole scan or a place the person clicks. */
export default function TargetPicker({ station }) {
  const id = useId();
  const { overTime, review, seriesList } = station;
  const { label, target, isPicking } = overTime;
  const findings = review.areas.slice(0, MOST_FINDINGS);
  const isListed = target?.kind === 'finding' && findings.some((area) => area.id === target.id);
  let value = isListed ? FINDING + target.id : label;
  if (isPicking || target?.kind === PLACE) value = PLACE;
  const choose = (next) => {
    if (next === PLACE) overTime.change({ isPicking: true, isSeeking: false });
    else if (next.startsWith(FINDING)) review.select(findings.find((area) => FINDING + area.id === next));
    else overTime.open(next);
  };
  return (
    <>
      <label htmlFor={id} className="text-sm text-ink-soft">Show</label>
      <select id={id} value={value} onChange={(e) => choose(e.target.value)} className={`${field} min-h-8! w-auto! max-w-80 font-semibold`}>
        {findings.length > 0 && <optgroup label="Findings of the review">{findings.map((area) => <option key={area.id} value={FINDING + area.id}>{findingTitle(area)}</option>)}</optgroup>}
        <optgroup label="Organs">{organChoices(seriesList, label === WHOLE ? 'Liver' : label).map((name) => <option key={name}>{name}</option>)}</optgroup>
        <optgroup label="Elsewhere"><option value={PLACE}>A place I click</option><option>{WHOLE}</option></optgroup>
      </select>
    </>
  );
}
