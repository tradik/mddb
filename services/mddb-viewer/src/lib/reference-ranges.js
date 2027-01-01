/**
 * Measurements beside what published studies measured in groups of persons:
 * the words, which are those of the report of the server, and the places of
 * a bar. A position in a group is no judgement, so no text calls it normal.
 */
import { formatValue } from '@panel/lib/dicom-format';
import { shortName } from './citation';
import { amountText } from './measured-value';

/** The limits of the central 95 % of a group. */
const CENTRAL = { from: 2.5, to: 97.5 };

const MEASUREMENTS = {
  volumeMl: 'Volume', meanHu: 'Mean density', liverMinusSpleenHu: 'Density of the liver less that of the spleen', trabecularHu: 'Density of the trabecular bone', equivalentMm: 'Diameter of the circle of the same area',
  visceralFatCm2: 'Fat in the belly', subcutaneousFatCm2: 'Fat under the skin', muscleCm2: 'Muscle', muscleHu: 'Density of the muscle',
  anteriorMm: 'Height of the disc space in front', middleMm: 'Height of the disc space in the middle', posteriorMm: 'Height of the disc space at the back',
};
const PLACES = {
  descendingAortaAtPulmonaryArtery: 'descending aorta at the right pulmonary artery', aortaAboveCeliacTrunk: 'aorta above the coeliac trunk', aortaBelowRenalArteries: 'aorta below the renal arteries',
  aorta5cmAboveBifurcation: 'aorta 5 cm above the bifurcation', aortaAboveBifurcation: 'aorta just above the bifurcation',
};
const UNITS = { Ml: 'ml', Hu: 'HU', Mm: 'mm', Cm2: 'cm²' };
const unitOf = (name) => UNITS[/(Ml|Hu|Mm|Cm2)$/.exec(name)?.[1]] ?? '';

export const measurementName = ({ name, place }) => [MEASUREMENTS[name] ?? name, PLACES[place] ?? place].filter(Boolean).join(', ');
export const measurementValue = ({ name, value }) => amountText(value, unitOf(name));
/** What tells one assessment from the others of a study. */
export const idOf = ({ measurement: { name, place } }) => `${name} ${place}`;

const SUFFIXES = { 1: 'st', 2: 'nd', 3: 'rd' };
/** 3 as "3rd", 12 as "12th" and 97.5 as "97.5th". */
export function ordinal(value) {
  const isTeen = value % 100 > 10 && value % 100 < 14;
  return `${value}${(!isTeen && SUFFIXES[value % 10]) || 'th'}`;
}

/** A rank as "47th", or "below the 5th percentile" where the group says no more. */
function rankText({ percent, edge }) {
  if (edge) return `${edge} the ${ordinal(percent)} percentile`;
  return `${ordinal(percent >= 1 && percent <= 99 ? Math.round(percent) : percent)} percentile`;
}
const isOne = ({ value, low, high }) => [low, high].every((end) => end.percent === value.percent && end.edge === value.edge);

/** Where the value stands among the persons of a group: "at the 47th percentile (below the 25th percentile to 83rd percentile with the measurement error)". */
export function percentileText(percentile) {
  if (!percentile) return '';
  const { value, low, high } = percentile;
  const place = value.edge ? rankText(value) : `at the ${rankText(value)}`;
  return isOne(percentile) ? place : `${place} (${rankText(low)} to ${rankText(high)} with the measurement error)`;
}

/** A span "0.8 (0.6 to 1)", or one number where both ends are the same. */
const spanText = ({ value, low, high }, unit = '') => {
  const tail = unit && ` ${unit}`;
  if (low === high) return `${formatValue(value)}${tail}`;
  return high === null ? `at least ${formatValue(low)}${tail}` : `${formatValue(value)}${tail} (${formatValue(low)} to ${formatValue(high)})`;
};
export const zText = (zScore) => (zScore ? `z-score ${spanText(zScore)}` : '');

