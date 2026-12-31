import { LoaderCircle } from 'lucide-react';
import { limitText } from '../lib/facts';
import { analysisSections, changeTables, dateSections, nameText, referenceTexts, reportedFindings, termText, trendTexts } from '../lib/report';
import { outdatedText } from '../lib/hypotheses';
import Shares from '../hypotheses/Shares';
import ErrorNote from '../ui/ErrorNote';
import { icon } from '../ui/styles';
import Changes, { Lines } from './ChangesTable';
import MeasureTable from './MeasureTable';

function Fold({ title, children }) {
  return (
    <details className="mt-2 border-t border-line pt-2 text-sm">
      <summary className="cursor-pointer font-medium focus-visible:outline-2 focus-visible:outline-mark">{title}</summary>
      <div className="mt-1 space-y-2 pl-4">{children}</div>
    </details>
  );
}

function OverTime({ overTime }) {
  return (
    <>
      {dateSections(overTime).map(({ id, title, measures, notes }) => <div key={id}><h5 className="font-semibold">{title}</h5><Lines texts={notes} /><MeasureTable measures={measures} title={title} /></div>)}
      {changeTables(overTime).map((table) => <Changes key={table.id} table={table} />)}
      <Lines texts={trendTexts(overTime)} />
    </>
  );
}

function Report({ report }) {
  const { organs, notReviewed, kidneyAsymmetry, findings, referenceSets, glossary, limits, disclaimer, series, hypotheses = [] } = report;
  return (
    <>
      {organs.map(({ organ, seriesRef, measures, notes, overTime }) => <Fold key={`${organ} ${seriesRef}`} title={nameText(organ)}><MeasureTable measures={measures} /><Lines texts={notes} /><OverTime overTime={overTime} /></Fold>)}
      {kidneyAsymmetry.length > 0 && <Fold title="Left against right kidney"><MeasureTable measures={kidneyAsymmetry} /></Fold>}
      {analysisSections(report).map(({ title, measures, notes }) => <Fold key={title} title={title}><MeasureTable measures={measures} /><Lines texts={notes} /></Fold>)}
      {reportedFindings(findings).map(({ id, title, measures, notes, overTime }) => <Fold key={id} title={title}><Lines texts={notes} /><MeasureTable measures={measures} />{overTime && <OverTime overTime={overTime} />}</Fold>)}
      {hypotheses.map(({ key, finding, organ, outdated, result }) => <Fold key={key} title={['Explanations compared', finding, organ].filter(Boolean).join(', ')}><p>{result.name}. {result.statement}</p>{outdatedText(outdated) && <p className="text-warn">{outdatedText(outdated)}</p>}<Shares hypotheses={result.hypotheses} /></Fold>)}
      {referenceSets.length > 0 && <Fold title="What the organs were compared with"><Lines texts={referenceTexts(referenceSets)} /></Fold>}
      <Fold title="The scan">{series.map(({ ref, measures }) => <MeasureTable key={ref} measures={measures} title={ref} />)}</Fold>
      <Fold title="What the measures mean"><dl className="space-y-1 text-xs">{glossary.map(({ term, meaning }) => <div key={term}><dt className="inline font-semibold">{termText(term)}: </dt><dd className="inline">{meaning}</dd></div>)}</dl></Fold>
      {notReviewed.map(({ organ, reason }) => <p key={organ} className="mt-2 text-sm text-warn">{nameText(organ)} is not in the statistics: {reason}</p>)}
      <h4 className="mt-4 text-sm font-semibold">Limits</h4>
      <ul className="list-disc space-y-0.5 pl-5 text-xs text-ink-soft">{limits.map((limit) => <li key={limit}>{limitText(limit)}</li>)}</ul>
      <p className="mt-2 text-xs text-ink-soft">{disclaimer}</p>
    </>
  );
}

/** Every number the server measured about the study, folded by organ and finding. */
export default function Statistics({ report: { data, error, busy, retry } }) {
  return (
    <>
      {busy && <p role="status" className="flex items-center gap-2 text-sm"><LoaderCircle {...icon} className="h-4 w-4 animate-spin text-mark motion-reduce:animate-none" /> Preparing the statistics. This can take a minute.</p>}
      <ErrorNote error={error} onRetry={() => void retry()} />
      {data && <Report report={data} />}
    </>
  );
}
