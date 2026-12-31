import { factName } from '../lib/facts';
import { agreementText, factsToEnter, idOf, measurementName, measurementValue, studiesOf } from '../lib/reference-ranges';
import Citation from '../ui/Citation';
import RangeBar from './RangeBar';

const summary = 'cursor-pointer text-ink-soft focus-visible:outline-2 focus-visible:outline-mark';

function Source({ study: { citation, checkedAgainst, population, definition } }) {
  return (
    <details className="print:hidden">
      <summary className={summary}>The study</summary>
      <div className="mt-1 space-y-1"><p className="text-ink-soft">{population}</p><p className="text-ink-soft">{definition}</p><Citation citation={citation} checkedAgainst={checkedAgainst} /></div>
    </details>
  );
}

/** One measurement beside every study of it: a bar and its words for each that applies, and the reasons of those that do not. Studies are never merged. */
export function Assessment({ assessment, onEnter }) {
  const { applied, others } = studiesOf(assessment);
  const missing = onEnter ? factsToEnter(assessment) : [];
  const agreement = agreementText(assessment);
  return (
    <section aria-label={`Published values: ${measurementName(assessment.measurement)}`} className="space-y-2 text-xs">
      <h4 className="font-medium">{measurementName(assessment.measurement)}: <span className="font-mono">{measurementValue(assessment.measurement)}</span></h4>
      {assessment.warning && <p className="text-warn">{assessment.warning}</p>}
      {applied.map((study) => (
        <div key={study.id} className="break-inside-avoid space-y-1 border-l border-line pl-2">
          <p><span className="font-medium">{study.name}</span>. {study.group}.</p>
          {study.bar && <RangeBar bar={study.bar} label={study.lines[0]} />}
          {study.lines.map((line) => <p key={line}>{line}</p>)}
          <Source study={study} />
        </div>
      ))}
      {agreement && <p className="font-medium">{agreement}</p>}
      {others.map((study) => <div key={study.id} className="border-l border-line pl-2"><p><span className="font-medium">{study.name}</span>: {study.reason}</p><Source study={study} /></div>)}
      {missing.length > 0 && <p className="flex flex-wrap gap-x-3 print:hidden">{missing.map((fact) => <button key={fact} type="button" onClick={onEnter} className="underline underline-offset-2 hover:text-mark focus-visible:outline-2 focus-visible:outline-mark">Enter {factName(fact).toLowerCase()}</button>)}</p>}
    </section>
  );
}

/** The measurements of an answer beside published values, folded; the statement of the server stays in view. */
export default function ReferenceRanges({ references = [], ranges, title = 'Against published values' }) {
  if (!ranges.isShown || references.length === 0) return null;
  return (
    <div className="mt-2 space-y-1 text-xs">
      <details>
        <summary className={`${summary} font-medium text-ink!`}>{title} ({references.length})</summary>
        <div className="mt-2 space-y-4">{references.map((assessment) => <Assessment key={idOf(assessment)} assessment={assessment} onEnter={ranges.onEnter} />)}</div>
      </details>
      <p className="text-ink-soft">{references[0].statement}</p>
    </div>
  );
}
