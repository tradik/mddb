/**
 * A dense focus of a kidney measured as a possible stone: its size, density
 * and place, the way from the skin, marks used in planning a treatment, and
 * the rates of published study groups. The server measures and looks up; this
 * puts it into words. No text here advises for or against a treatment.
 */
import { formatDifference, formatPercent, formatValue } from '@panel/lib/dicom-format';
import { citationText } from './citation';
import { amountText, rangeOf, sourcesOf } from './measured-value';
import { changeRange, differenceWithError, withinText } from './measurement-error';

const MEASURES = {
  largestDiameterMm: ['Largest diameter', 'mm'], volumeMm3: ['Volume', 'mm³'], ellipsoidVolumeMm3: ['Volume from the three diameters', 'mm³'], meanHu: ['Mean density', 'HU'], meanDensityHu: ['Mean density', 'HU'],
  skinToStoneMm: ['Distance to the skin', 'mm'], shiftMm: ['Shift of its place in the kidney', 'mm'], lowerThird: ['Lies in the lower third', ''],
};
const nameOf = (measure) => MEASURES[measure]?.[0] ?? measure;
const unitOf = (measure) => MEASURES[measure]?.[1] ?? '';
/** The server names a missing measurement by its field. */
const inWords = (text) => Object.keys(MEASURES).reduce((now, measure) => now.replace(new RegExp(String.raw`\b${measure}\b`, 'g'), nameOf(measure).toLowerCase()), text);
/** A sentence of its own. */
const sentence = (text) => `${text.charAt(0).toUpperCase()}${text.slice(1).replace(/\.$/, '')}.`;

const row = (name, amount, unit, reason) => ({ name, value: amount ? amountText(amount, unit) : 'not measured', from: amount ? sourcesOf(amount) : (reason ?? '') });

/** The size and the density: `{ name, value, from }`. */
export function measureRows({ size, density }) {
  const { patientAxes } = size;
  return [
    row('Largest diameter', size.largestDiameterMm, 'mm'),
    row('Left to right', patientAxes.leftRightMm, 'mm'), row('Front to back', patientAxes.frontBackMm, 'mm'), row('Head to feet', patientAxes.headFeetMm, 'mm'),
    row('Volume', size.volumeMm3, 'mm³'), row('Volume from the three diameters', size.ellipsoidVolumeMm3, 'mm³'),
    { name: 'Sphericity', value: size.sphericity === null ? 'not measured' : formatValue(size.sphericity), from: size.sphericity === null ? size.sphericityReason : '1 is a ball' },
    row('Mean density', density.meanHu, 'HU'), row('Median density', density.medianHu, 'HU'), row('Highest density', density.maxHu, 'HU'), row('Density of the core', density.coreHu, 'HU', density.coreReason),
  ];
}

/** What limits these values, as sentences. */
export function measureNotes({ density: { bias, minReliableDiameterMm, saturated, contrastLimits, contrastReason } }) {
  return [
    ...(bias === 'low' ? [`The focus is small for the voxels of this scan, so its density reads lower than it is. From ${formatValue(minReliableDiameterMm)} mm on the mean is reliable here.`] : []),
    ...(saturated ? ['Voxels of the focus are at the end of the scale of the scan, so it can be denser than measured.'] : []),
    ...(contrastLimits ? [sentence(contrastReason ?? 'contrast medium limits what the density says')] : []),
  ];
}

const DIRECTIONS = { 0: 'To the side', 45: 'To the back at 45°', 90: 'Straight to the back' };
export const directionText = (degrees) => DIRECTIONS[degrees] ?? `At ${degrees}°`;
const BONES = { spine: 'the spine', ribOrOtherBone: 'a rib or another bone' };
const PASSED = { focusMm: 'the focus', fatMm: 'fat', softTissueMm: 'soft tissue', boneMm: 'bone', gasMm: 'gas' };

