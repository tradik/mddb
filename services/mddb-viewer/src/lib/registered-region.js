/**
 * The organ of several dates in one frame, registered by the server: it turns
 * and moves every date onto the newest one and says how well they fit. Points
 * in this app count from the middle of the organ of the newest date.
 */
import { fetchSurface } from '@panel/lib/fetch-surface';
import { parseGlb } from '@panel/lib/glb';
import mddbClient from '@panel/lib/mddb-client';
import { isFocusMask } from './focus-masks';
import { movedMesh } from './region-scene';
import { maskSurface } from './organ-surface';
import { whenFree } from './when-free';

const MM = 1000;
/** The most voxels along a side; a larger organ comes in larger steps. */
const MAX_SIDE = 160;
/** A dense focus is a few voxels wide, so its cubes are finer than the usual ones. */
const FOCUS_STEP_MM = 0.5;

/** What a server without the route answers; one with the module switched off names the feature. */
export const isAbsent = ({ status, body }) => (status === 404 || status === 405) && !body?.feature;

/** The way from the millimetres of a series to those of the reference: a turn and a move, backwards. */
export function backwards(m) {
  return (point) => {
    const from = [0, 1, 2].map((row) => point[row] - m[4 * row + 3]);
    return [0, 1, 2].map((column) => from[0] * m[column] + from[1] * m[4 + column] + from[2] * m[8 + column]);
  };
}

/** The way from the millimetres of the reference to those of the series. */
export const forwards = (m) => (point) => [0, 1, 2].map((row) => m[4 * row] * point[0] + m[4 * row + 1] * point[1] + m[4 * row + 2] * point[2] + m[4 * row + 3]);

/** Grey levels of the window `stored`, from values in HU. */
export function levelsOfValues(values, stored) {
  const low = stored.center - stored.width / 2;
  return Uint8Array.from(values, (value) => Math.max(0, Math.min(255, Math.round(((value - low) / stored.width) * 255))));
}

async function load({ collection, date, reference }, signal) {
  const by = reference === date ? undefined : reference.mask.key;
  const [region, file] = await Promise.all([
    whenFree(() => mddbClient.getDicomRegion({ collection, key: date.series.key, mask: date.mask.key, reference: by, size: MAX_SIDE, spacing: isFocusMask(date.mask) ? FOCUS_STEP_MM : undefined }, { signal }), signal),
    whenFree(() => fetchSurface(maskSurface(collection, date.series, date.mask, by), { signal }), signal),
  ]);
  const mesh = parseGlb(file);
  if (mesh.empty) throw new Error('The stored outline of this organ is empty.');
  return { region, mesh };
}

/** The grid of the reference around the middle of its organ, and what moves its millimetres there. */
function frameOf({ region: { dimensions, spacingMm, originMm }, mesh: { bounds: { min, max } } }) {
  const origin = originMm.map((mm, axis) => Math.round(mm - ((min[axis] + max[axis]) / 2) * MM));
  return { grid: { step: spacingMm, size: dimensions, origin }, move: origin.map((mm, axis) => mm - originMm[axis]) };
}

/**
 * Places the dates, the newest first: `{ grid, reference, middleMm, items }`,
 * where an item is `{ key, mesh, toCommon, locate, placement, values }` or
 * `{ key, error }`. `locate` leads from the common frame back to the series and
 * `middleMm` is where that frame starts on the reference. Null from a server
 * that does not register.
 */
export async function placeRegistered({ collection, dates }, signal) {
  const failed = [];
  let reference;
  let own;
  for (const date of dates) {
    try {
      own = await load({ collection, date, reference: date }, signal);
      reference = date;
      break;
    } catch (error) {
      if (isAbsent(error)) return null;
      failed.push({ key: date.key, error });
    }
  }
  if (!reference) return { items: failed };
  const { grid, move } = frameOf(own);
  const item = (key, { region, mesh }) => {
    const [toReference, toSeries] = [backwards(region.transform), forwards(region.transform)];
    return {
      key, values: region.values, mesh: movedMesh(mesh, move),
      toCommon: (point) => toReference(point).map((mm, axis) => mm + move[axis]),
      locate: (point) => ({ mm: toSeries(point.map((mm, axis) => mm - move[axis])) }),
      placement: { by: 'outline', registration: region.registration },
    };
  };
  const others = await Promise.all(dates.filter((date) => date !== reference && !failed.some(({ key }) => key === date.key)).map(async (date) => {
    try {
      return item(date.key, await load({ collection, date, reference }, signal));
    } catch (error) {
      return { key: date.key, error };
    }
  }));
  return { grid, reference: reference.key, middleMm: move.map((mm) => -mm), items: [...failed, item(reference.key, own), ...others] };
}
