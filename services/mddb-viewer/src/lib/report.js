/**
 * The report of the server about a study, as rows for a table. Names it adds
 * later show by themselves: a name says its unit at the end, and the report
 * brings what each of its names means.
 */
import { formatDifference, formatValue } from '@panel/lib/dicom-format';
import { MEASURE_NAMES } from './measure-names';
import { amountWithError, basisText, falseMarkText, withError } from './measurement-error';
import { setText } from './novelty';
import { SYSTEMS } from './systems';

const UNIT = /(Hu|Ml|Mm|Cm2|Mm2|Mm3|Kv|Kg)$/;

const WORDS = { sd: 'standard deviation', iqr: 'interquartile range', cv: 'coefficient of variation', cnr: 'contrast to noise ratio', ci95: '95 % confidence interval' };
const wordText = (word) => WORDS[word] ?? word.replace(/^p(\d+)$/, '$1th percentile');

/** "extentColumnsMm" as "Extent columns"; its unit stands beside the value. */
export function nameText(name) {
  if (MEASURE_NAMES[name]) return MEASURE_NAMES[name];
  const words = name.replace(UNIT, '').replaceAll(/([A-Z])/g, ' $1').toLowerCase().trim().split(' ').map(wordText).join(' ');
  return words.charAt(0).toUpperCase() + words.slice(1);
}

const UNITS = { Hu: 'HU', Cm2: 'cm²', Mm2: 'mm²', Mm3: 'mm³', Kv: 'kV' };
/** A name with its unit, which tells "Volume (ml)" of an organ from "Volume (mm³)" of a focus. */
export function termText(name) {
  const [, unit] = UNIT.exec(name) ?? [];
  return `${nameText(name)}${unit ? ` (${UNITS[unit] ?? unit.toLowerCase()})` : ''}`;
}

const rangeText = ({ low, high }) => `${formatValue(low)} to ${formatValue(high)}`;
/** "cm2/m2" as "cm²/m²". */
const unitOf = (unit = '') => unit.replaceAll(/m2\b/g, 'm²').replaceAll(/m3\b/g, 'm³');

/** The name of a measure with the part of the body it belongs to: "L3, height in front". */
export const partText = ({ name, at }) => (at ? `${at}, ${nameText(name).toLowerCase()}` : nameText(name));

const PERCENT = 100;
/** Measures that can be below 0 whatever their unit is, as in the text of the server. */
const SIGNED = ['skewness', 'differenceHu', 'zRobust', 'zClassic', 'zOfArea', 'cnr', 'placeZRobust', 'placeCnr', 'volumeDifferenceMl', 'offsetForwardMm', 'offsetSidewaysMm', 'groinAsymmetryMl'];
const amountText = (name, value, unit, uncertainty) => (SIGNED.includes(name) ? withError(formatValue(value), unit, uncertainty) : amountWithError(formatValue(value), value, unit, uncertainty));
/** The value of a measure with its unit and error; a share is given in percent. */
export const amountOf = ({ name = '', value, unit, uncertainty }) => (name.endsWith('Share') && !unit
  ? amountWithError(formatValue(Math.round(value * PERCENT)), value, '%', uncertainty, PERCENT)
  : amountText(name, value, unitOf(unit), uncertainty));

/** `{ name, value, from }`, where `from` says what the error comes from and what the value was set against. */
export function measureRow({ name, at, value, unit, uncertainty, ci95, comparedWith }) {
  return {
    name: partText({ name, at }), value: amountOf({ name: name.endsWith('Share') ? '' : name, value, unit, uncertainty }),
    from: [uncertainty && basisText(uncertainty), ci95 && `95 % confidence interval ${rangeText(ci95)}`, comparedWith && `${nameText(comparedWith.name).toLowerCase()} ${formatValue(comparedWith.value)}`].filter(Boolean).join('; '),
  };
}

const valueText = (part, unit) => (part ? withError(formatDifference(part.value), unit, part.uncertainty) : '–');