/** The three ways to the skin: `{ id, name, value, passes, bone }`. */
export const rayRows = ({ skinDistance: { rays } }) => rays.map(({ angleDegrees, distanceMm, reason, crossesBone, bone, ...ray }) => ({
  id: angleDegrees, name: directionText(angleDegrees), value: distanceMm ? amountText(distanceMm, 'mm') : 'not measured', bone: crossesBone ? `Crosses ${BONES[bone] ?? 'bone'}` : '',
  passes: distanceMm ? Object.entries(PASSED).filter(([part]) => ray[part] > 0).map(([part, name]) => `${name} ${formatValue(ray[part])} mm`).join(', ') : (reason ?? ''),
}));

const NO_MEAN = { skinOutsideField: 'the skin lies outside the scanned field', noTrunk: 'the outline of the trunk was not found', notAllRays: 'not every way reaches the skin' };
export function skinText({ skinDistance: { meanMm, reason, spreadMm } }) {
  if (!meanMm) return `No mean distance from the skin: ${NO_MEAN[reason] ?? reason}.`;
  return `Mean distance from the skin to the focus ${amountText(meanMm, 'mm')}; the three ways differ by ${formatValue(spreadMm)} mm.`;
}

const REGIONS = { collectingSystem: 'in the collecting system', parenchyma: 'in the tissue of the kidney' };
/** The third of the kidney the focus lies in, and the others it may lie in. */
function thirdText(side, { reason, third, thirdsPossible = [] }) {
  if (!third) {
    const why = reason ? `: ${reason}` : '';
    return `The third of the kidney is not known${why}.`;
  }
  const others = thirdsPossible.length > 1 ? ` Within the measurement error it can lie in the ${thirdsPossible.join(' or ')} third.` : '';
  const place = sentence(`${third} third of the ${side} kidney`);
  return `${place}${others}`;
}
/** Whether the focus lies in the collecting system or in the tissue. */
function regionText({ region, regionReason }) {
  if (REGIONS[region]) return sentence(`it lies ${REGIONS[region]}`);
  const why = regionReason ? `: ${regionReason}` : '';
  return `Whether it lies in the collecting system or in the tissue is not known${why}.`;
}
/** Where in the kidney the focus lies, as sentences. */
export function positionTexts({ side, position, collectingSystem }) {
  const { toOutletMm, neckWidthMm, neckLengthMm, angleDegrees } = collectingSystem;
  const neck = [['Way to the outlet of the kidney', toOutletMm, 'mm'], ['Width of the neck of the calyx', neckWidthMm, 'mm'], ['Length of the neck of the calyx', neckLengthMm, 'mm'], ['Angle between the lower calyx and the pelvis of the kidney', angleDegrees, 'degrees']].filter(([, amount]) => amount);
  return [
    thirdText(side, position), regionText(position),
    ...neck.map(([name, amount, unit]) => `${name}: ${amountText(amount, unit)}.`),
    ...[...new Set([collectingSystem.reason, collectingSystem.neckReason].filter(Boolean))].map((text) => `${neck.length === 0 ? 'The way out of the calyx was not measured' : 'Not all of the way out was measured'}: ${text}.`),
  ];
}

const FACTORS = { largestDiameter: 'Largest diameter', meanDensity: 'Mean density', skinToStoneDistance: 'Distance to the skin', position: 'Third of the kidney' };
const RELATIONS = { below: 'below', above: 'above', between: 'between', same: 'the same', other: 'another one', notMeasured: 'not measured' };

/** Measurements beside the marks used in planning: `{ id, cells, note }`. They are marks to compare with, no limits of what can be done. */
export const factorRows = ({ planningFactors }) => planningFactors.map(({ name, value, text, unit = '', references, reference, relation, withinError, reason }) => ({
  id: name, note: reason ? sentence(reason) : '',
  cells: [FACTORS[name] ?? name, value ? amountText(value, unit) : (text ?? '–'), references ? `${references.map(formatValue).join(' and ')} ${unit}`.trim() : (reference ?? '–'), `${RELATIONS[relation] ?? relation}${withinText(withinError)}`],
}));

