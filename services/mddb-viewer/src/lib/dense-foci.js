/**
 * Dense foci: small parts of a kidney, the gallbladder, the urinary bladder or the pancreas that are much denser
 * than what lies around them. The server says of each what it could be and
 * why. A possible stone is named as one, any other stays a dense focus, and
 * the clinician confirms or rejects it.
 */
import { formatValue } from '@panel/lib/dicom-format';
import { changeText, falseMarkText, measured, rounded } from './measurement-error';

/** Dense foci have a sign of their own on every image; no organ and no plane has this colour. */
export const FOCUS_COLOR = '#76ff03';
/** Everything up to 1600 HU stays apart, as in a window for bone. */
export const FOCUS_WINDOW = { name: 'Dense foci', center: 600, width: 2000 };

const HOLDERS = new Set(['left kidney', 'right kidney', 'gallbladder', 'urinary bladder', 'pancreas, body and tail']);
const STONES = { possibleStone: 'Possible stone', possibleBladderStone: 'Possible bladder stone' };
const REGIONS = { collectingSystem: 'in the collecting system', parenchyma: 'in the tissue of the organ', hilum: 'at the hilum', lumen: 'inside the organ' };
const THIRDS = { upper: 'upper third', middle: 'middle third', lower: 'lower third' };
const STATES = { present: 'present', absent: 'not seen', ambiguous: 'ambiguous', notAssessed: 'not assessed' };
/** A history belongs to the focus that lies this close to where it starts, in millimetres. */
const SAME_PLACE_MM = 1;

/** Whether the server looks for dense foci in an organ. */
export const canHoldFoci = (label) => HOLDERS.has(label.toLowerCase());
export const isFocus = ({ kind }) => kind === 'focus';
export const isPossibleStone = ({ suggestion }) => suggestion in STONES;
export const focusName = (focus) => STONES[focus.suggestion] ?? 'Dense focus';

/** Where in its organ a focus lies. */
export const placeText = ({ region, third } = {}) => [REGIONS[region], THIRDS[third]].filter(Boolean).join(', ');
/** Whether a date shows a focus. Where it shows none, the server may still find the place denser than the tissue around. */
export const isRaised = ({ classification }) => classification === 'raisedDensity';
/** Whether a date shows no focus and the server measured the place where it would lie. */
export const isSearched = ({ classification, place }) => classification !== 'detected' && place !== undefined;
const PLACES = { raisedDensity: 'No dense focus, but the density at its place is raised', notRaised: 'No dense focus, and the density at its place is not raised' };
export function searchedText({ classification, reason }) {
  const why = reason ? `: ${reason}` : '';
  return `${PLACES[classification] ?? 'The place cannot be judged'}${why}`;
}
export function stateText({ state, classification }) {
  if (classification === 'raisedDensity') return 'raised density';
  if (classification === 'notRaised') return 'not seen, not raised';
  return STATES[state] ?? state;
}

/** How far the density of a part lies from its organ and from the tissue next to it, as one text or none. */
export function deviationFacts({ zRobust, surroundMeanHu, cnr } = {}) {
  const facts = [
    zRobust !== undefined && `${formatValue(rounded(zRobust))} robust standard deviations from the organ`,
    surroundMeanHu !== undefined && `tissue next to it ${measured(surroundMeanHu, 'HU')}`,
    cnr !== undefined && `contrast to noise ${formatValue(rounded(cnr))}`,
  ].filter(Boolean);
  return facts.length > 0 ? [facts.join(', ')] : [];
}

/** Where a focus lies, how large and dense it is, and what the server goes by, as short texts. */
export function focusFacts({ position, maxDiameterMm, maxHu, meanHu, coreHu, volumeMm3, confidence, reasons = [], uncertainty = {}, deviation }) {
  const sureness = confidence === undefined ? '' : `, algorithm confidence ${confidence.toFixed(2)}`;
  return [
    [placeText(position), measured(maxDiameterMm, 'mm', uncertainty.maxDiameterMm), `highest ${measured(maxHu, 'HU')}`].filter(Boolean).join(', '),
    `mean ${measured(meanHu, 'HU')}, ${measured(volumeMm3, 'mm³', uncertainty.volumeMm3)}${sureness}`,
    ...(uncertainty.coreHu ? [`densest part ${measured(coreHu, 'HU', uncertainty.coreHu)}`] : []),
    ...deviationFacts(deviation),
    ...reasons,
  ];
}

