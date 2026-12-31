/** The measured spine, aorta, trunk, abdominal wall, bowel and blood vessels in the results of a study. */
import { ZONE_NOTE, aortaFacts } from './aorta';
import { bodyFacts, bodyNotes, statedTexts } from './body';
import { bowelFacts, bowelNotes, coverageTexts } from './bowel';
import { BODY_HEADS, DISC_HEADS, bodyRows, discRows, spineFacts } from './spine';
import { confidenceText } from './systems';
import { calciumPlaces, contrastTexts, coverageTexts as vesselCoverage, unresolvedPlaces, vesselFacts, vesselNotes } from './vessels';
import { wallFacts, wallNotes } from './wall';

/** The units keep their capitals. */
const uncapitalised = (text) => `${text.charAt(0).toLowerCase()}${text.slice(1)}`;
const rowText = (heads) => ({ cells: [name, ...values] }) => `${name}: ${values.map((value, at) => `${uncapitalised(heads[at + 1])} ${value}`).join(', ')}.`;

/** What stands below the tables on the page. */
const NOTES = {
  spine: spineFacts,
  aorta: ({ zonesCertain, warnings }) => [...(zonesCertain ? [] : [ZONE_NOTE]), ...warnings],
  body: (data) => [...bodyNotes(data), ...statedTexts(data)],
  wall: wallNotes,
  bowel: (data) => [...coverageTexts(data), ...bowelNotes(data)],
  vessels: (data) => [...contrastTexts(data), ...vesselCoverage(data), ...[...unresolvedPlaces(data), ...calciumPlaces(data)].map(({ text }) => text), ...vesselNotes(data)],
};
/** The server gives no confidence for the trunk, the abdominal wall, the bowel and the blood vessels as a whole. */
export const systemNotes = ({ id, data }) => [...NOTES[id](data), ...(data.confidence === undefined ? [] : [confidenceText(data.confidence)])];

const LINES = {
  spine: (data) => [...spineFacts(data), ...bodyRows(data).map(rowText(BODY_HEADS)), ...discRows(data).map(rowText(DISC_HEADS))],
  aorta: aortaFacts,
  body: bodyFacts,
  wall: wallFacts,
  bowel: bowelFacts,
  vessels: vesselFacts,
};
/** Everything measured, as sentences for the text. */
export const systemLines = ({ id, data }) => [...(data.reducedResolution ? [data.reducedResolution.text] : []), ...LINES[id](data)];
