/** The followed vessels in an image: the middle line where one runs along it, and a ring as wide as the vessel where it runs through. */
import { PLANES } from '@panel/lib/plane-geometry';
import { lookOf } from './vessels';

const CORNERS = 24;
/** From this share of the way through the image on a vessel counts as running through it. */
const THROUGH = 0.7;
const AXES = ['slice', 'row', 'column'];

/** The place at which the image cuts the vessel between two stations, one on each side of it. */
function cutOf(before, after, axis, index) {
  const [a, b] = [before.centre.voxel, after.centre.voxel];
  const share = (index - a[axis]) / (b[axis] - a[axis]);
  return { voxel: Object.fromEntries(AXES.map((name) => [name, a[name] + share * (b[name] - a[name])])), radiusMm: before.radiusMm + share * (after.radiusMm - before.radiusMm) };
}

/** A circle of voxels around a place, across an axis of the series. */
export function ringAt({ voxel, radiusMm }, axis, spacing) {
  const [across, down] = AXES.filter((name) => name !== axis);
  return Array.from({ length: CORNERS + 1 }, (_, i) => {
    const angle = (i / CORNERS) * 2 * Math.PI;
    return { ...voxel, [across]: voxel[across] + (Math.cos(angle) * radiusMm) / spacing[across], [down]: voxel[down] + (Math.sin(angle) * radiusMm) / spacing[down] };
  });
}

/** The lines of an image, each `{ id, points, isClear, color }`; dashed where the diameter could not be measured. */
export function vesselsMarks({ systems }, { spacing }, plane, index) {
  const { axis } = PLANES[plane];
  const away = ({ centre }) => (centre.voxel[axis] - index) * spacing[axis];
  return systems.flatMap(({ system, segments }) => segments.flatMap(({ id, name, stations }) => stations.slice(1).flatMap((after, at) => {
    const before = stations[at];
    const isClear = ![before, after].some(({ disturbed, belowResolution }) => disturbed || belowResolution);
    const line = { id: `${system} ${id} ${at}`, color: lookOf(system, name).color, isClear };
    const long = Math.hypot(...AXES.map((part) => (after.centre.voxel[part] - before.centre.voxel[part]) * spacing[part]));
    const isThrough = Math.abs(away(after) - away(before)) >= THROUGH * long;
    if (isThrough) return (away(before) <= 0) !== (away(after) <= 0) ? [{ ...line, points: ringAt(cutOf(before, after, axis, index), axis, spacing) }] : [];
    return Math.abs(away(before)) <= before.radiusMm && Math.abs(away(after)) <= after.radiusMm ? [{ ...line, points: [before.centre.voxel, after.centre.voxel] }] : [];
  })));
}