const distance = (a, b) => Math.hypot(...a.map((mm, axis) => mm - b[axis]));

/**
 * The history a focus of the series `seriesKey` belongs to, or none:
 * the one that has it on its own date, or that starts at it.
 */
function historyOf({ centreMm }, histories, seriesKey) {
  const isHere = (place) => place !== undefined && distance(place, centreMm) <= SAME_PLACE_MM;
  const own = histories.find(({ dates }) => dates.some((date) => date.seriesKey === seriesKey && isHere(date.focus?.centreMm)));
  return own ?? histories.find((history) => isHere(history.centreMm));
}

/** `dates` with what was seen of the focus, and `stoneHistory` with its measurements as a possible stone. */
export function followedFocus(focus, histories, seriesKey) {
  const { dates = [], history: stoneHistory } = historyOf(focus, histories ?? [], seriesKey) ?? {};
  return { dates, stoneHistory };
}

/** The dates of a focus as the cells of a table. */
export function focusRows({ dates }) {
  return dates.map((date) => {
    const { studyDate, focus = {}, place, displacementMm, uncertainty = {} } = date;
    return {
      date: studyDate, state: stateText(date), size: measured(focus.maxDiameterMm, 'mm', focus.uncertainty?.maxDiameterMm),
      density: measured(focus.maxHu ?? place?.peakHu, 'HU'), shift: measured(displacementMm, 'mm', uncertainty.displacementMm),
    };
  });
}

/** "41 HU above the tissue around it". */
const besideTissue = (differenceHu) => `${measured(Math.abs(differenceHu), 'HU')} ${differenceHu < 0 ? 'below' : 'above'} the tissue around it`;
/** What lies at the place of a focus in few words, for the corner of an image. */
export const placeInShort = ({ peakHu, differenceHu, uncertainty = {} }) => `${measured(peakHu, 'HU', uncertainty.peakHu)}, ${besideTissue(differenceHu)}`;

/** How the place compares with the tissue around it, also in the spread of that tissue. */
export function tissueText({ differenceHu, deviationFromTissue: { zRobust } = {} }) {
  const spread = zRobust === undefined ? '' : ` (${formatValue(rounded(zRobust))} times its spread)`;
  return `${besideTissue(differenceHu)}${spread}`;
}

/** What the server measured where a focus lies at another date: "highest 78 HU over 2 mm, 45 HU above the tissue around it". */
export function placeFacts(place) {
  const { peakHu, uncertainty = {}, expectedFalseMarkRate } = place;
  return [`highest ${measured(peakHu, 'HU', uncertainty.peakHu)} over 2 mm, ${tissueText(place)}`, ...(expectedFalseMarkRate ? [falseMarkText(expectedFalseMarkRate)] : [])];
}

/** How a focus changed since it was last seen: `{ date, fromDate, facts }`. */
export function focusChanges({ dates }) {
  return dates.filter(({ change }) => change).map(({ studyDate, change: { fromDate, maxDiameterDifferenceMm, volumeDifferenceMm3, coreDifferenceHu, uncertainty } }) => ({
    date: studyDate, fromDate,
    facts: [
      `largest diameter ${changeText(maxDiameterDifferenceMm, 'mm', { uncertainty: uncertainty.maxDiameterDifferenceMm })}`,
      `volume ${changeText(volumeDifferenceMm3, 'mm³', { uncertainty: uncertainty.volumeDifferenceMm3 })}`,
      `densest part ${changeText(coreDifferenceHu, 'HU', { uncertainty: uncertainty.coreDifferenceHu })}`,
    ],
  }));
}

/** The scans in which contrast medium limits the search: `{ date, reason }`. */
export function contrastLimits(results) {
  const limited = results.filter(({ answer }) => answer?.contrastLimitsDenseFoci).map(({ series, answer }) => [series.studyDate, answer.contrastReason]);
  return [...new Map(limited)].map(([date, reason]) => ({ date, reason }));
}
