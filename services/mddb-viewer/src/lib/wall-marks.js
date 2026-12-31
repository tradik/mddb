/** Where the layer of muscle and fascia around the abdomen lies in an image, solid where it shows and dashed where it was drawn between its neighbours. */
import { PLANES } from '@panel/lib/plane-geometry';
import { heightAxis } from './places';
import { crossingsOf, ordered } from './vessel-marks';

/** How far the outline that is drawn may lie from the image. */
const NEAR_MM = 6;

/** The outline as runs of points that all show or all do not. */
function runsOf(points) {
  const runs = [];
  points.forEach((point, at) => {
    const next = points[(at + 1) % points.length];
    const isClear = point.seen + next.seen === 2;
    if (runs.at(-1)?.isClear === isClear) runs.at(-1).points.push(next);
    else runs.push({ id: at, isClear, points: [point, next] });
  });
  return runs;
}

/** The lines of an image, each `{ id, points, isClear }`. */
export function wallMarks({ contour }, volume, plane, index) {
  const axis = heightAxis(volume);
  if (!axis || contour.length === 0) return [];
  const rings = contour.map(({ points, seen }) => points.map((point, at) => ({ ...point, seen: seen[at] ? 1 : 0 })));
  const { axis: through } = PLANES[plane];
  if (through === axis) {
    const away = ([point]) => Math.abs(point[axis] - index) * volume.spacing[axis];
    const nearest = rings.reduce((best, ring) => (away(ring) < away(best) ? ring : best));
    return away(nearest) <= NEAR_MM ? runsOf(nearest) : [];
  }
  const across = Object.keys(volume.axes).find((name) => name !== axis && name !== through);
  const lines = [];
  let last = null;
  rings.forEach((ring, at) => {
    const pair = crossingsOf(ring, through, index, across);
    const now = pair && (last ? ordered(last, pair) : pair);
    if (now && last) lines.push(...now.map((point, side) => ({ id: `${at} ${side}`, points: [last[side], point], isClear: point.seen === 1 && last[side].seen === 1 })));
    last = now;
  });
  return lines;
}