const percentText = (percent) => `${formatValue(percent)} %`;
/** The rate of a group with the interval of the source: "63.5 % (52.9 to 73 %)", or alone where the source gives none. */
function rateText({ percent, lowPercent, highPercent }) {
  const interval = lowPercent === null ? '' : ` (${formatValue(lowPercent)} to ${percentText(highPercent)})`;
  return `${percentText(percent)}${interval}`;
}
function rangeNote({ estimate: { successes, patients, intervalBasis }, possible = [] }) {
  const scores = possible.map(({ score, ...rate }) => `${score}, ${rateText(rate)}`).join(' or ');
  return [
    successes !== undefined && `${successes} of ${patients} patients with this score`, intervalBasis,
    possible.length > 1 && `Within the measurement errors the score can be ${scores}`,
  ].filter(Boolean).map(sentence);
}

function inputText({ measure, value, below, met, withinError }) {
  const tail = withinText(withinError);
  if (!value) return `${nameOf(measure)}: not measured`;
  if (measure === 'lowerThird') return `Outside the lower third: ${met ? 'yes' : 'no'}${tail}`;
  const limit = `${formatValue(below)} ${unitOf(measure)}`.trim();
  return `${nameOf(measure)} ${amountText(value, unitOf(measure))}, ${met ? 'below' : 'not below'} ${limit}${tail}`;
}

const spanText = (from, to, unit = '') => [from !== undefined && `from ${from}${unit}`, to !== undefined && `up to ${to}${unit}`].filter(Boolean).join(' ');
function groupLimits({ minDiameterMm, maxDiameterMm, minAgeYears, maxAgeYears, solitary }) {
  const [size, age] = [spanText(minDiameterMm, maxDiameterMm, ' mm'), spanText(minAgeYears, maxAgeYears)];
  return [size && `stones ${size}`, age && `ages ${age}`, solitary && 'a single stone'].filter(Boolean).join(', ');
}

/** A model needs an age that is not known, or known only as a band that a limit of its group lies in. */
export const needsAge = ({ outcomeEstimates }) => outcomeEstimates.some(({ applicable, reasons = [] }) => !applicable && reasons.some((reason) => reason.startsWith('age not known')));

/** The published models, each on its own: what was seen in a study group, and why one does not apply. */
export const estimatesOf = ({ outcomeEstimates }) => outcomeEstimates.map((item) => {
  const { model, name, treatment, outcome, applicable, reasons = [], notes = [], inputs, estimate, population, citation, checkedAgainst } = item;
  const limits = groupLimits(population);
  const limitsPart = limits ? ` Limits: ${limits}.` : '';
  const isUsed = applicable && Boolean(estimate);
  return {
    id: model, name, citation, checkedAgainst, about: `${sentence(treatment)} Counted as success: ${outcome}.`,
    rate: isUsed ? rateText(estimate) : null, score: estimate ? `Score ${estimate.score}` : '',
    reason: isUsed ? '' : `Not applicable: ${inWords(reasons.join('; ') || 'a measurement is missing')}.`,
    notes: [...(isUsed ? rangeNote(item) : []), ...notes.map((note) => sentence(inWords(note)))], inputs: inputs.map(inputText),
    group: `Study group of ${formatValue(population.patients)} patients. ${sentence(population.description)}${limitsPart}`,
  };
});

