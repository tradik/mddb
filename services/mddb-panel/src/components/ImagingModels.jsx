import { useId, useMemo, useState } from 'react';
import { rangeModels } from '../lib/surface-models';
import ImagingFaceNotice from './ImagingFaceNotice';
import ImagingModelView from './ImagingModelView';
import ImagingRangeFields from './ImagingRangeFields';
import { cardClass, primaryButton } from './training-styles';

/**
 * Surfaces around a range of values, one per date. The server builds a
 * surface for each request, so a range applies on the button, not while it
 * is typed. The viewer picks the dates, reports failed files and says that
 * the models are not aligned.
 */
export default function ImagingModels({ collection, seriesList }) {
  const id = useId();
  const [range, setRange] = useState({ min: '300', max: '3071' });
  const [built, setBuilt] = useState(null);
  const [overlay, setOverlay] = useState(false);

  const models = useMemo(() => built && rangeModels(collection, seriesList, built), [built, collection, seriesList]);

  const submit = (e) => {
    e.preventDefault();
    setBuilt(range);
  };

  return (
    <section className={cardClass} aria-labelledby={`${id}-title`}>
      <h3 id={`${id}-title`} className="text-lg font-semibold text-fg">3D view</h3>
      <p className="text-sm text-fg-muted">A surface around every voxel whose value lies in the range, both ends included.</p>
      <form onSubmit={submit} className="mt-3 space-y-3">
        <ImagingRangeFields range={range} onChange={setRange} />
        <label className="flex items-center gap-2 text-sm text-fg">
          <input type="checkbox" checked={overlay} onChange={(e) => setOverlay(e.target.checked)} /> Show several dates together
        </label>
        <ImagingFaceNotice seriesList={seriesList} />
        <button type="submit" className={primaryButton}>Build 3D view</button>
      </form>
      {built && (
        <div className="mt-4">
          <p className="mb-2 text-sm font-medium text-fg">Range shown: {built.min} to {built.max} HU</p>
          <ImagingModelView models={models} overlay={overlay} />
        </div>
      )}
    </section>
  );
}
