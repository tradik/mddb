/**
 * How far a measured value may lie from the truth, as the server works it out
 * from the scan. A server or an outline without it gives the value alone.
 */
import { formatDifference, formatPercent, formatValue } from '@panel/lib/dicom-format';

/** Two scans can differ by this much in the density of the same tissue. */
export const CALIBRATION_HU = 4;
export const WITHIN = 'within the measurement error';
export const ERROR_NOTE = '± is the measurement error, worked out from the scan. It does not cover an outline that is wrong as a whole, another breath or position, or contrast medium.';

const SOURCES = {
  voxelSize: 'voxel size', sliceSpacing: 'distance of the slices', threshold: 'limit of the outline', noise: 'noise', method: 'method', registration: 'fit of the dates onto each other',
  calibration: 'calibration of the scans', obliquity: 'slant of the vessel', boundarySharpness: 'sharpness of the edge', hiddenBoundary: 'edge that does not show', centreline: 'course of the vessel', spread: 'spread of the values',
  ends: 'ends of the vessel', reference: 'vessel beside it', matching: 'match of the dates', before: 'earlier value', after: 'later value', first: 'first value', second: 'second value',
};

const TENTH = 10;
export const rounded = (value) => Math.round(value * TENTH) / TENTH;
/** An error with two digits, so that a small one does not become 0. */
const errorText = (value) => formatValue(Number(value.toPrecision(2)));

const rangeText = (low, high, format) => `${format(low)} to ${format(high)}`;
/** The range of a change, with the sign on both ends: "-1,013 to +223". */
export const changeRange = ({ low, high }) => rangeText(low, high, formatDifference);

/** "160.2 ± 5.9 ml". Where the error is larger on one side, "800 HU (780 to 1,100)". `scale` turns the error into the unit shown, and `format` writes the ends of a range. */
export function withError(text, unit, uncertainty, scale = 1, format = formatValue) {
  const tail = unit && ` ${unit}`;
  if (!uncertainty) return `${text}${tail}`;
  const { plusMinus, interval, bias } = uncertainty;
  if (bias) return `${text}${tail} (${rangeText(rounded(interval.low * scale), rounded(interval.high * scale), format)})`;
  return `${text} ± ${errorText(plusMinus * scale)}${tail}`;
}

/** Densities and angles have values below 0. */
const SIGNED_UNITS = new Set(['HU', '°', 'degrees']);
/** The spread of densities is never below 0. */
const SPREAD_NAME = /^sd|^iqr|Sd|Spread/;
/** Differences, changes, offsets and scores around a mean can be below 0 whatever their unit is. */
const SIGNED_NAME = /difference|asymmetry|excess|change|offset|angle|skewness|cnr|noveltyScore|^cv$|^liverToSpleenRatio$|^vesselNarrowestPercent$/i;
const SCORE_NAME = /(?:^z|Z)[A-Z]/;

/** Whether a measure can be below 0. The report of the server says so with `signed`; other answers and older servers do not, so its name and unit tell. */
export const isSignedMeasure = ({ name = '', unit, signed = false }) => signed || SIGNED_NAME.test(name) || SCORE_NAME.test(name) || (SIGNED_UNITS.has(unit) && !SPREAD_NAME.test(name));

/** The upper end of the error of a quantity that cannot be below 0, when the error reaches below it, else null. */
function mostOf(value, { plusMinus, interval }) {
  if (value < 0) return null; // below 0 already, so it is no such quantity
  const { low, high } = interval ?? { low: value - plusMinus, high: value + plusMinus };
  return high > value && (low < 0 || (low === 0 && value <= 0)) ? high : null;
}

/** A quantity that cannot be below 0, such as a length: "18 ± 3 mm", and where the error reaches below nothing "up to 3.4 mm" or "2 mm (up to 5.4 mm)". `text` is the value as written. A difference is `isSigned` and always keeps its error on both sides. */
export function amountWithError(text, value, unit, uncertainty, { scale = 1, isSigned = isSignedMeasure({ unit }) } = {}) {
  const most = uncertainty && !isSigned ? mostOf(value, uncertainty) : null;
  if (most === null) return withError(text, unit, uncertainty, scale);
  const upTo = `up to ${withError(formatValue(rounded(most * scale)), unit)}`;
  return value > 0 ? `${withError(text, unit)} (${upTo})` : upTo;
}

/** A measured value with its error, or a dash. */
export const measured = (value, unit, uncertainty) => (value === undefined ? '–' : amountWithError(formatValue(rounded(value)), value, unit, uncertainty));

/** The error of the difference of two values, or undefined when one of theirs is not known. */
export const errorBetween = (before, after, more = 0) => (before && after ? { plusMinus: Math.hypot(before.plusMinus, after.plusMinus, more) } : undefined);

export const isWithin = (difference, uncertainty) => uncertainty !== undefined && Math.abs(difference) <= uncertainty.plusMinus;

/** A change or a difference with its sign, on the ends of its range as well: "+68 HU (-1,013 to +223)". */
export const differenceWithError = (difference, unit, uncertainty) => withError(formatDifference(difference), unit, uncertainty, 1, formatDifference);

/** What stands behind a change that lies within the measurement error, or nothing. */
export const withinText = (isInside) => (isInside ? `, ${WITHIN}` : '');

/** A change with its error and its share: "+1.2 ± 1.5 mm (+30 %), within the measurement error". */
export function changeText(difference, unit, { uncertainty, percent } = {}) {
  if (difference === undefined) return '–';
  const share = percent === undefined || percent === null ? '' : ` (${formatPercent(percent)})`;
  return `${differenceWithError(rounded(difference), unit, uncertainty)}${share}${withinText(isWithin(difference, uncertainty))}`;
}

/** What an error comes from: "voxel size 5.2, limit of the outline 2.8". */
export const basisText = ({ basis }) => basis.filter(({ plusMinus }) => plusMinus > 0).map(({ source, plusMinus }) => `${SOURCES[source] ?? source} ${errorText(plusMinus)}`).join(', ');

const NAMES = {
  maxDiameterMm: ['Largest diameter', 'mm'], volumeMm3: ['Volume', 'mm³'], coreHu: ['Densest part', 'HU'], volumeMl: ['Volume', 'ml'], meanHu: ['Mean', 'HU'],
};

/** The errors of an area with what each comes from: `{ name, error, basis }`. */
export function errorRows(uncertainty = {}) {
  return Object.entries(NAMES).filter(([name]) => uncertainty[name]).map(([name, [title, unit]]) => ({ name: title, error: `± ${errorText(uncertainty[name].plusMinus)} ${unit}`, basis: basisText(uncertainty[name]) }));
}

const share = (rate) => `${formatValue(Number((rate * 100).toPrecision(2)))} %`;

/** How often such a mark is expected where there is nothing. It says nothing about a disease. */
export function falseMarkText({ rate, upper95, trials }) {
  return `${share(rate)} of ${formatValue(trials)} comparable places without a finding were marked the same way; the true share may be up to ${share(upper95)}`;
}
