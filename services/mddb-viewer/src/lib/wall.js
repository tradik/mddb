/** The layer of muscle and fascia around the abdomen as numbers with their errors, sentences and the points of its chart. */
import { formatPercent, formatValue } from '@panel/lib/dicom-format';
import { amountWithError, basisText, differenceWithError, isSignedMeasure, withError, withinText } from './measurement-error';
import { clarityTexts, heightAxis, nearestTo } from './places';
import { measurementText, systemOf } from './systems';

const PERCENT = 100;
const GUIDELINE_MM = 20;
const UNITS = { cm2: 'cm²', ratio: '' };
const unitText = (unit) => UNITS[unit] ?? unit;

const KINDS = { possibleWallDefect: 'Possible opening in the abdominal wall', possibleGroinProtrusion: 'Possible protrusion in the groin', possibleHiatusProtrusion: 'Possible protrusion above the diaphragm', midlineSeparation: 'Rectus muscles farther apart than the reference' };
const LOCATIONS = {
  midline: 'midline', midlineAboveUmbilicus: 'midline above the umbilicus', midlineAtUmbilicus: 'midline at the umbilicus', midlineBelowUmbilicus: 'midline below the umbilicus',
  lateral: 'side wall', groin: 'groin', oesophagealHiatus: 'opening of the diaphragm for the oesophagus',
};
const kindText = (kind) => KINDS[kind] ?? kind;
const placeText = ({ location, side, level }) => [[side, LOCATIONS[location] ?? location].filter(Boolean).join(' '), level].filter(Boolean).join(', ');

/** "18 ± 3 mm", or a dash. `isSigned` is a difference, which can be below 0. */
export const amountText = (amount, isSigned = undefined) => {
  if (!amount) return '–';
  return amountWithError(formatValue(amount.value), amount.value, unitText(amount.unit), amount.uncertainty, { isSigned });
};

const CONTENTS = { fat: 'fat', softTissue: 'soft tissue', fluid: 'fluid', gas: 'gas' };
function contentsText(contents) {
  const held = Object.entries(CONTENTS).filter(([name]) => contents[name] > 0).map(([name, words]) => `${words} ${formatValue(Math.round(contents[name] * PERCENT))} %`).join(', ');
  return `Holds ${held}, told by density`;
}

/** A place to look at, for the list and for the decision about it. */
export function wallReview(place) {
  const { kind, location, side = '', level = '', reasons, measurements, contents } = place;
  return {
    name: kindText(kind), label: placeText(place), isWithinError: false, slug: `${kind} ${location} ${side} ${level}`.trim(),
    facts: [
      ...reasons, ...Object.entries(measurements).map(([name, value]) => `${measurementText(name)} ${amountText(value, isSignedMeasure({ name, unit: value?.unit }))}`),
      ...(contents ? [contentsText(contents)] : []), ...clarityTexts(place),
    ],
  };
}

const row = (name, amount, isSigned) => ({ name, value: amountText(amount, isSigned), from: amount?.uncertainty ? basisText(amount.uncertainty) : '' });
const notAssessed = (what, reason) => `${what} could not be assessed: ${reason}.`;
const plainEnd = (text = '') => text.replace(/\.$/, '');

const LANDMARKS = [['fromUmbilicusMm', 'umbilicus'], ['fromXiphoidMm', 'lower end of the breastbone']];
/** "45 ± 6 mm above", from a height that is positive towards the head. */
function heightText({ value, uncertainty }) {
  const side = value < 0 ? 'below' : 'above';
  return `${withError(formatValue(Math.abs(value)), 'mm', uncertainty && { plusMinus: uncertainty.plusMinus })} ${side}`;
}
const doubtful = (landmark) => `the place of the ${landmark} is doubtful`;

/** Where in the patient the distance is largest. */
function widestRows(location) {
  if (!location) return [];
  const { level, levelUnknown = '', nearCostalMargin, costalMarginMm } = location;
  const rib = costalMarginMm === null ? 'none seen close by' : `${formatValue(costalMarginMm)} mm away`;
  return [
    { name: 'Level of the largest', value: level || 'not known', from: level ? '' : plainEnd(levelUnknown) },
    ...LANDMARKS.map(([field, landmark]) => {
      const { value, certain, reason = '' } = location[field];
      const name = `Largest, from the ${landmark}`;
      if (value === null) return { name, value: 'not known', from: plainEnd(reason) };
      return { name, value: heightText(location[field]), from: certain ? '' : doubtful(landmark) };
    }),
    { name: 'Rib beside the largest', value: nearCostalMargin ? `near the ribs, ${rib}` : rib, from: 'cartilage without calcium does not show' },
  ];
}

/** A height beside the umbilicus, given in millimetres above it. */
function umbilicusText(at) {
  if (at === 0) return 'At the umbilicus';
  return `${formatValue(Math.abs(at))} mm ${at > 0 ? 'above' : 'below'} the umbilicus`;
}

