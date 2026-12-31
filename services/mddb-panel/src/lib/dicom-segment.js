/**
 * Growing a region from points: their wording and the request. Rows, columns
 * and slices count from 0 here; texts count them from 1.
 */

/** Slices on each side of the one on screen when the limit is switched on. */
const NEAR_SLICES = 10;

const clamp = (value, count) => Math.max(0, Math.min(value, count - 1));

/** One text naming a point; also its identity in a list. */
export function pointLabel({ slice, row, column }) {
  return `slice ${slice + 1}, row ${row + 1}, column ${column + 1}`;
}

/** The slices around `slice` as the texts of two fields, counted from 1. */
export function slicesAround(slice, sliceCount) {
  return { from: String(clamp(slice - NEAR_SLICES, sliceCount) + 1), to: String(clamp(slice + NEAR_SLICES, sliceCount) + 1) };
}

/** The segment request for the texts of the form; `limit` is null for all slices. */
export function segmentRequest({ label, byRange, range, tolerance, openingRadius, limit }, seeds) {
  return {
    label: label.trim(),
    seeds,
    ...(byRange ? { huMin: Number(range.min), huMax: Number(range.max) } : { tolerance: Number(tolerance) }),
    openingRadius: Number(openingRadius),
    ...(limit && { slices: { start: Number(limit.from) - 1, end: Number(limit.to) } }),
  };
}
