import { useMemo, useState } from 'react';
import { isSolid, isUsable, mainSeries } from '../lib/dicom-format';
import { useSeriesMasks } from '../lib/use-series-masks';
import ImagingCompare from './ImagingCompare';
import ImagingFindings from './ImagingFindings';
import ImagingMaskImport from './ImagingMaskImport';
import ImagingModels from './ImagingModels';
import ImagingReadOnlyNotice from './ImagingReadOnlyNotice';
import ImagingTimeline from './ImagingTimeline';
import ImagingViewer from './ImagingViewer';
import { cardClass } from './training-styles';

/**
 * Everything about one loaded subject. The timeline and the findings open the
 * viewer; the page keeps what is made there, so it is still listed when the
 * viewer is opened again. `timeline.readOnly` says that the account may not
 * change the collection; the controls that would are then left out.
 */
export default function ImagingWorkspace({ timeline }) {
  const { collection, studies, subjectId, readOnly } = timeline;
  const { series, version, masks, descriptions } = useSeriesMasks(studies);
  const usable = useMemo(() => series.filter(isUsable), [series]);
  const solid = useMemo(() => usable.filter(isSolid), [usable]);
  const [start, setStart] = useState(null);

  if (studies.length === 0) {
    return <output className={`block ${cardClass} text-sm text-fg`}>No studies match this subject and these filters.</output>;
  }
  const show = ({ key }, index) => setStart({ key, index });
  return (
    <>
      <ImagingTimeline timeline={timeline} onShow={show} />
      <ImagingFindings seriesList={series} onShow={show} />
      {readOnly && <ImagingReadOnlyNotice>masks and descriptions cannot be made, imported or deleted here</ImagingReadOnlyNotice>}
      {usable.length > 0 && !readOnly && <ImagingMaskImport collection={collection} seriesList={usable} onImported={masks.add} />}
      {usable.length > 1 && <ImagingCompare collection={collection} seriesList={usable} current={mainSeries(usable)} />}
      {solid.length > 0 && <ImagingModels collection={collection} seriesList={solid} />}
      {start && (
        <ImagingViewer workspace={{ collection, studies, seriesList: series, version, masks, descriptions, readOnly }} subjectId={subjectId} start={start} onClose={() => setStart(null)} />
      )}
    </>
  );
}
