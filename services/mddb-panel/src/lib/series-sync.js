/**
 * Keeps two series at the same place. With one frame of reference and one
 * grid, slices are matched by their position in millimetres; otherwise only
 * by their share of the scanned range, which is a rough guide.
 *
 * A volume is `{ size, spacing, firstMm, lastMm }`: voxels and millimetres
 * per axis, and the positions of the first and last slice. `axes` tells how
 * it lies in the patient (patientAxes), null when that is not known.
 */
import { placed } from './plane-geometry';

const AXES = ['slice', 'row', 'column'];
/** Direction cosines and millimetres that differ by less are the same. */
const TOLERANCE = 0.01;

const known = (value) => value !== null && value !== undefined;
const isClose = (a, b) => Array.isArray(a) && Array.isArray(b) && a.length === b.length && a.every((part, i) => Math.abs(part - b[i]) < TOLERANCE);

/** The position of a slice in millimetres along the scan, or null when unknown. */
export function sliceMm({ size, firstMm, lastMm }, slice) {
  if (!known(firstMm) || !known(lastMm)) return null;
  return size.slice > 1 ? firstMm + (slice / (size.slice - 1)) * (lastMm - firstMm) : firstMm;
}

/** Whether two volumes cover a common part of the scanner's axis. */
function overlap(a, b) {
  const range = ({ firstMm, lastMm }) => [Math.min(firstMm, lastMm), Math.max(firstMm, lastMm)];
  const [[fromA, toA], [fromB, toB]] = [range(a), range(b)];
  return fromA <= toB && fromB <= toA;
}

/** Each way of matching positions, in words. */
export const SYNC_RULES = {
  millimetres: 'Matched by slice position in millimetres: the series share a frame of reference and a grid.',
  relative: 'Matched by share of the scanned range only. The series do not share a frame of reference and a grid, so the same place in the body can lie elsewhere.',
};

/** `millimetres` or `relative`: how positions of two series are matched. */
export function syncRule(seriesA, volumeA, seriesB, volumeB) {
  const sameFrame = Boolean(seriesA.frameOfReferenceUid) && seriesA.frameOfReferenceUid === seriesB.frameOfReferenceUid;
  const sameGrid = isClose(seriesA.orientation, seriesB.orientation) && isClose(seriesA.pixelSpacing, seriesB.pixelSpacing)
    && volumeA.size.row === volumeB.size.row && volumeA.size.column === volumeB.size.column;
  const measured = [volumeA, volumeB].every((volume) => known(volume.firstMm) && known(volume.lastMm) && volume.size.slice > 1);
  const even = seriesA.geometryIssues.length === 0 && seriesB.geometryIssues.length === 0;
  return sameFrame && sameGrid && measured && even && overlap(volumeA, volumeB) ? 'millimetres' : 'relative';
}

/**
 * The axis of volume `from` that runs along the same part of the body as
 * `axis` of volume `to`, and whether it runs the other way. Without knowing
 * how both lie, the same axis.
 */
function counterpart(axis, from, to) {
  if (!from.axes || !to.axes) return { source: axis, isOpposite: false };
  const { patient, sign } = to.axes[axis];
  const source = AXES.find((candidate) => from.axes[candidate].patient === patient);
  return { source, isOpposite: from.axes[source].sign !== sign };
}

/** The voxel of volume `to` at the place of `voxel` in volume `from`. */
export function matchedVoxel(rule, voxel, from, to) {
  if (rule === 'millimetres') {
    const share = (sliceMm(from, voxel.slice) - to.firstMm) / (to.lastMm - to.firstMm);
    return placed({ ...voxel, slice: Math.round(share * (to.size.slice - 1)) }, to.size);
  }
  const share = (axis) => {
    const { source, isOpposite } = counterpart(axis, from, to);
    const along = from.size[source] > 1 ? voxel[source] / (from.size[source] - 1) : 0.5;
    return isOpposite ? 1 - along : along;
  };
  return placed(Object.fromEntries(AXES.map((axis) => [axis, Math.round(share(axis) * (to.size[axis] - 1))])), to.size);
}
