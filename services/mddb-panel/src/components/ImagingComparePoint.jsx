import { useId } from 'react';
import { OUTCOME_LABELS, STATUS_LABELS, basisText, measureName } from '../lib/dicom-compare';
import { formatDifference, formatPercent, formatValue } from '../lib/dicom-format';

function Change({ change }) {
  if (!change) return <>—</>;
  return (
    <>
      <span className="block whitespace-nowrap">{formatDifference(change.difference)} ({formatPercent(change.percent)})</span>
      <span className="block whitespace-nowrap text-xs text-fg-subtle">from {change.studyDate}</span>
    </>
  );
}

const cell = 'px-2 py-2 align-top';

/** Puts a wide table into the tab order, so that the arrow keys can scroll it. */
const takeFocus = (element) => {
  if (element) element.tabIndex = 0;
};

function MeasureRow({ measure }) {
  return (
    <tr>
      <th scope="row" className={`${cell} text-left font-normal`}>{measureName(measure)}</th>
      <td className={`${cell} tabular-nums`}>{formatValue(measure.value)}</td>
      <td className={`${cell} tabular-nums`}><Change change={measure.previous} /></td>
      <td className={`${cell} tabular-nums`}><Change change={measure.fromBaseline} /></td>
      <td className={cell}>{basisText(measure)}</td>
      <td className={cell}>
        {measure.reviewCandidate ? <strong className="inline-block rounded bg-warning-soft px-1.5 py-0.5 text-warning-strong">Candidate for review</strong> : 'No'}
        {measure.suppressedBy?.length > 0 && <span className="block text-xs text-fg-subtle">withheld by: {measure.suppressedBy.join(', ')}</span>}
      </td>
      <td className={`${cell} min-w-64`}>{measure.statement}</td>
    </tr>
  );
}

/** One date of a comparison: what kept it from comparing, and its values. */
export default function ImagingComparePoint({ point, label }) {
  const id = useId();
  const { baseline, status, statement, comparability, measures } = point;
  return (
    <section aria-labelledby={id} className="border-l-2 border-accent pl-4">
      <h4 id={id} className="text-base font-semibold text-fg">{label}</h4>
      <p className="text-sm text-fg-muted">{baseline ? 'Baseline' : STATUS_LABELS[status]}. {statement}</p>
      {comparability.length > 0 && (
        <ul className="mt-1 list-disc pl-5 text-sm text-fg-muted" aria-label="Checks against the baseline that did not pass">
          {comparability.map((check) => <li key={check.code}>{OUTCOME_LABELS[check.outcome]}: {check.statement}</li>)}
        </ul>
      )}
      {measures.length > 0 && (
        <section ref={takeFocus} aria-labelledby={id} className="mt-2 overflow-x-auto">
          <table className="w-full text-left text-sm text-fg">
            <thead className="text-xs text-fg-subtle">
              <tr>
                {['Measure', 'Value', 'Against the previous date', 'Against the baseline', 'Rule', 'For review', 'Statement'].map((name) => (
                  <th key={name} scope="col" className="px-2 py-1.5">{name}</th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {measures.map((measure) => <MeasureRow key={measure.measure} measure={measure} />)}
            </tbody>
          </table>
        </section>
      )}
    </section>
  );
}
