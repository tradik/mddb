/**
 * Plain wording for masks and which of them belong together. A label is the
 * user's text: nothing here says what a mask shows.
 */
import { formatCount, formatValue } from './dicom-format';

const METHOD_LABELS = { regionGrow: 'A region grown from your point', imported: 'An imported mask', segmenter: 'Outlined by a segmentation model' };
/** Who made an outline, as newer servers say; the method alone does not tell. */
const SOURCE_LABELS = { builtin: 'Outlined by the server' };

const known = (value) => value !== undefined && value !== null;

/** What is known about a mask, one short text each. */
export function maskFacts({ source, method, voxelCount, volumeMm3, meanHu, sdHu, minHu, maxHu, reviewStatus }) {
  return [
    SOURCE_LABELS[source] ?? METHOD_LABELS[method] ?? method,
    `${formatCount(voxelCount)} voxels`,
    known(volumeMm3) && `Volume ${formatValue(volumeMm3)} mm³`,
    known(meanHu) && `Mean ${formatValue(meanHu)} HU`,
    known(sdHu) && `Standard deviation ${formatValue(sdHu)} HU`,
    known(minHu) && known(maxHu) && `Values ${formatValue(minHu)} to ${formatValue(maxHu)} HU`,
    `Review status: ${reviewStatus}`,
  ].filter(Boolean);
}

/** The masks of a series that can still be used, with `label` when given. */
export function liveMasks({ masks }, label) {
  return masks.filter((mask) => !mask.stale && (label === undefined || mask.label === label));
}

/** The series that have a usable mask with one of `labels`. */
export function seriesWithLabels(seriesList, labels) {
  return seriesList.filter((series) => liveMasks(series).some((mask) => labels.includes(mask.label)));
}

/** The labels found on at least two of the series, sorted. */
export function sharedLabels(seriesList) {
  const labels = new Set(seriesList.flatMap((series) => liveMasks(series).map((mask) => mask.label)));
  return [...labels].filter((label) => seriesWithLabels(seriesList, [label]).length > 1).sort((a, b) => a.localeCompare(b));
}
