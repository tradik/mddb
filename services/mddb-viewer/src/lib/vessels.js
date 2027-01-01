/**
 * The blood vessels as numbers, sentences and points of a chart. Without
 * contrast agent no branch can be followed; that is said as a fact about the
 * scan, and the aorta, the vena cava and calcium are what is left to show.
 */
import { formatDifference, formatPercent, formatValue } from '@panel/lib/dicom-format';
import { amountText, rangeOf, sourcesOf } from './measured-value';
import { changeRange, differenceWithError, rounded, withError, withinText } from './measurement-error';
import { clarityTexts } from './places';

/** The three systems, and what has no name, each in its colour on the images and in 3D. */
export const VESSEL_LOOKS = {
  arterial: { name: 'Arteries', color: '#ff6e6e' }, venous: { name: 'Veins', color: '#82b1ff' }, portal: { name: 'Portal veins', color: '#b388ff' }, unnamed: { name: 'Vessels without a name', color: '#b0bec5' },
};
const PERCENT = 100;
const UNNAMED = 'unnamed';
export const lookOf = (system, name) => VESSEL_LOOKS[name === UNNAMED ? UNNAMED : system] ?? VESSEL_LOOKS.unnamed;

const capitalised = (text) => `${text.charAt(0).toUpperCase()}${text.slice(1)}`;
const wordsOf = (name) => name.replaceAll(/([A-Z])/g, ' $1').toLowerCase();
/** "renalArteryLeft" as "left renal artery". */
export function vesselName(name) {
  if (name === UNNAMED) return 'vessel without a name';
  const [, base, side] = /^(.*?)(Left|Right)?$/.exec(name);
  const words = wordsOf(base);
  return side ? `${side.toLowerCase()} ${words}` : words;
}
const titleOf = (name) => capitalised(vesselName(name));

const KINDS = { narrowing: 'Narrow place', widening: 'Wide place', contrastStop: 'End of the contrast agent', fillingDefect: 'Gap in the contrast agent', heavyCalcium: 'Much calcium' };
const MEASURES = {
  diameterPercent: ['Narrowing of the diameter', '%'], narrowingPercent: ['Narrowing of the diameter', '%'], wideningRatio: ['Against the vessel beside it', 'times'], calibreMm: ['Diameter', 'mm'], calciumShare: ['Part of the wall with calcium', '%'], volumeMm3: ['Volume', 'mm³'], calciumMm3: ['Calcium', 'mm³'],
  originMm: ['Diameter at its beginning', 'mm'], typicalMm: ['Usual diameter', 'mm'], equivalentMm: ['Diameter', 'mm'],
};
const UNITS = { mm3: 'mm³', ratio: 'times' };
const measureText = (measurement) => MEASURES[measurement]?.[0] ?? capitalised(wordsOf(measurement));
const unitOf = ({ measurement, unit }) => UNITS[unit] ?? (unit || (MEASURES[measurement]?.[1] ?? ''));

/** A share as percent, with its error. */
function inPercent({ value, uncertainty, ...rest }) {
  return { ...rest, value: Math.round(value * PERCENT), uncertainty: { ...uncertainty, low: uncertainty.low * PERCENT, high: uncertainty.high * PERCENT } };
}
function limitText({ measurement, value, threshold, unit: given }) {
  if (measurement === 'calciumShare') return `${amountText(inPercent(value), '%')}, listed from ${formatValue(threshold * PERCENT)} %`;
  const unit = unitOf({ measurement, unit: given });
  return `${amountText(value, unit)}, listed from ${formatValue(threshold)} ${unit}`;
}

/** A place to look at, for the list and for the decision about it. */
export function vesselReview(place) {
  const { kind, name, distanceMm, comparison, beyondMeasurementError, reasons, measurement } = place;
  return {
    name: KINDS[kind] ?? capitalised(wordsOf(kind)), label: `${vesselName(name)}, ${formatValue(Math.round(distanceMm))} mm from its beginning`, isWithinError: !beyondMeasurementError, slug: kind,
    facts: [
      ...reasons, `${measureText(measurement)} ${limitText(place)}`, ...(comparison ? [`The vessel before and behind it measures ${amountText(comparison, 'mm')}`] : []),
      ...(beyondMeasurementError ? [] : ['The limit lies within the measurement error']), ...clarityTexts(place),
    ],
  };
}

const NO_CONTRAST = 'No contrast agent: branches cannot be followed. This scan shows the aorta, the iliac arteries where they begin, the course of the vena cava and calcium.';
/** What the blood holds and what could be followed. It stands on top, with or without branches. */
export const contrastTexts = ({ contrast: { state, statement }, treeStatement }) => [...(state === 'none' ? [NO_CONTRAST] : []), statement, ...(treeStatement.includes(statement) ? [treeStatement.replace(statement, '').trim()] : [treeStatement])];

