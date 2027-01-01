/** The build of the trunk as numbers with their errors, sentences and the points of its chart. */
import { formatDifference, formatPercent, formatValue } from '@panel/lib/dicom-format';
import { differenceWithError, withinText } from './measurement-error';
import { amountText, rangeOf, sourcesOf, unitOf } from './measured-value';
import { measurementText } from './systems';

/** How the parts of the reference slice are coloured. */
export const CLASSES = [
  { id: 'subcutaneousFat', name: 'Fat under the skin', color: '#ffd54f' },
  { id: 'visceralFat', name: 'Fat in the belly', color: '#ff8a65' },
  { id: 'intermuscularFat', name: 'Fat between the muscles', color: '#fff59d' },
  { id: 'muscle', name: 'Muscle', color: '#4db6ac' },
];
/** The areas shown over time, drawn like their classes. */
export const DRAWN_AREAS = { subcutaneousFatCm2: CLASSES[0], visceralFatCm2: CLASSES[1], muscleCm2: CLASSES[3] };
export const colorOfClass = (id) => CLASSES.find((item) => item.id === id).color;

const LISTED = ['subcutaneousFatCm2', 'visceralFatCm2', 'visceralToSubcutaneous', 'intermuscularFatCm2', 'muscleCm2', 'muscleHu', 'circumferenceMm', 'anteroposteriorMm', 'transverseMm', 'bodyAreaCm2'];

/** The values around the level and the volumes over the abdomen: `{ name, value, from }`. */
export function amountRows({ reference: { slab }, totals }) {
  const row = (values) => (name) => ({ name: measurementText(name), value: amountText(values[name], unitOf(name)), from: sourcesOf(values[name]) });
  return { level: LISTED.map(row(slab)), volumes: ['subcutaneousFatMl', 'visceralFatMl', 'bodyMl'].map(row(totals)) };
}

const BASES = { kidneyPoles: 'the lower ends of the kidneys', iliacCrest: 'the top of the pelvis', middleOfRange: 'the middle of the scanned abdomen' };
const POSITIONS = { supine: 'on the back', prone: 'on the front', leftSideDown: 'on the left side', rightSideDown: 'on the right side', unknown: 'in a position the scan does not state' };

/** Where the values were taken and what limits them. */
export function bodyNotes({ reference: { level, levelCertain, basis, slabMm }, position, armsBeside, outlineCut, warnings }) {
  return [
    levelCertain ? `Measured at the middle of ${level}, as the mean over ${formatValue(2 * slabMm)} mm.` : `The level of ${level} is estimated from ${BASES[basis] ?? basis}, because the vertebrae could not be named. Compare with other scans with care.`,
    `The patient lay ${POSITIONS[position] ?? position}.`,
    ...(armsBeside ? ['The arms lie beside the trunk and are left out.'] : []),
    ...(outlineCut ? ['The body reaches beyond the scanned field, so the values marked "at least" are lower bounds.'] : []),
    ...warnings,
  ];
}

/** The lines of the chart along the scan, from the head to the feet. */
export function profileChart({ profile, reference: { zMm } }) {
  const line = (id, field) => ({ name: measurementText(field), color: colorOfClass(id), points: profile.map((step, index) => ({ index, x: profile[0].zMm - step.zMm, y: step[field], isClear: !step.outlineCut })) });
  const counted = profile.filter((step) => step.counted).map((step) => profile[0].zMm - step.zMm);
  return {
    lines: [line('subcutaneousFat', 'subcutaneousFatCm2'), line('visceralFat', 'visceralFatCm2'), line('muscle', 'muscleCm2')],
    bands: counted.length > 0 ? [{ name: 'counted for the volumes', start: counted[0], end: counted.at(-1) }] : [], mark: profile[0].zMm - zMm,
  };
}

/** Weight and height as written down with the scan. */
export const statedFacts = ({ stated: { weightKg, heightM } = {} }) => [['Weight', weightKg && `${formatValue(weightKg)} kg`], ['Height', heightM && `${formatValue(heightM)} m`]].filter(([, value]) => value);

export const statedTexts = (body) => statedFacts(body).map(([name, value]) => `${name}, stated with the scan and not measured: ${value}.`);

/** A difference with its error and its share, and whether it lies within the error. */
function differenceText({ unit, change, uncertainty, percent }, isWithin) {
  const share = percent === null ? '' : ` (${formatPercent(percent)})`;
  return `${differenceWithError(change, unit, rangeOf({ value: change, uncertainty }))}${share}${withinText(isWithin)}`;
}

/** The changes at the level or over the range: `{ name, before, after, change, isWithin, note }`. */
export const bodyChanges = (list) => list.map((item) => {
  const { measure, unit, before, after, beyondMeasurementError, notJudged } = item;
  const isWithin = !notJudged && !beyondMeasurementError;
  return {
    name: measurementText(measure), before: amountText(before, unit), after: amountText(after, unit), isWithin, change: differenceText(item, isWithin),
    note: notJudged ? `Not judged: ${notJudged}.` : '',
  };
});

const MATCHED = { vertebrae: 'the same vertebrae', levelRule: 'the same rule for the level only' };
export const bodyMatchText = ({ matchedBy }) => `Both dates are compared at the same height, by ${MATCHED[matchedBy] ?? matchedBy}.`;

/** Weight, height and body mass index of both dates as written down with the scans; nothing of it is measured in the images. */
export const statedRows = ({ rows }) => {
  const text = (value, unit) => (value === null ? '–' : `${formatValue(value)} ${unit}`);
  return rows.filter(({ source, before, after }) => source !== 'measured' && (before !== null || after !== null))
    .map(({ name, unit, before, after, change }) => ({ id: name, cells: [measurementText(name), text(before, unit), text(after, unit), change === null ? '–' : `${formatDifference(change)} ${unit}`] }));
};

export const bodyFacts = (body) => {
  const { level, volumes } = amountRows(body);
  return [...bodyNotes(body), ...[...level, ...volumes].map(({ name, value }) => `${name}: ${value}.`), ...statedTexts(body)];
};
