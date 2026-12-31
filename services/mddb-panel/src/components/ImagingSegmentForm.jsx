import { useId, useState } from 'react';
import mddbClient from '../lib/mddb-client';
import { segmentRequest, slicesAround } from '../lib/dicom-segment';
import { useLatest } from '../lib/use-latest';
import ImagingRangeFields from './ImagingRangeFields';
import ImagingSegmentOutcome from './ImagingSegmentOutcome';
import ImagingSegmentPoints from './ImagingSegmentPoints';
import { hintClass, inputClass, labelClass, primaryButton } from './training-styles';

const START = { label: '', byRange: false, tolerance: '30', range: { min: '-20', max: '100' }, openingRadius: '0', limit: null };

/**
 * Names a region, says which values belong to it and has the server grow it
 * from the points. `slice` is the one on screen; `onCreated(mask)` hears of a
 * stored mask.
 */
export default function ImagingSegmentForm({ collection, series, slice, points, onRemovePoint, onCreated }) {
  const id = useId();
  const [form, setForm] = useState(START);
  const { data, busy, error, run } = useLatest();
  const set = (patch) => setForm({ ...form, ...patch });
  const { label, byRange, tolerance, range, openingRadius, limit } = form;

  const submit = (e) => {
    e.preventDefault();
    void run(async (signal) => {
      const mask = await mddbClient.segmentDicom({ collection, key: series.key, ...segmentRequest(form, points) }, { signal });
      onCreated(mask);
      return mask;
    });
  };
  const number = (name, text, value, onChange, rest) => (
    <div>
      <label htmlFor={`${id}-${name}`} className={labelClass}>{text}</label>
      <input id={`${id}-${name}`} type="number" step="1" required value={value} onChange={(e) => onChange(e.target.value)} className={inputClass} {...rest} />
    </div>
  );
  const choice = (value, text) => (
    <label className="flex items-center gap-2">
      <input type="radio" name={`${id}-values`} checked={byRange === value} onChange={() => set({ byRange: value })} /> {text}
    </label>
  );

  return (
    <form onSubmit={submit} aria-label="Region from the points" className="space-y-3">
      <ImagingSegmentPoints points={points} onRemove={onRemovePoint} />
      <div className="max-w-sm">
        <label htmlFor={`${id}-label`} className={labelClass}>Label</label>
        <input id={`${id}-label`} required maxLength={64} value={label} onChange={(e) => set({ label: e.target.value })} aria-describedby={`${id}-label-hint`} className={inputClass} />
        <p id={`${id}-label-hint`} className={hintClass}>Your own name for the region. Use the same one on every date you want to compare. A mask of this series with the same label is replaced.</p>
      </div>
      <fieldset className="space-y-3">
        <legend className={labelClass}>Values that belong to the region</legend>
        <div className="flex flex-wrap gap-x-6 gap-y-2 text-sm text-fg">
          {choice(false, 'Close to the value at the points')}
          {choice(true, 'From a lowest to a highest value')}
        </div>
        {byRange
          ? <ImagingRangeFields range={range} onChange={(next) => set({ range: next })} />
          : <div className="max-w-44">{number('tolerance', 'Tolerance, ± HU', tolerance, (next) => set({ tolerance: next }), { min: 1, max: 32767 })}</div>}
      </fieldset>
      <div className="max-w-sm">
        <label htmlFor={`${id}-opening`} className={labelClass}>Opening radius, voxels</label>
        <select id={`${id}-opening`} value={openingRadius} onChange={(e) => set({ openingRadius: e.target.value })} aria-describedby={`${id}-opening-hint`} className={inputClass}>
          {['0', '1', '2', '3'].map((radius) => <option key={radius}>{radius}</option>)}
        </select>
        <p id={`${id}-opening-hint`} className={hintClass}>Cuts thin connections to neighbouring tissue; lowers the volume slightly.</p>
      </div>
      <label className="flex items-center gap-2 text-sm text-fg">
        <input type="checkbox" checked={limit !== null} onChange={(e) => set({ limit: e.target.checked ? slicesAround(slice, series.sliceCount) : null })} /> Only in some slices
      </label>
      {limit && (
        <div className="grid max-w-sm grid-cols-2 gap-3">
          {number('from', 'First slice', limit.from, (from) => set({ limit: { ...limit, from } }), { min: 1, max: series.sliceCount })}
          {number('to', 'Last slice', limit.to, (to) => set({ limit: { ...limit, to } }), { min: limit.from || 1, max: series.sliceCount })}
        </div>
      )}
      <button type="submit" disabled={busy || points.length === 0 || !label.trim()} className={primaryButton}>{busy ? 'Growing the region…' : 'Create mask'}</button>
      <ImagingSegmentOutcome mask={data} error={error} />
    </form>
  );
}