/** Which part of the group the range holds. */
function partOfGroup({ fromPercent, toPercent, from, to }, unit) {
  const tail = unit && ` ${unit}`;
  if (from === undefined) return `the values up to the ${ordinal(toPercent)} percentile of the cited study group (${formatValue(to)}${tail})`;
  if (to === undefined) return `the values from the ${ordinal(fromPercent)} percentile of the cited study group on (${formatValue(from)}${tail})`;
  const values = `(${formatValue(from)} to ${formatValue(to)}${tail})`;
  if (fromPercent === CENTRAL.from && toPercent === CENTRAL.to) return `the central 95 % of the cited study group ${values}`;
  return `the range from the ${ordinal(fromPercent)} to the ${ordinal(toPercent)} percentile of the cited study group ${values}`;
}
const reachText = (isBeyond) => (isBeyond ? 'also with the measurement error' : 'but the measurement error reaches across a limit');
/** "Within the central 95 % of the cited study group (99 to 250 ml), also with the measurement error". */
export const rangeText = (range, unit) => `${{ within: 'Within', above: 'Above', below: 'Below' }[range.side]} ${partOfGroup(range, unit)}, ${reachText(range.beyondMeasurementError)}`;

const cutOffText = ({ value, marks, derivedAgainst, side, beyondMeasurementError }, unit) => `${side === 'above' ? 'Above' : 'Below'} the cut-off of ${formatValue(value)} ${unit}, ${reachText(beyondMeasurementError)}. It was derived against ${derivedAgainst}; the study marks values ${marks} it`;

const COVARIATES = { ageYears: 'years', heightCm: 'cm tall', weightKg: 'kg', bmi: 'kg/m²', bodySurfaceM2: 'm² of body surface' };
function limitsText({ covariate, from, to }) {
  const unit = COVARIATES[covariate] ?? covariate;
  if (from === undefined) return `up to ${to} ${unit}`;
  return to === undefined ? `from ${from} ${unit}` : `${from} to ${to} ${unit}`;
}
const SEXES = { F: 'women', M: 'men' };
/** "Men, 45 to 54 years, n = 174, United States" */
export function groupText({ group: { sex, strata, n }, study: { population: { country } } }) {
  const text = [SEXES[sex] ?? 'women and men', ...strata.map(limitsText), n && `n = ${formatValue(n)}`, country].filter(Boolean).join(', ');
  return `${text.charAt(0).toUpperCase()}${text.slice(1)}`;
}
export const populationText = ({ study: { population: { n, country, description } } }) => `Study of ${formatValue(n)} persons, ${country}: ${description}`;

/** The facts of the patient a study waits for, and the field each is entered in. Whether contrast agent was given and the tube voltage are told by the scan. */
const ENTERED = { sex: 'patientSex', ageYears: 'patientBirthYear', heightCm: 'patientHeightM', weightKg: 'patientWeightKg' };
export const factsToEnter = ({ results }) => [...new Set(results.flatMap(({ missingFacts }) => missingFacts).map((name) => ENTERED[name]).filter(Boolean))];

/** One study as the sentences below its bar. */
function linesOf(result) {
  const { unit, expected, zScore, percentile, range, cutOffs = [], compared, notes } = result;
  return [
    unit.endsWith('/m²') && compared && `Divided by the square of the height, as in the study: ${amountText(compared, unit)}`,
    range && rangeText(range, unit),
    percentile && [`In this group the value lies ${percentileText(percentile)}`, zText(zScore)].filter(Boolean).join(', '),
    expected && `Expected in this group: ${spanText(expected, unit)}`,
    ...cutOffs.map((cutOff) => cutOffText(cutOff, unit)),
    ...notes.map((note) => note.replace(/\.$/, '')),
  ].filter(Boolean).map((line) => `${line}.`);
}

