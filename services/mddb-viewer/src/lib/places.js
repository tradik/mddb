/** What the abdominal wall and the bowel have in common: how a place to look at is described, and which height a value belongs to. */

/** "layerSeenAround" as "layer seen around". */
const wordsOf = (name) => name.replaceAll(/([A-Z])/g, ' $1').toLowerCase();

/** How clearly the pictures show a place, and the conditions behind that number. */
export function clarityTexts({ confidence, checks }) {
  const named = (isPassed) => checks.filter(({ passed }) => passed === isPassed).map(({ name }) => wordsOf(name)).join(', ');
  return [
    `Clarity of the finding ${confidence.toFixed(2)}, no probability`,
    ...[['Met', named(true)], ['Not met', named(false)]].filter(([, names]) => names).map(([title, names]) => `${title}: ${names}`),
  ];
}

/** The axis of a series that runs from the feet to the head, or none for one that lies at an angle. */
export const heightAxis = ({ axes }) => (axes ? Object.keys(axes).find((axis) => axes[axis].patient === 2) : undefined);

/** The value in a list whose height is nearest. */
export const nearestTo = (list, zMm) => list.reduce((best, item) => (Math.abs(item.zMm - zMm) < Math.abs(best.zMm - zMm) ? item : best));
