/**
 * Dense foci at the attachments of tendons around the pelvis, and the muscle
 * that bends the hip on both sides. CT shows calcium and bone there; it does
 * not show tears or inflammation of a tendon.
 */
import { formatPercent, formatValue } from '@panel/lib/dicom-format';
import { bodyChanges } from './body';
import { amountText, measureTexts } from './measured-value';
import { withinText } from './measurement-error';
import { clarityTexts, coveredTexts, unsaidWarnings } from './places';

const SITES = {
  iliacCrest: 'iliac crest', anteriorSuperiorIliacSpine: 'anterior superior iliac spine', anteriorInferiorIliacSpine: 'anterior inferior iliac spine', ischialTuberosity: 'ischial tuberosity',
  greaterTrochanter: 'greater trochanter', lesserTrochanter: 'lesser trochanter', pubicSymphysis: 'pubic symphysis', iliopsoasTendon: 'iliopsoas tendon',
};
/** What a dense focus may be. The last two are listed and not suggested for review. */
export const FOCUS_KINDS = {
  possibleTendonCalcification: { name: 'Possible calcium in a tendon', color: '#ffb74d' }, continuousWithBone: { name: 'Outgrowth of the bone, or calcium that touches it', color: '#ffe0b2' },
  mayBeVascular: { name: 'May belong to a vessel', color: '#90a4ae' }, possiblePhlebolith: { name: 'May be a vein stone', color: '#90a4ae' },
};
const kindText = (kind) => FOCUS_KINDS[kind]?.name ?? kind;
const capitalised = (text) => `${text.charAt(0).toUpperCase()}${text.slice(1)}`;
/** "right iliac crest"; what lies in the middle has no side. */
export function siteText({ site, side }) {
  const name = SITES[site] ?? site;
  return side === 'middle' ? name : `${side} ${name}`;
}

/** A place to look at, for the list and for the decision about it. */
export const enthesisReview = (place) => ({
  name: kindText(place.kind), label: siteText(place), isWithinError: false, slug: `${place.kind} ${place.side} ${place.site}`,
  facts: [...place.reasons, ...measureTexts(place.measurements), ...clarityTexts(place)],
});

export const enthesesStatement = ({ statement, reasons }) => [statement, ...reasons.map(({ text }) => text)];

export const FOCUS_HEADS = ['Focus', 'May be', 'Longest', 'Volume', 'Mean density', 'To the bone'];
/** The dense foci near the attachments, those to review first, as the server orders them. */
export const focusRows = ({ foci }) => foci.map((focus, at) => {
  const { kind, diametersMm: [longest], volumeMm3, meanHu, distanceToBoneMm, centre } = focus;
  return { id: at, voxel: centre.voxel, cells: [`${at + 1}, ${siteText(focus)}`, kindText(kind).toLowerCase(), amountText(longest, 'mm'), amountText(volumeMm3, 'mm³'), amountText(meanHu, 'HU'), kind === 'continuousWithBone' ? 'touches it' : amountText(distanceToBoneMm, 'mm')] };
});

export const SITE_HEADS = ['Attachment', 'Looked at', 'Foci'];
export const siteRows = ({ sites }) => sites.map(({ name, side, assessed, reason, place, foci }) => ({
  id: `${name} ${side}`, isMuted: !assessed, voxel: place?.voxel, cells: [capitalised(siteText({ site: name, side })), assessed ? 'yes' : `not assessed, ${reason}`, assessed ? String(foci) : '–'],
}));

export const MUSCLE_HEADS = ['Iliopsoas muscle', 'Right', 'Left', 'Left less right'];
function differenceText(difference, unit) {
  if (!difference) return '–';
  return `${amountText(difference, unit, true)} (${formatPercent(difference.percent)})${withinText(!difference.beyondMeasurementError)}`;
}
export const muscleRows = ({ iliopsoas: { right, left, areaDifferenceCm2, densityDifferenceHu } }) => [
  { id: 'area', isMuted: !areaDifferenceCm2?.beyondMeasurementError, cells: ['Cross-section', amountText(right.areaCm2, 'cm²'), amountText(left.areaCm2, 'cm²'), differenceText(areaDifferenceCm2, 'cm²')] },
  { id: 'density', isMuted: !densityDifferenceHu?.beyondMeasurementError, cells: ['Mean density', amountText(right.meanHu, 'HU'), amountText(left.meanHu, 'HU'), differenceText(densityDifferenceHu, 'HU')] },
];
/** Where the muscles were measured, or why one was not. */
export const muscleTexts = ({ iliopsoas: { level, right, left } }) => [
  ...(level ? [`Measured ${level}.`] : []), ...[['right', right], ['left', left]].filter(([, { reason }]) => reason).map(([side, { reason }]) => `The ${side} muscle was not measured: ${reason}.`),
];

export const enthesesNotes = (entheses) => [
  `Something counts as dense here from ${formatValue(Math.round(entheses.thresholdHu))} HU.`,
  ...(entheses.denseObjectsBesideGas > 0 ? [`Left out as contents of the bowel, because gas lies beside them: ${entheses.denseObjectsBesideGas}.`] : []),
  ...coveredTexts(entheses), ...unsaidWarnings(entheses), ...entheses.limits,
];

const ON_ONE_DATE = {
  onlyBefore: 'found on the earlier date only. The scan can be the reason for that.', onlyAfter: 'found on the later date only. The scan can be the reason for that.',
  notComparable: 'not compared, because the attachment was not looked at on the other date.',
};
const changesOf = (list) => bodyChanges(list.filter(([, , change]) => change).map(([measure, unit, change]) => ({ ...change, measure, unit })));
/** What changed between two dates: `{ foci: [{ id, title, rows, note }], muscles, texts }`. */
export function enthesesChanges({ foci, iliopsoas, warnings, limits }) {
  return {
    foci: foci.map((focus, at) => ({ id: at, title: `Dense focus, ${siteText(focus)}`, note: ON_ONE_DATE[focus.status], rows: changesOf([['longestMm', 'mm', focus.longestMm], ['volumeMm3', 'mm³', focus.volumeMm3]]) })),
    muscles: changesOf([
      ['Cross-section, right', 'cm²', iliopsoas.rightAreaCm2], ['Cross-section, left', 'cm²', iliopsoas.leftAreaCm2], ['Mean density, right', 'HU', iliopsoas.rightMeanHu], ['Mean density, left', 'HU', iliopsoas.leftMeanHu],
    ]),
    texts: [...warnings, ...limits],
  };
}

/** What the page of results says in sentences. */
export const enthesesFacts = (entheses) => [
  ...enthesesStatement(entheses),
  ...focusRows(entheses).map(({ cells: [name, kind, longest, volume, density, bone] }) => `Dense focus ${name}: ${kind}, longest ${longest}, volume ${volume}, mean density ${density}, to the bone ${bone}.`),
  ...siteRows(entheses).filter(({ isMuted }) => isMuted).map(({ cells: [name, state] }) => `${name}: ${state}.`),
  ...muscleRows(entheses).map(({ cells: [name, right, left, difference] }) => `Iliopsoas muscle, ${name.toLowerCase()}: right ${right}, left ${left}, left less right ${difference}.`),
  ...muscleTexts(entheses), ...enthesesNotes(entheses),
];