/** The value among the persons of a group in few words, for a table. */
function shortText({ study: { citation }, percentile, range, cutOffs = [] }) {
  const name = shortName(citation);
  if (percentile) return `${name}: ${percentile.value.edge ? '' : 'at the '}${rankText(percentile.value)}`;
  if (range) return `${name}: ${range.side} the range`;
  const sides = cutOffs.map(({ side, value }) => `${side} ${formatValue(value)}`).join(', ');
  return `${name}: ${sides}`;
}

/** The studies that say something about the patient, and those that do not, with the reasons. */
export function studiesOf({ results }) {
  return {
    applied: results.filter(({ applicable }) => applicable).map((result) => ({
      id: result.entryId, name: shortName(result.study.citation), group: groupText(result), lines: linesOf(result), short: shortText(result), bar: barOf(result), ...sourceOf(result),
    })),
    others: results.filter(({ applicable }) => !applicable).map((result) => ({ id: result.entryId, name: shortName(result.study.citation), reason: `Not applicable: ${result.reasons.join('; ')}.`, ...sourceOf(result) })),
  };
}
const sourceOf = (result) => ({ citation: result.study.citation, checkedAgainst: result.study.checkedAgainst, population: populationText(result), definition: `Definition in the study: ${result.definition}` });

/** Whether several studies agree, in one sentence, or none. */
export function agreementText({ agreement }) {
  if (!agreement) return '';
  const { studies, lowest, highest, differ } = agreement;
  return `${studies} studies give a percentile, from ${rankText(lowest)} to ${rankText(highest)}.${differ ? ' They place the value on different sides of their ranges.' : ''}`;
}

/** The short texts for the column of a table; the rest is behind a click. */
export function shortTexts(assessment) {
  const { applied, others } = studiesOf(assessment);
  if (applied.length > 0) return applied.map(({ short }) => short);
  return [others.length === 0 ? 'no published values' : 'no study applies'];
}

const MARGIN = 0.12;
/**
 * The places of a bar in percent of its width: the `range` of the group with
 * `isOpen` ends, the `value` with its error from `low` to `high`, what was
 * `expected`, and the `cutOffs`. Null without anything to set the value beside.
 */
export function barOf({ unit, compared, range, expected, cutOffs = [] }) {
  if (!compared || (!range && cutOffs.length === 0)) return null;
  const { value, uncertainty: { low, high } } = compared;
  const all = [low, high, range?.from, range?.to, ...cutOffs.map((cutOff) => cutOff.value)].filter((number) => number !== undefined);
  const [least, most] = [Math.min(...all), Math.max(...all)];
  const pad = (most - least || Math.abs(most) || 1) * MARGIN;
  const place = (number) => ((number - least + pad) / (most - least + 2 * pad)) * 100;
  return {
    unit, value: place(value), low: place(low), high: place(high), expected: expected ? place(expected.value) : null,
    range: range && { start: range.from === undefined ? 0 : place(range.from), end: range.to === undefined ? 100 : place(range.to), isOpenBelow: range.from === undefined, isOpenAbove: range.to === undefined, from: range.from, to: range.to },
    cutOffs: cutOffs.map((cutOff) => ({ at: place(cutOff.value), value: cutOff.value })),
  };
}

/** The assessment of one measurement among those of an answer. */
export const assessmentOf = (references, name, place) => references?.find(({ measurement }) => measurement.name === name && (place === undefined || measurement.place === place));

/** Everything as lines for the text of the results. */
export function referenceLines(references = []) {
  return references.flatMap((assessment) => {
    const { applied, others } = studiesOf(assessment);
    return [
      `${measurementName(assessment.measurement)}: ${measurementValue(assessment.measurement)}`, ...(assessment.warning ? [`  ${assessment.warning}`] : []),
      ...applied.flatMap(({ name, group, lines }) => [`  ${name}. ${group}.`, ...lines.map((line) => `    ${line}`)]),
      ...others.map(({ name, reason }) => `  ${name}: ${reason}`),
      ...[agreementText(assessment)].filter(Boolean).map((text) => `  ${text}`),
    ];
  });
}
