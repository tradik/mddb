import { useId, useState } from 'react';
import mddbClient from '../lib/mddb-client';
import { useLatest } from '../lib/use-latest';
import { seriesLabel } from '../lib/dicom-format';
import ImagingError from './ImagingError';
import ImagingMeasurement from './ImagingMeasurement';
import { cardClass, inputClass, labelClass, primaryButton } from './training-styles';

/** Statistics of a series, or of a range of its slices. */
export default function ImagingMeasure({ collection, series }) {
  const id = useId();
  const [from, setFrom] = useState('1');
  const [to, setTo] = useState(String(series.sliceCount));
  const { data, busy, error, run } = useLatest();

  const submit = (e) => {
    e.preventDefault();
    const slices = { start: Number(from) - 1, end: Number(to) };
    void run((signal) => mddbClient.measureDicom({ collection, key: series.key, slices }, { signal }));
  };

  return (
    <section className={cardClass} aria-labelledby={`${id}-title`}>
      <h3 id={`${id}-title`} className="text-lg font-semibold text-fg">Measure this series</h3>
      <p className="text-sm text-fg-muted">{seriesLabel(series)}</p>
      <form onSubmit={submit} className="mt-3 flex flex-wrap items-end gap-3">
        <div className="w-28">
          <label htmlFor={`${id}-from`} className={labelClass}>From slice</label>
          <input id={`${id}-from`} type="number" min="1" max={series.sliceCount} required value={from} onChange={(e) => setFrom(e.target.value)} className={inputClass} />
        </div>
        <div className="w-28">
          <label htmlFor={`${id}-to`} className={labelClass}>To slice</label>
          <input id={`${id}-to`} type="number" min={from || 1} max={series.sliceCount} required value={to} onChange={(e) => setTo(e.target.value)} className={inputClass} />
        </div>
        <button type="submit" disabled={busy} className={primaryButton}>{busy ? 'Measuring…' : 'Measure'}</button>
      </form>
      <ImagingError error={error} />
      {/* Not an <output>: that element cannot hold tables. */}
      <div aria-live="polite" aria-atomic="true">{data && <ImagingMeasurement result={data} />}</div>
    </section>
  );
}
