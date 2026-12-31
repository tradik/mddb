import { dicomErrorLine } from '../lib/dicom-error';
import { formatValue } from '../lib/dicom-format';
import { sliceMm } from '../lib/series-sync';
import { useVoxelValue } from '../lib/use-voxel-value';

/** The value under the crosshair in words. */
function valueText({ value, unit, error }) {
  if (error) return `Value not read: ${dicomErrorLine(error)}`;
  if (value === undefined) return 'Value …';
  if (value === null) return 'Value: outside the scanned area';
  return `Value ${formatValue(value)} ${unit || '(not calibrated)'}`;
}

/**
 * Where the crosshair of one side is: the voxel, millimetres from the first
 * voxel of the volume and along the scan, and the stored value there.
 */
export default function ImagingPosition({ collection, side: { series, volume, voxel } }) {
  const value = useVoxelValue(collection, series.key, voxel);
  const { size, spacing } = volume;
  const mm = (axis) => (spacing[axis] ? formatValue(voxel[axis] * spacing[axis]) : '—');
  const along = sliceMm(volume, voxel.slice);
  const fact = 'flex gap-1';
  return (
    <dl aria-label={`Position, ${series.studyDate}`} className="flex flex-wrap gap-x-4 gap-y-0.5 text-xs tabular-nums text-fg">
      <div className={fact}><dt className="sr-only">Study</dt><dd className="font-semibold">{series.studyDate}</dd></div>
      <div className={fact}>
        <dt className="text-fg-subtle">Slice, row, column</dt>
        <dd>{voxel.slice + 1}/{size.slice}, {voxel.row + 1}/{size.row}, {voxel.column + 1}/{size.column}</dd>
      </div>
      <div className={fact}><dt className="text-fg-subtle">From the first voxel</dt><dd>{mm('slice')}, {mm('row')}, {mm('column')} mm</dd></div>
      {along !== null && <div className={fact}><dt className="text-fg-subtle">Slice position</dt><dd>{formatValue(along)} mm</dd></div>}
      <div className={fact}><dt className="sr-only">Value at the crosshair</dt><dd className="font-semibold">{valueText(value)}</dd></div>
    </dl>
  );
}
