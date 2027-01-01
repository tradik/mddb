import { useId, useState } from 'react';
import mddbClient from '../lib/mddb-client';
import { useLatest } from '../lib/use-latest';
import { seriesLabel } from '../lib/dicom-format';
import { seriesWithLabels, sharedLabels } from '../lib/dicom-masks';
import ImagingComparePoint from './ImagingComparePoint';
import ImagingCompareScope from './ImagingCompareScope';
import ImagingError from './ImagingError';
import { cardClass, inputClass, labelClass, primaryButton } from './training-styles';

/** The most series the server compares at once. */
const MAX_SERIES = 64;

/** The newest series of the same modality and body part as `current`. */
function alike(seriesList, current) {
  return seriesList
    .filter((s) => s.modality === current.modality && s.bodyPart === current.bodyPart)
    .slice(-MAX_SERIES)
    .map((s) => s.key);
}

function Result({ result, labels }) {
  const { summary, points } = result;
  return (
    <div className="mt-4 space-y-4">
      <output className="block text-sm font-medium text-fg">{summary.statement}</output>
      <ul className="list-disc space-y-1 pl-5 text-sm text-fg-muted">
        {summary.caveats.map((caveat) => <li key={caveat}>{caveat}</li>)}
      </ul>
      {points.map((point) => <ImagingComparePoint key={point.seriesKey} point={point} label={labels.get(point.seriesKey) ?? point.seriesKey} />)}
    </div>
  );
}

/**
 * Compares chosen series, or their masks with one label, across their dates. The sentences of the answer are
 * shown as the server wrote them.
 */
export default function ImagingCompare({ collection, seriesList, current }) {
  const id = useId();
  const [selected, setSelected] = useState(() => alike(seriesList, current));
  const [baseline, setBaseline] = useState('');
  // null: whole series; otherwise the label picked, '' before any was.
  const [picked, setPicked] = useState(null);
  const [minChange, setMinChange] = useState('20');
  const { data, busy, error, run } = useLatest();
  const labels = new Map(seriesList.map((s) => [s.key, seriesLabel(s)]));
  const chosenSeries = seriesList.filter((s) => selected.includes(s.key));
  const chosen = chosenSeries.map((s) => s.key);
  const maskLabels = sharedLabels(chosenSeries);
  const label = picked === null || maskLabels.includes(picked) ? picked : maskLabels[0] ?? '';
  const withLabel = seriesWithLabels(chosenSeries, [label]);
  const missing = chosenSeries.filter((s) => !withLabel.includes(s)).map((s) => labels.get(s.key));
  const countFits = chosen.length >= 2 && chosen.length <= MAX_SERIES;

  const toggle = (key) => {
    setSelected(selected.includes(key) ? selected.filter((k) => k !== key) : [...selected, key]);
    if (baseline === key) setBaseline('');
  };
  const submit = (e) => {
    e.preventDefault();
    const request = { collection, series: chosen, label: label ?? undefined, baseline: baseline || undefined, minChangePercent: Number(minChange) };
    void run((signal) => mddbClient.compareDicom(request, { signal }));
  };

  return (
    <section className={cardClass} aria-labelledby={`${id}-title`}>
      <h3 id={`${id}-title`} className="text-lg font-semibold text-fg">Compare dates</h3>
      <form onSubmit={submit} className="mt-2 space-y-3">
        <fieldset>
          <legend className={labelClass}>Series to compare</legend>
          <div className="max-h-56 space-y-1 overflow-y-auto">
            {seriesList.map((s) => (
              <label key={s.key} className="flex items-center gap-2 text-sm text-fg">
                <input type="checkbox" checked={selected.includes(s.key)} onChange={() => toggle(s.key)} /> {labels.get(s.key)}
              </label>
            ))}
          </div>
        </fieldset>
        <ImagingCompareScope label={label} labels={maskLabels} missing={missing} onChange={(byLabel, name = '') => setPicked(byLabel ? name : null)} />
        <div className="grid max-w-2xl gap-3 sm:grid-cols-2">
          <div>
            <label htmlFor={`${id}-baseline`} className={labelClass}>Baseline</label>
            <select id={`${id}-baseline`} value={baseline} onChange={(e) => setBaseline(e.target.value)} className={inputClass}>
              <option value="">The first series that can be compared</option>
              {chosen.map((key) => <option key={key} value={key}>{labels.get(key)}</option>)}
            </select>
          </div>
          <div>
            <label htmlFor={`${id}-change`} className={labelClass}>Mark changes above, %</label>
            <input id={`${id}-change`} type="number" step="any" min="0.01" max="10000" required value={minChange}
              onChange={(e) => setMinChange(e.target.value)} aria-describedby={`${id}-change-hint`} className={inputClass} />
            <p id={`${id}-change-hint`} className="mt-1 text-xs text-fg-subtle">Used while fewer than four other dates can be compared.</p>
          </div>
        </div>
        {!countFits && <output className="block text-sm text-warning-strong">Choose 2 to {MAX_SERIES} series.</output>}
        <button type="submit" disabled={busy || !countFits || label === ''} className={primaryButton}>{busy ? 'Comparing…' : 'Compare'}</button>
      </form>
      <ImagingError error={error} />
      {data && <Result result={data} labels={labels} />}
    </section>
  );
}
