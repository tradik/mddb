/**
 * The same organ on several dates: volumes and mean values side by side, with
 * their arithmetic difference. What a difference means is not said here, and
 * a comparison the server left out stays marked as such.
 */
import { liveMasks } from '@panel/lib/dicom-masks';
import { isFocusMask } from './focus-masks';
import { CALIBRATION_HU, errorBetween, isWithin } from './measurement-error';

/** The share of change from which a row is marked, in percent. */
export const DEFAULT_THRESHOLD = 10;

const percentOf = (difference, from) => (from ? (difference / Math.abs(from)) * 100 : null);

function changeOf(points, field, calibration) {
  const [earlier, later] = points.slice(-2);
  const [before, now] = [earlier[field], later[field]];
  if (before === undefined || now === undefined) return null;
  return { difference: now - before, percent: percentOf(now - before, before), uncertainty: errorBetween(earlier.errors[field], later.errors[field], calibration) };
}

const inMl = ({ plusMinus }) => ({ plusMinus: plusMinus / 1000 });
/** The errors of the values of a point: `ml` and `mean`, undefined where the server gave none. */
const errorsOf = ({ uncertainty: { volumeMm3, meanHu } = {} }) => ({ ml: volumeMm3 && inMl(volumeMm3), mean: meanHu });

/**
 * One entry per label with masks on two dates or more: `{ label, points,
 * volume, density }`, `points` oldest first with the series and its mask,
 * `volume` (ml) and `density` (mean) the change from the date before last to
 * the last. `seriesList` is in the order of the dates.
 */
export function organHistories(seriesList) {
  const labels = [...new Set(seriesList.flatMap((series) => liveMasks(series).filter((mask) => !isFocusMask(mask)).map(({ label }) => label)))];
  return labels.map((label) => {
    const byDate = new Map();
    for (const series of seriesList) {
      const [mask] = liveMasks(series, label);
      if (mask) byDate.set(series.studyDate, { series, mask, date: series.studyDate, ml: mask.volumeMm3 === undefined ? undefined : mask.volumeMm3 / 1000, mean: mask.meanHu, errors: errorsOf(mask) });
    }
    return { label, points: [...byDate.values()] };
  }).filter(({ points }) => points.length > 1).map(({ label, points }) => ({ label, points, volume: changeOf(points, 'ml'), density: changeOf(points, 'mean', CALIBRATION_HU) }));
}

/** A volume that is a lower bound cannot be compared, and a change within its error may be none, so these are never marked. */
export const isMarked = ({ volume, points }, threshold) => volume !== null && !points.slice(-2).some(({ mask }) => mask.incomplete) && !isWithin(volume.difference, volume.uncertainty) && Math.abs(volume.percent) >= threshold;

/** Marked rows first, then by the size of the change. */
export function sortedHistories(histories, threshold) {
  const size = ({ volume }) => Math.abs(volume?.percent ?? 0);
  return histories.toSorted((a, b) => isMarked(b, threshold) - isMarked(a, threshold) || size(b) - size(a));
}