/** How far each system was followed; one sentence where none was. */
export const coverageTexts = ({ treeAvailable, systems }) => (treeAvailable ? systems.map(({ system, coverage }) => `${lookOf(system).name}: ${coverage.statement}`) : []);

/** Parts that are there and could not be measured. */
export const unresolvedPlaces = ({ systems }) => systems.flatMap(({ coverage }) => coverage.unresolved.map(({ name, centre, lengthMm, statement }) => ({ voxel: centre.voxel, text: `${titleOf(name)}, ${formatValue(Math.round(lengthMm))} mm: ${statement}` })));

const REGIONS = { aorticBranchOrigins: 'where branches leave the aorta', leftIliacCourse: 'course of the left iliac artery', rightIliacCourse: 'course of the right iliac artery', elsewhere: 'where no vessel is known to run' };
/** Deposits of calcium; one off the known course of a vessel can be something else. */
export const calciumPlaces = ({ calcium: { spots } }) => spots.map(({ region, expectedCourse, centre, volumeMm3, maxHu }) => ({
  voxel: centre.voxel, text: `${capitalised(REGIONS[region] ?? vesselName(region))}: ${formatValue(rounded(volumeMm3))} mm³, up to ${formatValue(Math.round(maxHu))} HU${expectedCourse ? '' : ', can be something else and is not counted'}`,
}));

/** The segments that have a course: `{ id, system, name, title, stations }`; `id` is unique over the systems. */
export const segmentsOf = ({ systems }) => systems.flatMap(({ system, segments }) => segments.filter(({ stations }) => stations.length > 1).map((segment) => ({ ...segment, id: `${system} ${segment.id}`, system, title: titleOf(segment.name) })));

export const VESSEL_HEADS = ['Vessel', 'Followed', 'At its beginning', 'Usual diameter', 'Narrowest place', 'Widest place', 'Calcium'];
/** The named vessels: `{ id, cells, note, segment }`. */
export const vesselRows = ({ systems }) => systems.flatMap(({ system, vessels }) => vessels.map(({ name, basis, segments, lengthMm, originMm, typicalMm, narrowest, widest, calciumMm3 }) => ({
  id: `${system} ${segments[0]}`, segment: `${system} ${segments[0]}`, note: basis,
  cells: [titleOf(name), amountText(lengthMm, 'mm'), originMm ? amountText(originMm, 'mm') : 'not measured', typicalMm ? amountText(typicalMm, 'mm') : 'not measured',
    narrowest ? `${amountText(narrowest.diameterMm, 'mm')}, ${withError(formatValue(narrowest.diameterPercent.value), '%', rangeOf(narrowest.diameterPercent))} narrower` : '–', widest ? `${amountText(widest.diameterMm, 'mm')}, ${amountText(widest.ratio, 'times')}` : '–', amountText(calciumMm3, 'mm³')],
})));

const PAIRS = { iliacArtery: 'Iliac arteries', renalArtery: 'Renal arteries', renalVein: 'Renal veins' };
export const PAIR_HEADS = ['Both sides', 'Left', 'Right', 'Difference'];
export const pairRows = ({ pairs }) => pairs.map(({ name, leftMm, rightMm, difference }) => ({ id: name, isMuted: !difference.beyondMeasurementError, cells: [PAIRS[name] ?? titleOf(name), amountText(leftMm, 'mm'), amountText(rightMm, 'mm'), changedText(difference, 'mm')] }));

/** The blood and the large vessels: `{ name, value, from }`. The first station of a trunk stands for none: its range does. */
export function bloodRows({ contrast: { aortaHu, venaCavaHu, portalHu, softTissueHu }, venaCava, calcium }) {
  const row = (name, amount, unit) => ({ name, value: amount ? amountText(amount, unit) : 'not measured', from: sourcesOf(amount) });
  const widths = (venaCava?.stations ?? []).map(({ equivalentMm }) => equivalentMm).toSorted((a, b) => a.value - b.value);
  return [
    row('Density of the blood in the aorta', aortaHu, 'HU'), row('Density of the blood in the vena cava', venaCavaHu, 'HU'), row('Density of the blood in the portal vein', portalHu, 'HU'),
    { name: 'Soft tissue beside them', value: `${formatValue(softTissueHu)} HU`, from: '' },
    ...(widths.length > 0 ? [{ name: `Vena cava, narrowest to widest${venaCava.approximate ? ', approximate' : ''}`, value: `${amountText(widths[0], 'mm')} to ${amountText(widths.at(-1), 'mm')}`, from: sourcesOf(widths[0]) }] : []),
    { ...row('Calcium in the walls beside the aorta', calcium.volumeMm3, 'mm³'), from: `from ${formatValue(Math.round(calcium.thresholdHu))} HU` },
  ];
}