function standardRow({ fromUmbilicusMm, level, widthMm, certain, reason = '' }) {
  return { name: [umbilicusText(fromUmbilicusMm), level].filter(Boolean).join(', '), value: widthMm ? amountText(widthMm) : 'not measured', from: widthMm && !certain ? doubtful('umbilicus') : plainEnd(reason) };
}

/** Whether a part above the reference is a place to review; an older server does not say. */
const REVIEWED = { true: 'listed for review', false: 'above the reference by no more than the measurement error' };
function wideRow({ topZMm, bottomZMm, topLevel, bottomLevel, lengthMm, widestMm, atLeast, beyondMeasurementError }) {
  const levels = [...new Set([topLevel, bottomLevel])].filter(Boolean).join(' to ') || `Height ${formatValue(Math.round(topZMm))} to ${formatValue(Math.round(bottomZMm))} mm`;
  const length = atLeast ? `at least ${formatValue(lengthMm.value)} mm` : amountText(lengthMm);
  return { name: levels, value: `${length} long, up to ${formatValue(widestMm)} mm wide`, from: [atLeast && 'it goes on where the distance does not show', REVIEWED[beyondMeasurementError]].filter(Boolean).join('; ') };
}

/** What the limit in the chart and the fixed places are; neither is a norm for this patient. */
export function midlineNotes({ midline: { assessable, standardPlaces = [], aboveReference = [] }, options }) {
  const reference = options?.midlineReferenceMm;
  return [
    ...(assessable && reference ? [`${formatValue(reference)} mm is ${reference === GUIDELINE_MM ? 'how the guideline of the European Hernia Society of 2021 defines a rectus diastasis' : 'the limit set for this analysis'}. ${aboveReference.length > 0 && aboveReference.every(({ beyondMeasurementError }) => beyondMeasurementError === undefined) ? 'It is drawn for comparison and lists nothing for review.' : 'A part above it by more than the measurement error is listed for review.'}`] : []),
    ...(assessable && standardPlaces.length > 0 ? ['The fixed places at the umbilicus are a convention for measuring (Beer et al. 2009), no norm.'] : []),
  ];
}

/** The distance of the rectus muscles, the groins and the opening of the diaphragm: `{ title, rows, reason }`. */
export function wallTables({ midline, groin, hiatus, options }) {
  const referenceMm = options?.midlineReferenceMm;
  const thickest = (name, { calibreMm, reason = '' }) => (calibreMm ? row(name, calibreMm) : { name, value: 'not measured', from: plainEnd(reason) });
  const side = (name, value) => [thickest(`${name}, thickest structure`, value), row(`${name}, all structures`, value.volumeMl)];
  const part = (title, { assessable, reason }, rows) => ({ title, reason: assessable ? null : notAssessed(title, plainEnd(reason)), rows: assessable ? rows() : [] });
  const { aboveReference = [], standardPlaces = [] } = midline;
  return [
    part('Distance between the rectus muscles', midline, () => [row('Largest', midline.widest), ...widestRows(midline.widestLocation), { name: 'Usual', value: midline.medianWidthMm === null ? '–' : `${formatValue(midline.medianWidthMm)} mm`, from: '' }]),
    ...(midline.assessable && standardPlaces.length > 0 ? [part('The same distance at fixed places', midline, () => standardPlaces.map(standardRow))] : []),
    ...(midline.assessable && aboveReference.length > 0 ? [part(`Parts wider than ${formatValue(referenceMm)} mm`, midline, () => aboveReference.map(wideRow))] : []),
    part('Groins', groin, () => [...side('Left', groin.left), ...side('Right', groin.right), row('Left less right', groin.asymmetryMl, true)]),
    part('Opening of the diaphragm for the oesophagus', hiatus, () => [row('Gas or fat above it', hiatus.aboveMm), row('Width', hiatus.widthMm)]),
  ];
}

/** A direction as on a clock seen from the feet: 12.5 is "12:30". */
function clockText(clock) {
  const minutes = Math.round(clock * 60);
  return `${((Math.floor(minutes / 60) + 11) % 12) + 1}:${String(minutes % 60).padStart(2, '0')}`;
}

/** What was not looked at, and what limits the rest. It stands on the page whether or not a place is listed. */
export function wallNotes(wall) {
  const { assessedShare, notAssessed: arcs, stomaLike, umbilicus, warnings, limits } = wall;
  return [
    ...midlineNotes(wall),
    `${formatValue(Math.round(assessedShare * PERCENT))} % of the front and the sides of the abdominal wall was looked at.`,
    ...arcs.map(({ fromClock, toClock, fromZMm, toZMm, reason }) => `Not looked at from ${clockText(fromClock)} to ${clockText(toClock)} on a clock seen from the feet, over ${formatValue(Math.round(toZMm - fromZMm))} mm of height: ${plainEnd(reason)}.`),
    ...(umbilicus?.reason ? [`The place of the umbilicus: ${plainEnd(umbilicus.reason)}.`] : []),
    ...(stomaLike.length > 0 ? [`Contents with gas reach the skin through the wall at ${stomaLike.length} ${stomaLike.length === 1 ? 'place' : 'places'}, as at a stoma.`] : []),
    ...[...warnings, ...limits].map((text) => text.replace('in unclearPlaces', 'in the list of places where the wall cannot be followed')),
  ];
}

