import { WEIGHT, derivedRows, factGroups, factName, factText, sourceText } from '../lib/facts';
import { whenText } from '../lib/patient-history';
import { DatedFact, SingleFacts } from '../facts/FactForms';
import WeightChart from '../facts/WeightChart';
import ErrorNote from '../ui/ErrorNote';
import Table from '../ui/Table';

const PLACES = ['patient', 'organs', 'aorta', 'body'];

/** What is known, one list for facts and one for operations and conditions. */
function Known({ title, facts }) {
  if (facts.length === 0) return null;
  return (
    <div>
      <h4 className="mb-1 text-sm font-semibold">{title}</h4>
      <dl className="grid grid-cols-[max-content_1fr] gap-x-4 gap-y-1">{facts.map(({ kind, used }) => <div key={kind.fact} className="contents"><dt className="text-ink-soft">{factName(kind.fact)}</dt><dd>{factText(used, kind.unit)}, {sourceText(used.source)}</dd></div>)}</dl>
    </div>
  );
}

/** The values calculated for every study from the facts of that time. */
function Calculated({ history }) {
  const rows = (history?.patient?.studies ?? []).flatMap((study) => PLACES.flatMap((place) => derivedRows(study, place)).map(({ id, name, value, from }) => (
    { id: `${study.studyRef} ${id}`, cells: [name, whenText(history.entries.find(({ ref }) => ref === study.studyRef)), value, from] })));
  return rows.length > 0 && <div className="overflow-x-auto"><Table caption="Calculated for the studies" heads={['Value', 'Study', 'Result', 'From']} rows={rows} /></div>;
}

/** The facts about a patient with where each comes from, and the forms to enter them for an account that may write. */
export default function AboutPatient({ facts: { facts, kinds, error, load, isLoading, version, save, remove }, history, readOnly }) {
  const { single, dated } = factGroups({ kinds, facts });
  const known = single.map(({ kind, entered, stated }) => ({ kind, used: entered ?? stated })).filter(({ used }) => used);
  const isBackground = ({ kind: { hasYear } }) => hasYear;
  return (
    <div className="space-y-4 text-sm">
      <p className="text-xs text-ink-soft">These facts are used to calculate values such as the body mass index and to read what a scan shows. What a clinician enters goes before what a study states.</p>
      <ErrorNote error={error} onRetry={() => void load()} />
      {isLoading && <p role="status">Loading…</p>}
      <Known title="Facts" facts={known.filter((item) => !isBackground(item))} />
      <Known title="Operations and conditions" facts={known.filter(isBackground)} />
      {known.length === 0 && !isLoading && <p>Nothing is entered.</p>}
      {readOnly && <p className="print:hidden">Your account can read these facts but not enter them.</p>}
      {!readOnly && single.length > 0 && <details className="print:hidden"><summary className="cursor-pointer font-medium focus-visible:outline-2 focus-visible:outline-mark">Enter or change facts</summary><div className="mt-3"><SingleFacts key={version} groups={single} onSave={save} onRemove={remove} /></div></details>}
      {dated.map((group) => <div key={group.kind.fact} className="space-y-2 border-t border-line pt-3"><DatedFact group={group} readOnly={readOnly} onSave={save} onRemove={remove} />{group.kind.fact === WEIGHT && <WeightChart facts={facts} />}</div>)}
      <Calculated history={history} />
    </div>
  );
}