const DISTURBED = { branch: 'a branch leaves here', vesselBeside: 'another vessel touches it', metal: 'metal close by', heartMotion: 'the heart moves here', edgeUnclear: 'the edge does not show clearly', contrastStop: 'the contrast agent begins or stops here', denseBeside: 'something dense touches it' };
const isMeasured = ({ disturbed, belowResolution }) => !disturbed && !belowResolution;
/** The diameter along a segment, with the smallest one the scan can measure as a line across: `{ lines, limits }`. */
export function vesselChart({ smallestCalibreMm }, { system, name, stations }) {
  const points = stations.map((station, index) => ({ index, x: station.distanceMm, y: station.equivalentMm.value, low: station.equivalentMm.uncertainty.low, high: station.equivalentMm.uncertainty.high, isClear: isMeasured(station) }));
  return { lines: [{ name: 'Diameter', color: lookOf(system, name).color, points }], limits: [{ start: 0, end: points.at(-1).x, y: smallestCalibreMm }] };
}
export function vesselStationText({ distanceMm, equivalentMm, disturbed, belowResolution }) {
  return [`${formatValue(Math.round(distanceMm))} mm from its beginning: ${amountText(equivalentMm, 'mm')}`, disturbed && (DISTURBED[disturbed] ?? wordsOf(disturbed)), belowResolution && 'below what this scan can measure'].filter(Boolean).join(', ');
}

const ENDS = {
  tapered: 'It gets thinner than the scan shows.', leftScan: 'It leaves the scan.', reachedOrgan: 'It reaches an organ.', lostInBone: 'It is lost beside bone.', lostInDense: 'It is lost beside something of the same density.', contrastStop: 'The contrast agent stops there.', unclear: 'What it does there is not clear.',
};
/** What a segment is taken for, and how it ends. */
export const segmentTexts = ({ basis, end, gapMm }) => [basis, ...(gapMm ? [`${formatValue(rounded(gapMm))} mm before it hold no contrast agent; they are drawn with gaps.`] : []), ...(end ? [`End: ${ENDS[end] ?? wordsOf(end)}`] : [])];

export const vesselNotes = ({ variants, warnings, limits }) => [...variants, ...warnings, ...limits];

/** One vessel as a line, its values named by the heads of the table. */
function vesselLine({ cells: [name, ...values] }) {
  const named = values.map((value, at) => `${VESSEL_HEADS[at + 1].toLowerCase()} ${value}`).join(', ');
  return `${name}: ${named}.`;
}

/** Everything measured, as sentences for the text of the results. */
export const vesselFacts = (data) => [
  ...contrastTexts(data), ...coverageTexts(data), ...bloodRows(data).map(({ name, value }) => `${name}: ${value}.`),
  ...vesselRows(data).map((row) => vesselLine(row)),
  ...pairRows(data).map(({ cells: [name, left, right, change] }) => `${name}: left ${left}, right ${right}, difference ${change}.`),
  ...[...unresolvedPlaces(data), ...calciumPlaces(data)].map(({ text }) => text), ...vesselNotes(data),
];

function changedText(change, unit) {
  const share = typeof change.percent === 'number' && change.percent !== 0 ? ` (${formatPercent(change.percent)})` : '';
  return `${differenceWithError(rounded(change.change), unit, rangeOf({ value: change.change, uncertainty: change.uncertainty }))}${share}${withinText(!change.notJudged && !change.beyondMeasurementError)}`;
}
function changeRow({ vessel, measurement, unit: given, values, perYear, marked }) {
  const unit = unitOf({ measurement, unit: given });
  return {
    id: `${vessel} ${measurement}`, isMarked: marked, isMuted: !values.notJudged && !values.beyondMeasurementError, note: values.notJudged ? `Not judged: ${values.notJudged}.` : '',
    cells: [measureText(measurement), amountText(values.before, unit), amountText(values.after, unit), changedText(values, unit), perYear ? `${formatDifference(perYear.perYear)} ${unit} (${changeRange(perYear)})` : '–'],
  };
}
const sentenceList = (names) => names.map(vesselName).join(', ');
/** What changed between two dates: `{ vessels: [{ name, rows }], calcium, texts }`. A vessel on one date only is no change by itself. */
export function vesselChanges({ phase, vessels, calcium, onlyBefore, onlyAfter, warnings }) {
  return {
    vessels: vessels.map(({ name, changes }) => ({ name: titleOf(name), rows: changes.map(changeRow) })).filter(({ rows }) => rows.length > 0), calcium: [changeRow(calcium)],
    texts: [
      ...(phase === 'none' ? ['Neither scan holds contrast agent, so only calcium is compared.'] : []), ...(onlyBefore.length > 0 ? [`Followed on the earlier date only: ${sentenceList(onlyBefore)}.`] : []), ...(onlyAfter.length > 0 ? [`Followed on the later date only: ${sentenceList(onlyAfter)}.`] : []),
      ...(onlyBefore.length + onlyAfter.length > 0 ? ['A vessel followed on one date only may be due to the contrast agent of that scan.'] : []), ...warnings,
    ],
  };
}
