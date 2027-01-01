import { useId, useRef, useState } from 'react';
import mddbClient from '../lib/mddb-client';
import { DICOM_LANG } from '../lib/client/dicom-masks';
import { isSolid } from '../lib/dicom-format';
import { liveMasks, seriesWithLabels } from '../lib/dicom-masks';
import { useAction } from '../lib/use-action';
import { useLatest } from '../lib/use-latest';
import ConfirmDialog from './ConfirmDialog';
import ImagingError from './ImagingError';
import ImagingFaceNotice from './ImagingFaceNotice';
import ImagingMaskActions from './ImagingMaskActions';
import ImagingMaskFacts from './ImagingMaskFacts';
import ImagingMeasurement from './ImagingMeasurement';

/**
 * The masks of the series on screen. `outlined` is the key of the one drawn
 * on the images; `actions` is `{ remove(seriesKey, maskKey), build(label) }`.
 * `seriesList` is every series, because a 3D view shows a label on all dates.
 * With `readOnly` no mask can be deleted.
 */
export default function ImagingMasks({ collection, series, seriesList, outlined, onOutline, actions, readOnly }) {
  const id = useId();
  const titleRef = useRef(null);
  const [deleting, setDeleting] = useState(null);
  const removal = useAction();
  const measurement = useLatest();
  const { masks } = series;
  const solid = isSolid(series);
  // The numbers of a mask that was deleted or made again are not left behind.
  const measured = masks.includes(measurement.data?.mask) && measurement.data;
  const modelled = seriesWithLabels(seriesList.filter(isSolid), liveMasks(series).map((mask) => mask.label));

  const measure = (mask) => void measurement.run(async (signal) => {
    const result = await mddbClient.measureDicom({ collection, key: series.key, mask: mask.key }, { signal });
    return { mask, result };
  });
  const remove = async (mask) => {
    await removal.run(async () => {
      await mddbClient.deleteDocument({ collection, key: mask.key, lang: DICOM_LANG });
      actions.remove(series.key, mask.key);
      titleRef.current.focus(); // the button that opened the dialog goes with the mask
    });
    setDeleting(null);
  };

  return (
    <section aria-labelledby={`${id}-title`} className="mt-6">
      <h4 ref={titleRef} tabIndex={-1} id={`${id}-title`} className="text-base font-semibold text-fg">Masks of this series</h4>
      {masks.length === 0 && <p className="text-sm text-fg-subtle">No masks stored.</p>}
      {solid && <ImagingFaceNotice seriesList={modelled} />}
      <ul className="divide-y divide-line">
        {masks.map((mask) => (
          <li key={mask.key} className="py-3">
            <ImagingMaskFacts mask={mask} />
            <ImagingMaskActions mask={mask} solid={solid} outlined={mask.key === outlined}
              onOutline={() => onOutline(mask.key === outlined ? null : mask.key)}
              onMeasure={() => measure(mask)} onBuild={() => actions.build(mask.label)} onDelete={readOnly ? undefined : () => setDeleting(mask)} />
          </li>
        ))}
      </ul>
      <ImagingError error={removal.error} />
      <ImagingError error={measurement.error} />
      {/* Not an <output>: that element cannot hold tables. */}
      <div aria-live="polite" aria-atomic="true" className="text-sm text-fg">
        {measurement.busy && 'Measuring…'}
        {measured && (
          <>
            <p className="break-words font-medium">Values inside the mask "{measured.mask.label}"</p>
            <ImagingMeasurement result={measured.result} />
          </>
        )}
      </div>
      {deleting && (
        <ConfirmDialog title="Delete mask" busy={removal.busy} onCancel={() => setDeleting(null)} onConfirm={() => remove(deleting)}
          message={`The mask "${deleting.label}" of ${series.studyDate} is deleted. The series and its images stay.`} />
      )}
    </section>
  );
}
