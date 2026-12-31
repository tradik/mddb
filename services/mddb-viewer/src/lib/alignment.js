/**
 * Lays a second study over a first one. The studies are not registered: one
 * place of the first volume is taken for one place of the second, and from
 * there both run on in millimetres. A side is `{ volume, axes }` of the shared
 * viewer; a voxel may hold fractions.
 */
import { placed, pixelOf } from '@panel/lib/plane-geometry';
import { matchedVoxel } from '@panel/lib/series-sync';

const AXES = ['slice', 'row', 'column'];

/** The patient axes of a nudge, in the order of DICOM: to the left, to the back, to the head. */
export const NUDGES = [
  { id: 'left', label: 'To the left' },
  { id: 'back', label: 'To the back' },
  { id: 'head', label: 'To the head' },
];

export const NO_NUDGE = { left: 0, back: 0, head: 0 };

/** The start: the middle of the first volume lies on the place that `rule` gives in the second. */
export function startAnchor(rule, from, to) {
  const middle = placed({}, from.size);
  return { from: middle, to: matchedVoxel(rule, middle, from, to) };
}

/** For an axis of `to`: the axis of `from` along the same part of the body, and whether it runs the same way. */
function partner(axis, from, to) {
  if (!from.axes || !to.axes) return { source: axis, sign: 1 };
  const { patient, sign } = to.axes[axis];
  const source = AXES.find((candidate) => from.axes[candidate].patient === patient);
  return { source, sign: from.axes[source].sign * sign };
}

const mmOf = (volume, axis) => volume.spacing[axis] || 1;

/** How far a nudge moves along an axis of `volume`, in millimetres. */
function nudgeAlong(axis, { axes }, nudge) {
  if (!axes) return { column: nudge.left, row: nudge.back, slice: nudge.head }[axis];
  const { patient, sign } = axes[axis];
  return sign * nudge[NUDGES[patient].id];
}

/**
 * The way between both volumes: `toSecond(voxel)` and `toFirst(voxel)`.
 * `nudge` moves the second study over the first, in millimetres.
 */
export function alignVolumes(first, second, anchor, nudge) {
  const pairs = AXES.map((axis) => ({ axis, ...partner(axis, first, second) }));
  return {
    pairs,
    toSecond: (voxel) => Object.fromEntries(pairs.map(({ axis, source, sign }) => {
      const mm = sign * (voxel[source] - anchor.from[source]) * mmOf(first, source) - nudgeAlong(axis, second, nudge);
      return [axis, anchor.to[axis] + mm / mmOf(second, axis)];
    })),
    toFirst: (voxel) => Object.fromEntries(pairs.map(({ axis, source, sign }) => {
      const mm = (voxel[axis] - anchor.to[axis]) * mmOf(second, axis) + nudgeAlong(axis, second, nudge);
      return [source, anchor.from[source] + (sign * mm) / mmOf(first, source)];
    })),
  };
}

/** The axis of the second volume that runs across the same plane as `axis` of the first. */
export const acrossSecond = ({ pairs }, axis) => pairs.find(({ source }) => source === axis).axis;

/**
 * Where the displayed picture of the second volume lies in that of the first,
 * as shares of its sides: `{ left, top, width, height }`.
 */
export function overlayBox(alignment, geometry, overlay) {
  const corner = (x, y) => {
    const voxel = {
      slice: 0, row: 0, column: 0,
      [overlay.across.axis]: overlay.across.start + (x - 0.5) * overlay.across.step,
      [overlay.down.axis]: overlay.down.start + (y - 0.5) * overlay.down.step,
    };
    return pixelOf(alignment.toFirst(voxel), geometry);
  };
  const [start, end] = [corner(0, 0), corner(overlay.width, overlay.height)];
  return {
    left: start.x / geometry.width, top: start.y / geometry.height,
    width: (end.x - start.x) / geometry.width, height: (end.y - start.y) / geometry.height,
  };
}