const STATES = { present: 'seen', absent: 'not seen', ambiguous: 'ambiguous', notAssessed: 'not assessed' };
const valueOr = (amount, unit) => (amount ? amountText(amount, unit) : 'not measured');
export const HISTORY_HEADS = ['Date', 'At its place', 'Largest diameter', 'Volume', 'Mean density', 'Third'];
/** The focus on its dates: `{ id, cells }` in the order of HISTORY_HEADS. */
export const historyRows = ({ dates }) => dates.map(({ date, state, largestDiameterMm, volumeMm3, meanHu, third }) => ({
  id: date, cells: [date, STATES[state] ?? state, valueOr(largestDiameterMm, 'mm'), valueOr(volumeMm3, 'mm³'), valueOr(meanHu, 'HU'), third || '–'],
}));

export const CHANGE_HEADS = ['Measure', 'Before', 'After', 'Change', 'Per year'];
function changeRow({ measure, unit: given, before, after, change, uncertainty, percent, beyondMeasurementError, notJudged, perYear }) {
  const unit = given === 'mm3' ? 'mm³' : given;
  const isWithin = !notJudged && !beyondMeasurementError;
  const share = typeof percent === 'number' ? ` (${formatPercent(percent)})` : '';
  return {
    id: measure, isMuted: isWithin, note: notJudged ? `Not judged: ${notJudged}.` : '',
    cells: [nameOf(measure), amountText(before, unit), amountText(after, unit), `${differenceWithError(change, unit, rangeOf({ value: change, uncertainty }))}${share}${withinText(isWithin)}`,
      perYear ? `${formatDifference(perYear.perYear)} ${unit} (${changeRange(perYear)})` : '–'],
  };
}
/** What changed from the first date to the last, and between two measured dates: `{ id, title, rows }`. */
export const historyChanges = ({ intervals, overall }) => [...(overall && intervals.length > 1 ? [overall] : []), ...intervals].map(({ from, to, days, changes }) => ({ id: `${from} ${to}`, title: `${from} to ${to}, ${formatValue(days)} days`, rows: changes.map(changeRow) }));

/** A text behind another one, or nothing. */
const behind = (text) => text && ` ${text}`;
function estimateLines({ name, about, rate, score, reason, notes, inputs, group, citation }) {
  const outcome = rate ? `Success in the study group: ${rate}. ${score}.` : reason;
  return [`${name}. ${about} ${outcome}`, ...[...inputs.map((text) => `${text}.`), ...notes, group, `${citationText(citation)} doi:${citation.doi}`].map((text) => `  ${text}`)];
}
/** The focus on one date as a line. */
function dateLine({ cells: [date, ...cells] }) {
  const seen = cells.map((cell, at) => `${HISTORY_HEADS[at + 1].toLowerCase()} ${cell}`).join(', ');
  return `${date}: ${seen}.`;
}
const historyLines = (history) => [
  ...historyRows(history).map((row) => dateLine(row)),
  ...historyChanges(history).flatMap(({ title, rows }) => rows.map(({ cells: [name, before, after, change, perYear], note }) => `${title}: ${name.toLowerCase()} ${before} to ${after}, change ${change}, per year ${perYear}.${behind(note)}`)),
];
/** What a way through the body measures, what it goes through and what bone is in it. */
function rayLine({ name, value, passes, bone }) {
  const through = passes && `, through ${passes}`;
  const bones = bone && ` ${bone}.`;
  return `${name}: ${value}${through}.${bones}`;
}
/** Everything measured of a focus as lines for the text of the results; the rates of study groups only when asked for. */
export function stoneLines(facts, history, hasEstimates) {
  return [
    ...measureRows(facts).map(({ name, value }) => `${name}: ${value}.`), ...measureNotes(facts), skinText(facts),
    ...rayRows(facts).map((row) => rayLine(row)),
    ...positionTexts(facts), ...factorRows(facts).map(({ cells: [name, value, mark, relation], note }) => `${name} against the mark used in planning: ${value}, mark ${mark}, ${relation}.${behind(note)}`),
    ...(hasEstimates ? estimatesOf(facts).flatMap(estimateLines) : []), ...(history?.dates.length > 1 ? historyLines(history) : []), facts.statement,
  ];
}
