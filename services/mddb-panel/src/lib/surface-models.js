import mddbClient from './mddb-client';
import { seriesLabel } from './dicom-format';

/** The surfaces around the values of `range` (`{ min, max }`), one per series, for ModelViewer. */
export function rangeModels(collection, seriesList, { min, max }) {
  return seriesList.map((series) => ({
    date: series.studyDate,
    url: mddbClient.dicomSurfaceUrl({ collection, key: series.key, huMin: min, huMax: max }),
    label: seriesLabel(series),
  }));
}
