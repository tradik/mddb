/** A value of the server that comes with both ends of its error: `{ value, uncertainty: { low, high, sources }, lowerBound }`. */
import { formatValue } from '@panel/lib/dicom-format';
import { amountWithError, isSignedMeasure } from './measurement-error';
import { measurementText } from './systems';

/** Sides that differ by less than this share are given as one. */
const EVEN = 0.1;

/** The error as the texts take it: the same to both sides unless they differ. */
export function rangeOf({ value, uncertainty: { low, high } }) {
  const [below, above] = [value - low, high - value];
  const interval = { low, high };
  return Math.abs(above - below) <= Math.max(above, below) * EVEN ? { plusMinus: Math.max(above, below), interval } : { bias: true, interval };
}

/** "182 ± 6 cm²", "at least 182 cm²" where the scan does not show all of it, or a dash. A difference `isSigned`. */
export function amountText(amount, unit = '', isSigned = undefined) {
  if (!amount) return '–';
  const unitPart = unit && ` ${unit}`;
  if (amount.lowerBound) return `at least ${formatValue(amount.value)}${unitPart}`;
  return amountWithError(formatValue(amount.value), amount.value, unit, rangeOf(amount), { isSigned });
}

/** What the error comes from. */
export const sourcesOf = (amount) => (amount?.uncertainty.sources ?? []).map(({ basis }) => basis).join(', ');

const UNITS = { Mm: 'mm', Mm3: 'mm³', Cm2: 'cm²', Ml: 'ml', Hu: 'HU' };
/** The unit at the end of the name of a measurement, "openingWidthMm" is in mm. */
export const unitOf = (name) => UNITS[/(Mm3|Mm|Cm2|Ml|Hu)$/.exec(name)?.[1]] ?? '';

/** Every measurement of a place with its error, in words. */
export const measureTexts = (measurements) => Object.entries(measurements).map(([name, value]) => `${measurementText(name)} ${amountText(value, unitOf(name), isSignedMeasure({ name, unit: unitOf(name) }))}`);
