/**
 * What was found of the appendix, as sentences, numbers with their errors and
 * the points of a chart. The server says whether a tube was found and never
 * whether it is healthy, and neither does anything here.
 */
import { formatValue } from '@panel/lib/dicom-format';
import { bodyChanges } from './body';
import { amountText, measureTexts, sourcesOf } from './measured-value';
import { checkTexts, clarityTexts, coveredTexts, unsaidWarnings } from './places';
import { systemOf } from './systems';

const PERCENT = 100;
const KINDS = { possibleAppendicolith: 'Dense object, possibly an appendicolith', largeDiameter: 'Diameter from the limit you set on', fatDensityRaised: 'Denser fat around it', possibleFreeFluid: 'Possible free fluid' };
const CONTENTS = { gas: 'gas', fluid: 'fluid', dense: 'something dense', softTissueOrCollapsed: 'soft tissue, or no open lumen' };
const SHARES = { gasShare: 'gas', fluidShare: 'fluid', denseShare: 'something dense', softTissueOrCollapsedShare: 'soft tissue or no open lumen' };
const POSITIONS = { retrocaecal: 'behind the caecum', subcaecal: 'below the caecum', pelvic: 'down into the pelvis' };
const NO_WALL = { noLumenSeen: 'no open lumen shows', thinnerThanTheScanResolves: 'thinner than this scan can show', noFatOutside: 'no fat lies outside it' };

const hasTube = ({ lengthMm }) => lengthMm !== null;

/** A place to look at, for the list and for the decision about it. */
export const appendixReview = (place) => ({
  name: KINDS[place.kind] ?? place.kind, label: 'appendix', isWithinError: false, slug: place.kind,
  facts: [...place.reasons, ...measureTexts(place.measurements), ...clarityTexts(place)],
});

/** What was found, and why the scan allows no better answer. It goes before everything else. */
export const appendixStatement = ({ statement, reasons }) => [statement, ...reasons.map(({ text }) => text)];

/** The tube in numbers: `{ name, value, from }`; none without one. */
export function appendixRows(appendix) {
  if (!hasTube(appendix)) return [];
  const { largestDiameterMm, lengthMm, wall, fat } = appendix;
  const row = (name, amount, unit, missing = 'not measured') => ({ name, value: amount ? amountText(amount, unit) : missing, from: sourcesOf(amount) });
  return [
    row('Largest outer diameter', largestDiameterMm, 'mm'), row('Length that was followed', lengthMm, 'mm'), row('Thickness of the wall', wall.thicknessMm, 'mm', `not measured, ${NO_WALL[wall.reason] ?? wall.reason}`),
    row('Fat around it', fat.aroundHu, 'HU'), row('Fat elsewhere in the scan', fat.referenceHu, 'HU'), row('Fat around it less fat elsewhere', fat.differenceHu, 'HU', fat.reason && `not measured, ${fat.reason}`),
  ];
}

/** What the tube holds, where it runs and what lies beside it. */
export function appendixTexts(appendix) {
  if (!hasTube(appendix)) return [];
  const { content, position: { name, reason }, freeFluid, checks } = appendix;
  const shares = Object.entries(SHARES).filter(([key]) => content[key] > 0).map(([key, words]) => `${words} ${formatValue(Math.round(content[key] * PERCENT))} %`);
  return [
    ...(shares.length > 0 ? [`Along its length it holds: ${shares.join(', ')}.`] : []),
    name ? `It runs ${POSITIONS[name] ?? name}.` : `Its position is not given: ${reason}.`, freeFluid.statement,
    `${checks.filter(({ passed }) => passed).length} of ${checks.length} checks were passed. That says how much the tube looks like an appendix and is no probability.`, ...checkTexts(checks),
  ];
}

/** Places that are information: where the tube begins and ends, what is dense in it, and fluid near it. */
export function appendixPlaces({ caecum, base, tip, largestAt, denseContent, freeFluid: { pockets } }) {
  const named = [['Lowest part of the caecum', caecum?.lowest], ['Beginning of the tube', base], ['End of the tube, as far as it was followed', tip], ['Where it is widest', largestAt]];
  return [
    ...named.filter(([, place]) => place).map(([text, { voxel }]) => ({ text, voxel })),
    ...denseContent.map(({ centre, alongMm, diametersMm: [longest], meanHu }) => ({ voxel: centre.voxel, text: `Dense content ${formatValue(Math.round(alongMm))} mm from the caecum: ${amountText(longest, 'mm')}, mean ${amountText(meanHu, 'HU')}` })),
    ...pockets.map(({ centre, volumeMl, meanHu, distanceMm }) => ({ voxel: centre.voxel, text: `Fluid without a wall, ${formatValue(Math.round(distanceMm))} mm from the tube: ${amountText(volumeMl, 'ml')}, mean ${amountText(meanHu, 'HU')}` })),
  ];
}

export const appendixNotes = (appendix) => [...coveredTexts(appendix), ...unsaidWarnings(appendix), ...appendix.limits];

/** The outer diameter along the tube; a point after a stretch without one is not clear. */
export function diameterPoints({ centreline }) {
  return centreline.flatMap(({ alongMm, diameterMm }, index) => (diameterMm ? [{ index, x: alongMm, y: diameterMm.value, low: diameterMm.uncertainty.low, high: diameterMm.uncertainty.high, isClear: Boolean(centreline[index - 1]?.diameterMm ?? index === 0) }] : []));
}
export const appendixChart = (appendix) => [{ name: 'Outer diameter', color: systemOf('appendix').color, points: diameterPoints(appendix) }];
export function crossSectionText({ alongMm, diameterMm, wallMm, content }) {
  const wall = wallMm === null ? '' : `, wall ${formatValue(wallMm)} mm`;
  return `${formatValue(Math.round(alongMm))} mm from the caecum: ${amountText(diameterMm, 'mm')}${wall}, holds ${CONTENTS[content] ?? content}`;
}

const FOUND = {
  both: 'A tube that may be the appendix was found on both dates.', neither: 'No tube was found on either date.',
  onlyBefore: 'A tube was found on the earlier date only. The scan can be the reason for that.', onlyAfter: 'A tube was found on the later date only. The scan can be the reason for that.',
};
/** What changed between two dates: `{ statement, rows, texts }`. */
export function appendixChanges({ status, largestDiameterMm, lengthMm, wallMm, fatDifferenceHu, possibleAppendicoliths: { before, after }, warnings, limits }) {
  const measured = [['largestDiameterMm', 'mm', largestDiameterMm], ['appendixLengthMm', 'mm', lengthMm], ['wallThicknessMm', 'mm', wallMm], ['fatDifferenceHu', 'HU', fatDifferenceHu]];
  return {
    statement: FOUND[status] ?? status, rows: bodyChanges(measured.filter(([, , change]) => change).map(([measure, unit, change]) => ({ ...change, measure, unit }))),
    texts: [`Dense objects that may be appendicoliths: ${before} on the earlier date, ${after} on the later one.`, ...warnings, ...limits],
  };
}

/** What the page of results says in sentences. */
export const appendixFacts = (appendix) => [
  ...appendixStatement(appendix), ...appendixRows(appendix).map(({ name, value }) => `${name}: ${value}.`), ...appendixTexts(appendix), ...appendixNotes(appendix),
];
