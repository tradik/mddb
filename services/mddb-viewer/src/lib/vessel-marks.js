/**
 * What of the measured aorta lies in an image. Where the vessel runs along
 * the image, the outlines of the cross-sections are cut by it and give the two
 * walls; where it runs through the image, the nearest outline is drawn whole.
 */
import { PLANES } from '@panel/lib/plane-geometry';
import { voxelOf } from './series-place';

/** From this cosine on a vessel counts as running through the image. */
const THROUGH = 0.7;
/** Half the distance of two cross-sections, and a little more. */
const NEAR_MM = 3;

/** The voxels of an outline, or none for a series that lies at an angle. */
export function outlineVoxels({ centre, outline }, volume) {
  return volume.axes ? outline.map((mm) => voxelOf({ centre: centre.voxel, centreMm: centre.mm, volume }, mm)) : [];
}

/** The two places at which a closed line crosses an image, the outermost ones along `across`, or null. */
export function crossingsOf(line, axis, index, across) {
  const places = line.flatMap((a, at) => {
    const b = line[(at + 1) % line.length];
    if ((a[axis] - index) * (b[axis] - index) >= 0) return [];
    const share = (index - a[axis]) / (b[axis] - a[axis]);
    return [Object.fromEntries(Object.keys(a).map((name) => [name, a[name] + share * (b[name] - a[name])]))];
  }).sort((a, b) => a[across] - b[across]);
  return places.length > 1 ? [places[0], places.at(-1)] : null;
}

const between = (a, b) => Math.hypot(a.slice - b.slice, a.row - b.row, a.column - b.column);
/** Keeps each wall on its own side, also where the vessel turns. */
export const ordered = ([a, b], [c, d]) => (between(a, c) + between(b, d) <= between(a, d) + between(b, c) ? [c, d] : [d, c]);

/** `{ centreline, walls, outlines }`, each a list of `{ id, points, isClear }`; an unclear edge is drawn dashed. */
export function vesselMarks({ stations }, volume, plane, index) {
  const { axis } = PLANES[plane];
  const across = axis === 'column' ? 'row' : 'column';
  const away = ({ centre }) => Math.abs(centre.voxel[axis] - index) * volume.spacing[axis];
  const runsThrough = ({ direction }) => volume.axes !== null && Math.abs(direction[volume.axes[axis].patient]) >= THROUGH;
  const outlines = stations.filter((station, at) => runsThrough(station) && away(station) <= NEAR_MM && away(station) <= Math.min(...[at - 1, at + 1].map((next) => (stations[next] ? away(stations[next]) : Infinity))))
    .map((station) => ({ id: station.index, points: outlineVoxels(station, volume), isClear: station.boundaryClear }));

  const walls = [];
  const centreline = [];
  let last = null;
  for (const station of stations) {
    const pair = runsThrough(station) ? null : crossingsOf(outlineVoxels(station, volume), axis, index, across);
    const now = pair && { station, pair: last ? ordered(last.pair, pair) : pair };
    if (now && last) {
      const isClear = station.boundaryClear && last.station.boundaryClear;
      walls.push(...[0, 1].map((side) => ({ id: `${station.index} ${side}`, points: [last.pair[side], now.pair[side]], isClear })));
      centreline.push({ id: station.index, points: [last.station.centre.voxel, station.centre.voxel], isClear: true });
    }
    last = now;
  }
  return { centreline, walls, outlines };
}
