/** What the bowel holds and the parts of it that could be followed, as numbers with their errors, sentences and the points of a chart. */
import { formatValue } from '@panel/lib/dicom-format';
import { bodyChanges } from './body';
import { amountText, unitOf } from './measured-value';
import { clarityTexts } from './places';
import { measurementText } from './systems';

const PERCENT = 100;
/** The classes of the parts and how each is drawn. */
export const BOWEL_CLASSES = [
  { id: 'largeBowelLike', name: 'Like large bowel', color: '#ffab91' }, { id: 'smallBowelLike', name: 'Like small bowel', color: '#aed581' }, { id: 'stomachLike', name: 'Like the stomach', color: '#ffe082' },
  { id: 'rectumLike', name: 'Like the rectum', color: '#b39ddb' }, { id: 'undetermined', name: 'Class not clear', color: '#b0bec5' },
];
export const bowelClass = (id) => BOWEL_CLASSES.find((item) => item.id === id) ?? BOWEL_CLASSES.at(-1);
const classText = (id) => bowelClass(id).name.toLowerCase();

const KINDS = {
  wideCalibre: 'Wide lumen', calibreChange: 'Abrupt change of the calibre', gasFluidLevels: 'Gas-fluid levels', gasOutsideBowel: 'Gas that may lie outside bowel', outpouchings: 'Outpouchings',
  wallThickness: 'Thick wall', fatDensityRaised: 'Dense fat around the bowel',
};
const QUADRANTS = { upperLeft: 'upper left', upperRight: 'upper right', lowerLeft: 'lower left', lowerRight: 'lower right', upper: 'upper half', lower: 'lower half', left: 'left half', right: 'right half' };
const LOCATIONS = { nonDependentWall: 'under the upper wall of the abdomen', underDiaphragm: 'under the diaphragm', aroundLiver: 'around the liver', retroperitoneum: 'behind the abdominal cavity', bowelWall: 'in the wall of bowel', betweenLoops: 'between loops' };
const quadrantText = (id) => QUADRANTS[id] ?? id;

const share = (value) => `${formatValue(Math.round(value * PERCENT))} %`;

/** What a measurement was compared with: ", compared with 3 cm (the rest of the part)". */
function comparisonText({ value, unit: given, basis }) {
  const unit = given && ` ${given}`;
  return `, compared with ${formatValue(value)}${unit} (${basis})`;
}

/** A place to look at, for the list and for the decision about it. */
export function bowelReview(place) {
  const { kind, class: type = '', quadrant, location, measurements, comparedWith, reasons } = place;
  const comparisonOf = (name) => (name === comparedWith.measurement ? comparisonText(comparedWith) : '');
  return {
    name: KINDS[kind] ?? kind, isWithinError: false, slug: `${kind} ${comparedWith.measurement} ${quadrant} ${type}`.trim(),
    label: [quadrantText(quadrant), LOCATIONS[location] ?? location, type && classText(type)].filter(Boolean).join(', '),
    facts: [
      ...reasons,
      ...Object.entries(measurements).map(([name, value]) => `${measurementText(name)} ${amountText(value, unitOf(name))}${comparisonOf(name)}`),
      ...clarityTexts(place),
    ],
  };
}

/** How much of the bowel the result is about. It goes before everything else. */
export const coverageTexts = ({ coverage: { tracedShare, statement }, outpouchingsAssessed }) => [
  `Followed: ${share(tracedShare.value)} of what may be bowel, at most ${share(tracedShare.uncertainty.high)}. ${statement}`,
  `Outpouchings were looked for in ${share(outpouchingsAssessed)} of the length of the parts like large bowel.`,
];

const CONTENTS = { gasMl: 'Gas', fluidMl: 'Fluid below gas', denseMl: 'Stool and contrast agent' };
export const CONTENT_HEADS = ['Where', ...Object.values(CONTENTS)];
export const contentRows = ({ contents, regions }) => [{ region: 'Whole abdomen', ...contents }, ...regions].map((entry) => ({ id: entry.region, cells: [quadrantText(entry.region), ...Object.keys(CONTENTS).map((name) => amountText(entry[name], 'ml'))] }));

export const SEGMENT_HEADS = ['Part', 'Where', 'Length', 'Widest', 'Usual', 'Wall'];
const NO_WALL = { notDistended: 'not wide enough', noFatOutside: 'no fat outside', stoolBesideTheWall: 'stool beside it', thinnerThanTheScanResolves: 'too thin for this scan' };
/** The parts that were followed, with the class each looks like. */
export const segmentRows = ({ segments }) => segments.map(({ id, class: type, quadrant, lengthMm, maxCalibreMm, medianCalibreMm, wall }) => ({
  id, cells: [`${id}, ${classText(type)}`, quadrantText(quadrant), amountText(lengthMm, 'mm'), amountText(maxCalibreMm, 'mm'), amountText(medianCalibreMm, 'mm'), wall.thicknessMm ? amountText(wall.thicknessMm, 'mm') : (NO_WALL[wall.reason] ?? '–')],
}));