/** The places where the layer cannot be followed. They are no suggestions. */
export const unclearPlaces = ({ unclearPlaces: list }) => list.map(({ centre, level, clock, widthMm, lengthMm, reason }) => {
  const place = [level, `${clockText(clock)} on a clock seen from the feet`].filter(Boolean).join(', ');
  return { voxel: centre.voxel, text: `${place}: ${formatValue(Math.round(widthMm))} × ${formatValue(Math.round(lengthMm))} mm, ${plainEnd(reason)}` };
});

/** Whether a part of the midline is wider than the reference, listed for review or not. */
export const isMidlineWide = ({ midline: { aboveReference = [] } }) => aboveReference.length > 0;

/** The distance of the rectus muscles over the height as `{ lines, bands, limits }`, or null with fewer than two heights that show it. A gap between two is dashed, and the parts above the reference are shaded, those to review in the colour of a mark. */
export function midlineChart({ midline: { profile, aboveReference = [] }, options }) {
  const seen = profile.flatMap(({ widthMm }, index) => (widthMm === null ? [] : [index]));
  if (seen.length < 2) return null;
  const isAlone = (index) => profile[index - 1]?.widthMm === null || profile[index + 1]?.widthMm === null;
  const alongOf = (zMm) => profile[0].zMm - zMm;
  const end = alongOf(profile[seen.at(-1)].zMm);
  const inside = (along) => Math.min(end, Math.max(0, along));
  const reference = options?.midlineReferenceMm;
  const points = seen.map((index) => {
    const { zMm, widthMm, plusMinusMm } = profile[index];
    const error = plusMinusMm ?? 0;
    return { index, x: alongOf(zMm), y: widthMm, isClear: !isAlone(index), ...(plusMinusMm !== undefined && { low: Math.max(0, widthMm - error), high: widthMm + error }) };
  });
  return {
    lines: [{ name: 'Distance', color: systemOf('wall').color, points }], limits: reference ? [{ start: 0, end, y: reference }] : [],
    bands: aboveReference.map(({ topZMm, bottomZMm, beyondMeasurementError: isMarked = false }) => ({ name: `over ${formatValue(reference)} mm${isMarked ? ', to review' : ''}`, isMarked, start: inside(alongOf(topZMm)), end: inside(alongOf(bottomZMm)) })),
  };
}

/** The part of a voxel that says how high it lies, from the outline of the layer nearest to a height; none where it is not known. */
export function voxelAtHeight({ contour }, volume, zMm) {
  const axis = heightAxis(volume);
  if (!axis || contour.length === 0) return {};
  return { [axis]: nearestTo(contour, zMm).points[0][axis] };
}
/** The height the crosshair is at, from the outline nearest to it. */
export function heightAt({ contour, midline }, volume, voxel) {
  const axis = heightAxis(volume);
  if (!axis || contour.length === 0) return midline.profile[0].zMm;
  return contour.reduce((best, ring) => (Math.abs(ring.points[0][axis] - voxel[axis]) < Math.abs(best.points[0][axis] - voxel[axis]) ? ring : best)).zMm;
}

const changeRow = ({ measurement, unit, before, after, change, changePercent, uncertainty, beyondMeasurementError }) => {
  const isWithin = beyondMeasurementError === false;
  const share = changePercent === null ? '' : ` (${formatPercent(changePercent)})`;
  return {
    id: measurement, isMuted: isWithin,
    cells: [measurementText(measurement), `${formatValue(before)} ${unitText(unit)}`.trim(), `${formatValue(after)} ${unitText(unit)}`.trim(),
      `${differenceWithError(change, unitText(unit), uncertainty ?? undefined)}${share}${withinText(isWithin)}`],
  };
};
const ON_ONE_DATE = { onlyBefore: 'Listed on the earlier date only.', onlyAfter: 'Listed on the later date only.' };

/** What changed between two dates: `{ midline, places }`, each place with a `title`, its `rows` and a `note`. */
export const wallChanges = ({ midline, places }) => ({
  midline: midline ? [changeRow({ ...midline, measurement: 'midlineWidthMm' })] : [],
  places: places.map((place, at) => ({ id: at, title: `${kindText(place.kind)}, ${placeText(place)}`, rows: place.changes.map(changeRow), note: ON_ONE_DATE[place.status] ? `${ON_ONE_DATE[place.status]} The difference may be due to the scan.` : null })),
});
const ALIGNED = { vertebrae: 'the vertebrae', umbilicus: 'the umbilicus' };
export const alignedText = ({ alignedBy }) => `The heights of both dates were matched by ${ALIGNED[alignedBy] ?? alignedBy}.`;

/** What the page of results says in sentences. */
export const wallFacts = (wall) => [
  ...wallTables(wall).flatMap(({ title, rows, reason }) => (reason ? [reason] : rows.map(({ name, value }) => `${title}, ${name.toLowerCase()}: ${value}.`))), ...wallNotes(wall),
];
