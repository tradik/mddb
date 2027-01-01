import { useId, useState } from 'react';
import mddbClient from '../lib/mddb-client';
import { seriesLabel } from '../lib/dicom-format';
import { useAction } from '../lib/use-action';
import ImagingError from './ImagingError';
import ImagingMaskFacts from './ImagingMaskFacts';
import ImagingMaskLabels from './ImagingMaskLabels';
import { cardClass, hintClass, inputClass, labelClass, primaryButton } from './training-styles';

/** What was stored and what was not; the messages are the server's. */
function Imported({ masks, problems }) {
  return (
    <div className="mt-3 space-y-3">
      <p className="text-sm text-fg">Masks stored as candidates for review: {masks.length}</p>
      {masks.map((mask) => <ImagingMaskFacts key={mask.key} mask={mask} />)}
      {problems.length > 0 && (
        <ul aria-label="Not stored" className="list-disc rounded border border-warning-line bg-warning-soft py-2 pl-7 pr-2 text-sm text-warning-strong">
          {problems.map(({ value, label, message }) => <li key={value}>Value {value}, {label}: {message}</li>)}
        </ul>
      )}
    </div>
  );
}

/** Stores masks drawn with another program; `onImported(seriesKey, masks)` hears of them. */
export default function ImagingMaskImport({ collection, seriesList, onImported }) {
  const id = useId();
  const [key, setKey] = useState(seriesList.at(-1).key);
  const [rows, setRows] = useState([{ id: 0, value: '1', label: '' }]);
  const [file, setFile] = useState(null);
  const [result, setResult] = useState(null);
  const { busy, error, run } = useAction();
  const labels = Object.fromEntries(rows.map(({ value, label }) => [String(Number(value)), label.trim()]));
  const distinct = Object.keys(labels).length === rows.length;
  const complete = file && distinct && rows.every(({ label }) => label.trim());

  const submit = async (e) => {
    e.preventDefault();
    setResult(null);
    await run(async () => {
      const answer = await mddbClient.importDicomMask({ collection, key, labels, file });
      onImported(key, answer.masks);
      setResult(answer);
    });
  };

  return (
    <section className={cardClass} aria-labelledby={`${id}-title`}>
      <h3 id={`${id}-title`} className="text-lg font-semibold text-fg">Import a mask</h3>
      <p className="text-sm text-fg-muted">Masks of a series drawn with another program, in one file.</p>
      <form onSubmit={submit} className="mt-3 max-w-2xl space-y-3">
        <div>
          <label htmlFor={`${id}-series`} className={labelClass}>Series of the mask</label>
          <select id={`${id}-series`} value={key} onChange={(e) => setKey(e.target.value)} className={inputClass}>
            {seriesList.map((series) => <option key={series.key} value={series.key}>{seriesLabel(series)}</option>)}
          </select>
        </div>
        <ImagingMaskLabels rows={rows} onChange={setRows} />
        {!distinct && <output className="block text-sm text-warning-strong">Each value can have one label only.</output>}
        <div>
          <label htmlFor={`${id}-file`} className={labelClass}>Mask file</label>
          <input id={`${id}-file`} type="file" required onChange={(e) => setFile(e.target.files[0] ?? null)} aria-describedby={`${id}-file-hint`} className={inputClass} />
          <p id={`${id}-file-hint`} className={hintClass}>Raw data with one byte per voxel: slice after slice in the order shown here, each row by row. It may be compressed with gzip. A mask of the series with the same label is replaced.</p>
        </div>
        <button type="submit" disabled={busy || !complete} className={primaryButton}>{busy ? 'Importing…' : 'Import mask'}</button>
      </form>
      <ImagingError error={error} />
      {/* Not an <output>: that element cannot hold lists. */}
      <div aria-live="polite" aria-atomic="true">{result && <Imported masks={result.masks} problems={result.problems} />}</div>
    </section>
  );
}