/** The calibre along a part; dashed where the section does not show the whole lumen. */
export const calibreChart = ({ class: type, centreline }) => [{
  name: 'Calibre', color: bowelClass(type).color, points: centreline.map(({ alongMm, calibreMm: { value, uncertainty: { low, high } }, wholeLumen }, index) => ({ index, x: alongMm, y: value, low, high, isClear: wholeLumen })),
}];
export function stationText({ alongMm, calibreMm, wholeLumen, wallMm }) {
  const wall = wallMm === null ? '' : `, wall ${formatValue(wallMm)} mm`;
  return `${Math.round(alongMm)} mm along the part: ${amountText(calibreMm, 'mm')}${wholeLumen ? '' : ', not the whole lumen'}${wall}`;
}
/** The cross-section of a part that lies nearest to the crosshair. */
export function nearestSection({ centreline }, voxel, { slice, row, column }) {
  const away = ({ place: { voxel: at } }) => Math.hypot((at.slice - voxel.slice) * slice, (at.row - voxel.row) * row, (at.column - voxel.column) * column);
  return centreline.reduce((best, section) => (away(section) < away(best) ? section : best));
}

/** Places that are information and no suggestions: `{ title, places }` with a voxel each. */
export function neutralPlaces({ gasUnclear, stomaLike, levels }) {
  return [
    { title: 'Gas without a visible wall, round like a loop', places: gasUnclear.map(({ quadrant, volumeMl, reason, centre }) => ({ text: `${quadrantText(quadrant)}, ${amountText(volumeMl, 'ml')}: ${reason}`, voxel: centre.voxel })) },
    { title: 'Contents with gas that reach the skin, as at a stoma', places: stomaLike.map((place, at) => ({ text: `Place ${at + 1}`, voxel: place.voxel })) },
    { title: 'Borders between gas and fluid', places: levels.map(({ quadrant, class: type, widthMm, fluidMl, centre }) => ({ text: `${quadrantText(quadrant)}, ${classText(type)}: ${amountText(widthMm, 'mm')} wide, fluid ${amountText(fluidMl, 'ml')}`, voxel: centre.voxel })) },
  ].filter(({ places }) => places.length > 0);
}

const GRAVITY = { patientPosition: 'from the position stated with the scan', pictureOrientation: 'from the lower side of the pictures', assumedSupine: 'taken as lying on the back, because the scan does not state it' };
/** Where fluid collects: an arrow seen from the feet, and what that rests on. */
export const gravityOf = ({ gravity: [x, y], gravityBasis }) => ({ x, y, text: `Fluid collects in the direction of the arrow, ${GRAVITY[gravityBasis] ?? gravityBasis}.` });

export const HOURLY_NOTE = 'What the bowel holds, how wide it is and the borders between gas and fluid differ from hour to hour.';
export const bowelNotes = ({ warnings, limits }) => [HOURLY_NOTE, ...warnings, ...limits];

const ON_ONE_DATE = { onlyBefore: 'on the earlier date only', onlyAfter: 'on the later date only' };
/** What changed between two dates: rows as those of the trunk, and sentences for what one date shows alone. */
export function bowelChanges({ contents, levels, gasOutsideBowelMl, widest, outpouchings, calibreChanges }) {
  const named = (measure, unit, change) => ({ ...change, measure, unit });
  const alone = (what, { status }) => `${what}: found ${ON_ONE_DATE[status]}. The difference may be due to the content of the bowel or to the scan.`;
  const isAlone = ({ status }) => Object.hasOwn(ON_ONE_DATE, status);
  return {
    hourly: bodyChanges([
      ...Object.entries(CONTENTS).map(([name, words]) => named(words, 'ml', contents[name])), named('Borders between gas and fluid', '', levels), named('Gas that may lie outside bowel', 'ml', gasOutsideBowelMl),
      ...widest.filter(({ calibreMm }) => calibreMm).map(({ class: type, calibreMm }) => named(`Widest calibre, ${classText(type)}`, 'mm', calibreMm)),
    ]),
    lasting: bodyChanges([
      ...outpouchings.map(({ quadrant, count }) => named(`Outpouchings, ${quadrantText(quadrant)}`, '', count)),
      ...calibreChanges.filter(({ calibreRatio }) => calibreRatio).map(({ calibreRatio }, at) => named(`Abrupt change of the calibre ${at + 1}, wide over narrow side`, '', calibreRatio)),
    ]),
    alone: [...widest.filter(isAlone).map((item) => alone(`Part ${classText(item.class)}`, item)), ...calibreChanges.filter(isAlone).map((item) => alone('Abrupt change of the calibre', item))],
  };
}

/** What the page of results says in sentences. */
export const bowelFacts = (bowel) => [
  ...coverageTexts(bowel), ...contentRows(bowel).slice(0, 1).flatMap(({ cells: [, ...values] }) => values.map((value, at) => `${CONTENT_HEADS[at + 1]}: ${value}.`)),
  ...segmentRows(bowel).map(({ cells: [name, where, length, widest] }) => `Part ${name}, ${where}: length ${length}, widest ${widest}.`), ...bowelNotes(bowel),
];
