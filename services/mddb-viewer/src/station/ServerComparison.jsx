import { useEffect } from 'react';
import { OUTCOME_LABELS, STATUS_LABELS, basisText, measureName } from '@panel/lib/dicom-compare';
import { formatPercent, formatValue } from '@panel/lib/dicom-format';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';
import { WITHIN, differenceWithError, withError } from '../lib/measurement-error';
import { isDoubtful, registrationText } from '../lib/registration';
import ErrorNote from '../ui/ErrorNote';

function Measure({ measure }) {
  const { previous, fromBaseline } = measure;
  const change = fromBaseline ?? previous;
  return (
    <li className="border-t border-line py-1">
      <span className="flex justify-between gap-2"><span>{measureName(measure)}</span><span className="font-mono">{withError(formatValue(measure.value), '', measure.uncertainty)}</span></span>
      {change && <span className="block font-mono text-ink-soft">{differenceWithError(change.difference, '', change.uncertainty)} ({formatPercent(change.percent)}) from {change.studyDate}{change.beyondMeasurementError === false && `, ${WITHIN}`}; rule: {basisText(measure)}</span>}
      {measure.reviewCandidate && <strong className="block font-semibold text-warn">Candidate for review. {measure.statement}</strong>}
    </li>
  );
}

const mlOf = (value) => `${formatValue(Math.round(value * 10) / 10)} ml`;
const mmOf = (value) => `${formatValue(Math.round(value * 10) / 10)} mm`;

/** Where the outline moved outwards and inwards since the first date, once both were laid onto each other. */
function Outline({ outline: { grown, shrunk }, registration }) {
  return (
    <div className="border-t border-line py-1">
      <p>Outline against the first date: {mlOf(grown.volumeMl)} outside it, up to {mmOf(grown.maxMm)} away; {mlOf(shrunk.volumeMl)} of it no longer covered, up to {mmOf(shrunk.maxMm)} deep.</p>
      <p className={isDoubtful(registration) ? 'text-warn' : 'text-ink-soft'}>Position of this date: {registrationText(registration)}.</p>
    </div>
  );
}

function Point({ point }) {
  const { studyDate, baseline, status, statement, comparability, measures, outline, registration } = point;
  // A share of 0 of the voxels says nothing about a range the organ does not reach.
  const shown = measures.filter(({ value, previous }) => value !== 0 || previous);
  return (
    <section className="space-y-1">
      <h5 className="font-semibold"><span className="font-mono">{studyDate}</span>. {baseline ? 'Baseline' : STATUS_LABELS[status]}</h5>
      <p className="text-ink-soft">{statement}</p>
      {comparability.length > 0 && <ul className="list-disc space-y-0.5 pl-4 text-ink-soft">{comparability.map((check) => <li key={check.code}>{OUTCOME_LABELS[check.outcome]}: {check.statement}</li>)}</ul>}
      {outline && <Outline outline={outline} registration={registration} />}
      <ul>{shown.map((measure) => <Measure key={measure.measure} measure={measure} />)}</ul>
    </section>
  );
}

/** What the server says about an organ on its dates: which can be compared, every value, and its own cautions. */
export default function ServerComparison({ collection, history: { label, points }, threshold }) {
  const { data, busy, error, run } = useLatest();
  const keys = points.map(({ series }) => series.key).join('\n');
  useEffect(() => {
    void run((signal) => mddbClient.compareDicom({ collection, series: keys.split('\n'), label, minChangePercent: threshold }, { signal }));
  }, [run, collection, keys, label, threshold]);
  return (
    <div className="space-y-3 border-l-2 border-line pl-3 text-xs" aria-live="polite" aria-atomic="true">
      {busy && !data && <p className="text-ink-soft">Comparing the dates…</p>}
      <ErrorNote error={error} />
      {data && (
        <>
          <p className="font-medium">{data.summary.statement}</p>
          {data.points.map((point) => <Point key={point.seriesKey} point={point} />)}
          <ul className="list-disc space-y-0.5 pl-4 text-ink-soft">{data.summary.caveats.map((caveat) => <li key={caveat}>{caveat}</li>)}</ul>
        </>
      )}
    </div>
  );
}
