import { useState } from 'react';
import { isSolid } from '../lib/dicom-format';
import { seriesWithLabels } from '../lib/dicom-masks';
import { rangeModels } from '../lib/surface-models';
import ImagingFaceNotice from './ImagingFaceNotice';
import ImagingMaskModels from './ImagingMaskModels';
import ImagingModelView from './ImagingModelView';
import ImagingRangeFields from './ImagingRangeFields';
import { primaryButton, secondaryButton } from './training-styles';
import { paneButton, paneClass, paneHeader } from './viewer-styles';

/** The drawing takes most of the pane; the controls below it scroll. */
const HEIGHT = 'h-[max(10rem,62cqh)]';

/** A surface around a range of values of the open series, built on request. */
function RangeSurface({ collection, series }) {
  const [range, setRange] = useState({ min: '300', max: '3071' });
  const [models, setModels] = useState(null);
  const build = (e) => {
    e.preventDefault();
    setModels(rangeModels(collection, [series], range));
  };
  if (models) {
    return (
      <>
        <p className="flex flex-wrap items-center gap-3 text-sm text-fg">
          Range shown: {range.min} to {range.max} HU
          <button type="button" className={secondaryButton} onClick={() => setModels(null)}>Change range</button>
        </p>
        <ImagingModelView models={models} canvasHeight={HEIGHT} />
      </>
    );
  }
  return (
    <form onSubmit={build} aria-label="Range of the surface" className="space-y-3">
      <p className="text-sm text-fg-muted">Draws a surface around every voxel whose value lies in the range.</p>
      <ImagingRangeFields range={range} onChange={setRange} />
      <ImagingFaceNotice seriesList={[series]} />
      <button type="submit" className={primaryButton}>Build 3D view</button>
    </form>
  );
}

/**
 * The 3D pane of the viewer: a surface of the open series, or of the masks
 * with the label in `maskRequest` on all dates.
 */
export default function ImagingSurfacePane({ collection, series, seriesList, version, maskRequest, onCloseMask, isAlone, onToggleOnly }) {
  const solid = seriesList.filter(isSolid);
  const showsMask = maskRequest && seriesWithLabels(solid, [maskRequest.label]).length > 0;
  return (
    <section aria-label="3D surface" className={paneClass}>
      <div className={`${paneHeader} justify-between`}>
        <h3 className="font-semibold">3D surface</h3>
        <button type="button" aria-pressed={isAlone} onClick={onToggleOnly} className={paneButton}>{isAlone ? 'Show all panes' : 'Show only 3D'}</button>
      </div>
      <div className="min-h-0 flex-1 space-y-3 overflow-y-auto p-2 [container-type:size]">
        {showsMask ? (
          <>
            <button type="button" className={secondaryButton} onClick={onCloseMask}>Back to a range of values</button>
            <ImagingMaskModels collection={collection} seriesList={solid} request={maskRequest} version={version} canvasHeight={HEIGHT} />
          </>
        ) : <RangeSurface key={series.key} collection={collection} series={series} />}
      </div>
    </section>
  );
}
