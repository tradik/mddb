/** What the abdominal wall, the bowel, the appendix and the attachments of tendons have in common: how a place to look at is described, and which height a value belongs to. */

/** "layerSeenAround" as "layer seen around". */
const wordsOf = (name) => name.replaceAll(/([A-Z])/g, ' $1').toLowerCase();

/** The conditions that were met and those that were not. */
export function checkTexts(checks) {
  const named = (isPassed) => checks.filter(({ passed }) => passed === isPassed).map(({ name }) => wordsOf(name)).join(', ');
  return [['Met', named(true)], ['Not met', named(false)]].filter(([, names]) => names).map(([title, names]) => `${title}: ${names}`);
}

/** How clearly the pictures show a place, and the conditions behind that number where the server gives them. */
export const clarityTexts = ({ confidence, checks = [] }) => [`Clarity of the finding ${confidence.toFixed(2)}, no probability`, ...checkTexts(checks)];

/** What a result covers and what it does not. */
export const coveredTexts = ({ assessed, notAssessed }) => [['Assessed', assessed], ['Not assessed', notAssessed]].filter(([, list]) => list.length > 0).map(([title, list]) => `${title}: ${list.join('; ')}.`);

/** The warnings that do not repeat a reason given before. */
export const unsaidWarnings = ({ warnings, reasons }) => warnings.filter((text) => !reasons.some((reason) => reason.text === text));

/** The axis of a series that runs from the feet to the head, or none for one that lies at an angle. */
export const heightAxis = ({ axes }) => (axes ? Object.keys(axes).find((axis) => axes[axis].patient === 2) : undefined);

/** The value in a list whose height is nearest. */
export const nearestTo = (list, zMm) => list.reduce((best, item) => (Math.abs(item.zMm - zMm) < Math.abs(best.zMm - zMm) ? item : best));
