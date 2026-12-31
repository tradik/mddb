import { seriesLabel } from '../lib/dicom-format';

/** Shown before a 3D model is built, when a person can be recognised in one of the series. */
export default function ImagingFaceNotice({ seriesList }) {
  const shown = seriesList.filter((series) => series.recognizable === 'yes');
  if (shown.length === 0) return null;
  return (
    <div className="rounded border border-warning-line bg-warning-soft p-2 text-sm text-warning-strong">
      <p>This series shows a head or face. A 3D model of it can identify the person.</p>
      <ul className="list-disc pl-5">
        {shown.map((series) => <li key={series.key}>{seriesLabel(series)}</li>)}
      </ul>
    </div>
  );
}