/** The changes between the dates: `{ id, title, limits, rows }`, each row `{ name, difference, percent, perYear, isWithin, isMarked }`. */
export function changeTables({ changes }) {
  return changes.map(({ from, to, fromDate, toDate, differences, limits }) => ({
    id: `${from} ${to}`, title: fromDate && toDate ? `${fromDate} to ${toDate}` : `From ${from} to ${to}`, limits,
    rows: differences.map(({ name, at, unit, difference, percent, perYear, beyondMeasurementError, flagged = false }) => ({
      name: partText({ name, at }), isMarked: flagged, difference: valueText(difference, unitOf(unit)), percent: valueText(percent, '%'), perYear: valueText(perYear, unitOf(unit)), isWithin: beyondMeasurementError === false,
    })),
  }));
}

/** The trends as sentences, or why there is none. */
export function trendTexts({ trends, trendNote }) {
  const lines = trends.map(({ name, at, unit, points, slopePerYear, standardError, ci95 }) => `${partText({ name, at })}: ${formatDifference(slopePerYear)} ${unit} over ${points} dates, standard error ${formatValue(standardError)}, 95 % confidence interval ${rangeText(ci95)}.`);
  return trendNote ? [...lines, trendNote] : lines;
}

/** What an organ was compared with by vectors, as sentences. */
export function referenceTexts(sets) {
  return sets.map(({ organ, set, referenceSize, insufficientReference, reason, expectedFalseMarkRate }) => {
    const pair = `${nameText(organ)} against ${setText(set)}`;
    if (insufficientReference) return `${pair}: not compared${reason ? `, ${reason}` : ''}.`;
    return `${pair}: ${formatValue(referenceSize)} cubes.${expectedFalseMarkRate ? ` ${falseMarkText(expectedFalseMarkRate)}.` : ''}`;
  });
}

/** Who decided and on which day, or nothing where the report does not say it. */
const decidedTexts = ({ decidedAt, decidedBy }) => (decidedAt || decidedBy ? [`${['Decided', decidedBy && `by ${decidedBy}`, decidedAt && `on ${decidedAt.slice(0, 10)}`].filter(Boolean).join(' ')}.`] : []);
/** What a clinician decided about the places of a whole-series analysis. */
export const placeDecisions = (decisions = []) => decisions.map(({ place, status, ...decided }) => [`${place.replace(/\.$/, '')}: ${status} by a clinician.`, ...decidedTexts(decided)].join(' '));

/** What the server measured of the spine, the aorta and the trunk: `{ title, measures, notes }`. */
export const analysisSections = (report) => SYSTEMS.map(({ id, label }) => [label, report[id]])
  .filter(([, section]) => section).map(([title, { measures, notes = [], decisions }]) => ({ title, measures: measures ?? [], notes: [...notes, ...placeDecisions(decisions)] }));

const STATUS = { confirmed: 'confirmed by a clinician', unconfirmed: 'not confirmed', rejected: 'rejected by a clinician', seenBeforeOnly: 'seen on an earlier date only' };

/** Every finding in the order of the report: `{ id, title, measures, notes, overTime }`. */
export function reportedFindings(findings) {
  return Object.entries(STATUS).flatMap(([list, status]) => findings[list].map(({ id, organ, meaning, place, measures, reasons = [], percentiles = [], overTime, decidedAt, decidedBy }) => ({
    id, title: `${id}, ${[meaning, organ, place?.words].filter(Boolean).join(', ')}: ${status}`, measures, overTime,
    notes: [...reasons, ...percentiles.map(({ set, percentile, of }) => `Score above that of ${formatValue(percentile)} % of ${formatValue(of)} cubes: ${setText(set)}.`), ...decidedTexts({ decidedAt, decidedBy })],
  })));
}

const DATES = { detected: 'seen', raisedDensity: 'not seen, but the density at its place is raised', notRaised: 'not seen, and the density at its place is not raised', notAssessable: 'cannot be judged' };

/** Every date of an organ or a finding: `{ id, title, measures, notes }`. */
export function dateSections({ dates }) {
  return dates.map(({ studyDate, when, measures, classification, reason, expectedFalseMarkRate }) => ({
    id: `${studyDate} ${when}`, title: [studyDate, when, DATES[classification]].filter(Boolean).join(', '), measures,
    notes: [reason, expectedFalseMarkRate && `${falseMarkText(expectedFalseMarkRate)}.`].filter(Boolean),
  }));
}
