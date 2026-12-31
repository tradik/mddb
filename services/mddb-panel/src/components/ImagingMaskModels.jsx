import { useEffect, useId, useMemo, useRef, useState } from 'react';
import mddbClient from '../lib/mddb-client';
import { seriesLabel } from '../lib/dicom-format';
import { liveMasks } from '../lib/dicom-masks';
import ImagingModelView from './ImagingModelView';

/**
 * Surfaces of the masks with one label, one per date. `request` is
 * `{ label }`, a new object for each press of the button in the mask list,
 * which moves the focus here. `version` changes when any mask does; the
 * viewer then starts afresh instead of showing a model it has kept.
 */
export default function ImagingMaskModels({ collection, seriesList, request, version, canvasHeight }) {
  const { label } = request;
  const id = useId();
  const sectionRef = useRef(null);
  const [overlay, setOverlay] = useState(false);
  const models = useMemo(() => seriesList.flatMap((series) => liveMasks(series, label).map((mask) => ({
    date: series.studyDate,
    url: mddbClient.dicomSurfaceUrl({ collection, key: series.key, mask: mask.key }),
    label: `${label} · ${seriesLabel(series)}`,
  }))), [collection, seriesList, label]);

  useEffect(() => sectionRef.current.focus(), [request]);

  return (
    <section ref={sectionRef} tabIndex={-1} className="focus-visible:outline-2 focus-visible:outline-focus" aria-labelledby={`${id}-title`}>
      <h4 id={`${id}-title`} className="break-words text-base font-semibold text-fg">3D view of the mask "{label}"</h4>
      <p className="text-sm text-fg-muted">The masks with this label, one per date. Each is a candidate for review.</p>
      <label className="my-3 flex items-center gap-2 text-sm text-fg">
        <input type="checkbox" checked={overlay} onChange={(e) => setOverlay(e.target.checked)} /> Show several dates together
      </label>
      <ImagingModelView key={`${version} ${label}`} models={models} overlay={overlay} canvasHeight={canvasHeight} />
    </section>
  );
}
