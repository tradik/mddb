import { useEffect, useId, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { LoaderCircle, Printer, UserRound, X } from 'lucide-react';
import { missingFacts, missingOf, studyRows } from '../lib/facts';
import { noteDocument } from '../lib/organ-note';
import { CHANGE_PRECISION, PRECISION, conclusionKey, openJobs, resultsOf, seriesOfResults } from '../lib/results';
import { ERROR_NOTE } from '../lib/measurement-error';
import { DECISION_SUPPORT, SUGGESTIONS } from '../lib/statements';
import { isSystemReview } from '../lib/system-reviews';
import { useReport } from '../lib/use-report';
import { hasSystemHistory } from '../lib/system-history';
import { useStoredTimes } from '../lib/use-stored-times';
import { studyOfSeries } from '../lib/worklist';
import DensityDates from '../time/DensityDates';
import RangesSwitch from '../ranges/RangesSwitch';
import { RangeStatement } from '../ranges/RangeTable';
import IconButton from '../ui/IconButton';
import NoteForm from '../ui/NoteForm';
import { button, icon } from '../ui/styles';
import AddEntry from '../history/AddEntry';
import LinkedEntries from '../history/LinkedEntries';
import { entriesAbout, entriesOfStudy } from '../lib/entries';
import Explanations from '../explain/Explanations';
import ExportReport from './ExportReport';
import ExportText from './ExportText';
import Findings from './Findings';
import PatientSection from './PatientSection';
import { DateTable, OrganTable } from './ResultTables';
import Statistics from './Statistics';
import { SystemResults, SystemsOverTime } from './SystemResults';

/** `isOnNewPage` and `isPrinted` hold for the printed sheet. */
function Section({ title, isShown = true, isOnNewPage, isPrinted = true, children }) {
  const id = useId();
  if (!isShown) return null;
  return <section aria-labelledby={id} className={`results-section mt-6 ${isOnNewPage ? 'print:mt-0 print:break-before-page print:border-0 print:pt-0' : ''} ${isPrinted ? '' : 'print:hidden'} border-t border-edge pt-4`}><h3 id={id} className="mb-2 text-lg font-semibold">{title}</h3>{children}</section>;
}

/** What a clinician concluded: about the study, which can be written here, and about single organs. */
function Conclusion({ station, study, results: { main, conclusion, conclusions } }) {
  const { readOnly, saveFinding, subjectId } = station;
  const save = (text) => saveFinding(main.key, noteDocument({ key: conclusionKey(main.key), seriesKey: main.key, date: study.studyDate, subjectId, studyInstanceUid: study.studyInstanceUid, text }));
  return (
    <div className="space-y-2 text-sm">
      {!readOnly && <NoteForm label="About the study" placeholder="Written by you and stored with this study" stored={conclusion} rows={3} onSave={save} className="print:hidden" />}
      <p className={`whitespace-pre-wrap ${readOnly ? '' : 'hidden print:block'}`}>{conclusion || 'None is written.'}</p>
      {conclusions.map(({ label, text }) => <p key={label} className="whitespace-pre-wrap"><strong className="font-semibold">{label}:</strong> {text}</p>)}
    </div>
  );
}

/**
 * The results of the open study on one page, to read, print or copy. Organs
 * that were not analysed yet are analysed first, where the server can.
 */
export default function ResultsSheet({ station, onClose, onReview, onPatient }) {
  const id = useId();
  const ref = useRef(null);
  const [hasEstimates, setEstimates] = useState(false);
  const { review, studies, seriesList, subjectId, main, canReview, canReport, collection, reference, systems, systemDates, isMeasurable, facts, entries, ranges } = station;
  const study = studyOfSeries(studies, main.series.key);
  const jobs = canReview ? openJobs(seriesOfResults(study, seriesList), review.results) : [];
  const isWaiting = Boolean(review.at);
  /** Until every organ is analysed nothing leaves the page. */
  const isIncomplete = isWaiting || jobs.length > 0;
  const { analyse } = review;
  useEffect(() => {
    const dialog = ref.current;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  useEffect(() => {
    if (reference.isReady && !isWaiting && jobs.length > 0) void analyse(jobs);
    // Again only when an analysis ended and left some of them out.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [reference.isReady, isWaiting, jobs.length]);

  const measured = systems.systems.map(({ id, label }) => ({ id, label, data: systems.dataOf(id, main.series), reviews: systems.reviewsOf(id, main.series) })).filter(({ data }) => data);
  const hasEarlier = systemDates.findIndex(({ key }) => key === main.series.key) > 0;
  /** Changes with every measurement, on any date: the report then has more to say. */
  const measuredDates = systemDates.flatMap((series) => systems.systems.filter(({ id }) => systems.dataOf(id, series)).map(({ id }) => `${id} ${series.key}`)).join(' ');
  const results = resultsOf({ subjectId, study, studies, seriesList, review, systems: measured });
  const { header, organs, findings, refused, otherAreas, overTime, notes, densityFacts, densityOverTime, isSized, hasErrors } = results;
  const request = { collection, study: study.key, referenceCollection: reference.name, references: ranges.option };
  // A study with nothing of its own still has the history of the dates before it.
  const report = useReport({ ...request, version: `${measuredDates} ${facts.version}`, isReady: canReport && reference.isReady && !isIncomplete && !systems.at && (hasEarlier || organs.length + measured.length > 0) });
  /** The server makes one report at a time, so the text waits for the page. */
  const isReported = Boolean(report.data) && !report.busy;
  const patient = report.data?.patient;
  const missing = report.data ? missingFacts(report.data.limits) : missingOf(facts.needed);
  const timeOf = useStoredTimes(collection, [...findings, ...refused].map(({ decisionKey }) => decisionKey).filter(Boolean));
  const open = ({ area, series, voxel }) => {
    onClose();
    if (isSystemReview(area ?? {})) systems.select(area);
    else if (area) review.select(area);
    else station.goTo(series.key, voxel, true);
  };
  const hasStones = [...findings, ...refused].some(({ area }) => area?.stoneFacts);
  const shared = { station, hasEstimates, timeOf, onOpen: open };
  /** Beside the findings stands what belongs to them; the rest is about the study or its organs. */
  const standing = [...findings, ...refused].flatMap(({ about }) => entriesAbout(entries.events, about)).map(({ key }) => key);
  const others = entriesOfStudy(entries.events, { study, labels: organs.map(({ label }) => label), standing });
  const failed = review.results.filter(({ series, error }) => error && studyOfSeries(studies, series.key) === study);

  return createPortal(
    <dialog ref={ref} aria-labelledby={id} onCancel={(event) => { event.preventDefault(); onClose(); }} className="results-sheet m-0 h-dvh max-h-none w-screen max-w-none overflow-y-auto bg-page p-0 text-ink">
      <div className="sticky top-0 z-10 flex flex-wrap items-center gap-2 border-b border-line bg-panel px-4 py-2 print:hidden">
        <button type="button" className={button} disabled={isIncomplete} onClick={() => window.print()}><Printer {...icon} /> Print or save as PDF</button>
        {isReported && <ExportReport key={facts.version} request={request} />}
        {!isIncomplete && !report.busy && <ExportText results={{ ...results, patient, missing, hasRanges: ranges.isShown, hasEstimates }} studyDate={study.studyDate} timeOf={timeOf} />}
        <Explanations station={station} study={study} undecided={isIncomplete ? null : results.undecided} onReview={onReview} />
        <RangesSwitch ranges={ranges} />
        <IconButton icon={X} label="Close the results" place="end" className="order-first" onClick={onClose} />
      </div>
      <article className="mx-auto max-w-4xl px-6 py-6">
        <h2 id={id} className="text-2xl font-semibold">Results</h2>
        <dl className="mt-3 grid grid-cols-[max-content_1fr] gap-x-6 gap-y-1 text-sm">{studyRows(header).map(([name, value]) => <div key={name} className="contents"><dt className="text-ink-soft">{name}</dt><dd className="font-medium">{value}</dd></div>)}</dl>
        <p className="mt-4 border-l-2 border-warn pl-3 text-sm">{SUGGESTIONS} {DECISION_SUPPORT}</p>
        {isWaiting && <p role="status" className="mt-4 flex items-center gap-2 text-sm"><LoaderCircle {...icon} className="h-4 w-4 animate-spin text-mark motion-reduce:animate-none" /> Analysing {review.at.label}: {review.at.place} of {review.at.total}. The findings are not complete yet.</p>}
        {!canReview && <p className="mt-4 text-sm text-warn">This server does not look for findings inside an organ. Only what is stored is shown.</p>}
        {failed.map(({ mask, error }) => <p key={mask.key} className="mt-2 text-sm text-warn">{mask.label} could not be analysed: {error.message}</p>)}

        <Section title="Patient"><PatientSection header={header} patient={patient} missing={missing} onPatient={facts.isOn && !station.readOnly ? onPatient : undefined} />{facts.isOn && <button type="button" className={`${button} mt-3 print:hidden`} onClick={onPatient}><UserRound {...icon} /> Facts about the patient</button>}</Section>
        <Section title="Organs">{organs.length > 0 ? <><OrganTable organs={organs} ranges={ranges} />{ranges.isShown && <RangeStatement lists={organs} />}</> : <p className="text-sm">No organ is extracted in this study.</p>}
          {hasErrors && <p className="mt-2 text-xs text-ink-soft">{ERROR_NOTE}</p>}
          {densityFacts.length > 0 && <div className="mt-4 space-y-1 text-sm"><h4 className="font-semibold">Liver density</h4>{densityFacts.map((fact) => <p key={fact}>{fact}</p>)}</div>}
        </Section>
        <Section title="Spine, aorta and body" isOnNewPage={measured.length > 0} isPrinted={measured.length > 0} isShown={isMeasurable && systems.systems.length > 0}><SystemResults station={station} measured={measured} /></Section>
        <Section title="Findings" isOnNewPage>
          {findings.length === 0 && jobs.length === 0 && <p className="text-sm">None is listed.</p>}
          {hasStones && <label className="flex items-center gap-2 text-sm print:hidden"><input type="checkbox" checked={hasEstimates} onChange={(event) => setEstimates(event.target.checked)} /> Include published estimates in print and in the text of this page</label>}
          <Findings findings={findings} {...shared} />
          {isSized && <p className="mt-2 text-xs text-ink-soft">{PRECISION}</p>}
          {otherAreas > 0 && <p className="mt-2 text-xs text-ink-soft">Areas of another density without a decision are listed under Review only: {otherAreas}.</p>}
          {refused.length > 0 && <details className="mt-3 text-sm"><summary className="cursor-pointer font-medium focus-visible:outline-2 focus-visible:outline-mark">Rejected by a clinician ({refused.length})</summary><Findings findings={refused} {...shared} /></details>}
        </Section>
        <Section title="Over time" isOnNewPage isShown={overTime.length + densityOverTime.length > 0 || (hasEarlier && measured.length > 0) || hasSystemHistory(report.data)}>{overTime.map((history) => <DateTable key={history.id} history={history} studyDate={study.studyDate} />)}{densityOverTime.map(({ density }) => <DensityDates key={density.series.key} density={density} studyDate={study.studyDate} className="mt-4 text-sm" />)}{overTime.some(({ isFocus }) => isFocus) && <p className="mt-3 text-xs text-ink-soft">{CHANGE_PRECISION}</p>}<SystemsOverTime station={station} measured={measured} report={report} studyDate={study.studyDate} /></Section>
        <Section title="Statistics" isShown={Boolean(report.busy || report.data || report.error)}><Statistics report={report} /></Section>
        <Section title="Notes and other results" isShown={entries.isOn}>{others.length === 0 && <p className="text-sm">None is entered for this study or its organs.</p>}<LinkedEntries collection={station.collection} entries={others} /><div className="mt-3"><AddEntry station={station} belongs={{ study: study.key }} /></div></Section>
        <Section title="Conclusion" isShown={Boolean(results.main)}><Conclusion station={station} study={study} results={results} /></Section>
        <Section title="Other stored notes" isShown={notes.length > 0}><ul className="space-y-2 text-sm">{notes.map(({ key, text, reviewStatus }) => <li key={key} className="whitespace-pre-wrap">{text} <span className="text-ink-soft">({reviewStatus})</span></li>)}</ul></Section>
      </article>
    </dialog>,
    document.body,
  );
}
