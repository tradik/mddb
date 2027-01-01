/**
 * Extracts a structure from the points a person clicked. The values around
 * the points are measured first, and the region takes those within a few
 * standard deviations of their mean: that follows the noise of the scan. When
 * the server refuses a region, or it is far too large for the organ, a few
 * other settings are tried.
 */
import mddbClient from '@panel/lib/mddb-client';
import { isOversized } from './organs';

/** Half the side of the cube that is measured around a point, in millimetres. A smaller one is tried close to an edge. */
const PROBES_MM = [5, 3, 2];
/** Standard deviations around the mean and the opening radius, in the order they are tried. */
const ATTEMPTS = [[2.2, 3], [2.6, 3], [2.4, 2], [3, 2], [2, 2]];
/** The same for a region that ran into the neighbours of the organ. */
const NARROWER = [[1.8, 3], [1.5, 3], [1.2, 3]];
/** Noise below this many HU still gets a range this wide. */
const MIN_SPREAD = 7;
/** Above this spread the point is not on an even part of an organ. */
const MAX_SPREAD = 36;
/** A smaller region is a speck around the point, not the structure. */
const MIN_VOLUME_MM3 = 1500;

const AXES = ['slice', 'row', 'column'];

/** The voxels within `mm` of any of the points, or `alongMm` across the slices: `{ slice, row, column }`, each `{ start, end }`. */
export function boxAround(points, mm, { size, spacing }, alongMm = mm) {
  return Object.fromEntries(AXES.map((axis) => {
    const reach = Math.max(1, Math.round((axis === 'slice' ? alongMm : mm) / (spacing[axis] || 1)));
    const places = points.map((point) => point[axis]);
    return [axis, { start: Math.max(0, Math.min(...places) - reach), end: Math.min(size[axis], Math.max(...places) + reach + 1) }];
  }));
}

const asRequest = ({ slice, row, column }) => ({ slices: slice, box: { rows: row, columns: column } });

/** The values around a point, from the largest cube in which they are even, or from the smallest. */
async function valuesAt(point, { collection, series, volume }, signal) {
  let values;
  for (const mm of PROBES_MM) {
    ({ statistics: values } = await mddbClient.measureDicom({ collection, key: series.key, ...asRequest(boxAround([point], mm, volume)) }, { signal }));
    if (!values) throw new Error('A point lies outside the scanned area. Click inside the organ.');
    if (values.stdDev <= MAX_SPREAD) break;
  }
  return values;
}

/** Mean and spread of the values around every point, over all points. */
async function probe({ points, ...where }, signal) {
  const values = await Promise.all(points.map((point) => valuesAt(point, where, signal)));
  const spread = Math.max(MIN_SPREAD, ...values.map(({ stdDev }) => stdDev));
  if (spread > MAX_SPREAD) throw new Error('The values around this point differ too much. Click on an even part of the organ, away from its edge and from vessels.');
  return { low: Math.min(...values.map(({ mean }) => mean)), high: Math.max(...values.map(({ mean }) => mean)), spread };
}

/** Whether other settings may help: the server refused the region, not the request. */
const canRetry = ({ status, body }) => status === 400 || (status === 409 && Boolean(body?.report));

/** An answer that states no volume is not too small. */
const isTooSmall = ({ volumeMm3 }) => volumeMm3 < MIN_VOLUME_MM3;

/**
 * Grows the region and resolves to the stored mask. `organ` is an entry of
 * ORGANS or `{ label, reachMm, lengthMm }`; `points` are voxels. A mask of the series
 * with the same label is replaced.
 */
export async function growOrgan({ collection, series, volume, organ, points }, { signal } = {}) {
  const { low, high, spread } = await probe({ collection, series, volume, points }, signal);
  const part = asRequest(boxAround(points, organ.reachMm, volume, organ.lengthMm));
  let mask;
  let refusal;
  /** Tries the settings until a region is right. Each one replaces the mask stored before. */
  const tryAll = async (settings, isRight) => {
    for (const [deviations, openingRadius] of settings) {
      const reach = deviations * spread;
      try {
        mask = await mddbClient.segmentDicom({
          collection, key: series.key, label: organ.label, seeds: points, ...part, openingRadius, huMin: Math.round(low - reach), huMax: Math.round(high + reach),
        }, { signal });
        if (isRight(mask)) return;
      } catch (error) {
        if (!canRetry(error)) throw error;
        refusal = error;
      }
    }
  };
  await tryAll(ATTEMPTS, (region) => !isTooSmall(region));
  if (mask && isOversized(mask)) await tryAll(NARROWER, (narrower) => !isOversized(narrower));
  if (mask) return mask;
  throw refusal;
}
