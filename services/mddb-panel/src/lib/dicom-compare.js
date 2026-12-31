/**
 * Plain wording for the answer of a comparison across dates. The sentences of
 * the server are shown as they are; these name its codes and measures.
 */
import { formatValue, rangeLabel } from './dicom-format';

/** The states of one date. */
export const STATUS_LABELS = {
  comparable: 'Compared',
  flagSuppressed: 'Values shown, no candidates marked',
  leftOut: 'Not compared',
  technicalOnly: 'Technical differences only',
};

/** What a check that did not pass leads to. */
export const OUTCOME_LABELS = { note: 'Note', suppresses: 'No candidates marked', blocks: 'Not compared' };

/** The values of a whole mask, by the name or the kind the server gives them. */
const MASK_MEASURES = { volumeMm3: 'Volume in mm³', meanHu: 'Mean value in HU' };

/** A measure by its range: "Share of voxels, -20..100 HU"; without a range, by its name. */
export function measureName({ measure, kind, interval }) {
  if (!interval) {
    const name = measure.slice(measure.indexOf(':') + 1);
    return MASK_MEASURES[name] ?? MASK_MEASURES[kind] ?? name;
  }
  return `${kind === 'fraction' ? 'Share of voxels' : 'Volume in mm³'}, ${rangeLabel(interval.min, interval.max)} HU`;
}

/** The rule applied to a value, with its numbers. */
export function basisText({ basis, band, threshold }) {
  if (basis === 'history') return `history: ${formatValue(band.low)} to ${formatValue(band.high)} from ${band.points} other dates`;
  if (basis === 'threshold') return `threshold: ${formatValue(threshold.limitPercent)} %`;
  return 'none';
}
