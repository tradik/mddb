/** The measured spine as rows of tables and sentences. The server gives its values without a measurement error. */
import { formatDifference, formatPercent, formatValue } from '@panel/lib/dicom-format';
import { rounded } from './measurement-error';
import { measurementText } from './systems';

const NONE = '–';
const plain = (value, digits = 1) => (value === null || value === undefined ? NONE : formatValue(Number(value.toFixed(digits))));
const signed = (value) => (value === undefined ? NONE : formatDifference(rounded(value)));
const isMarked = (reviews, kinds, level) => reviews.some((review) => kinds.includes(review.kind) && review.level === level);

export const SPINE_NOTE = 'The server gives no measurement error for the spine. Offsets and angles are smaller lying down than standing.';
export const UNCERTAIN_LABELS = 'The levels are numbered from the top of the scan, because the scan does not show for certain which vertebra is which.';
const BASIS = { ribs: 'the lowest ribs', sacrum: 'the sacrum', ribsAndSacrum: 'the lowest ribs and the sacrum' };

/** How the levels got their names. */
export const labelNote = ({ labelsCertain, labelBasis }) => (labelsCertain ? `The levels are counted from ${BASIS[labelBasis]}. That is off by one in a person with an extra or a missing rib or vertebra.` : UNCERTAIN_LABELS);

export const BODY_HEADS = ['Level', 'Front (mm)', 'Middle (mm)', 'Back (mm)', 'Front/back', 'Middle/edges', 'Against others', 'Density (HU)', 'Canal (mm)'];
/** The vertebral bodies: `{ level, isMarked, centre, cells }` in the order of BODY_HEADS. */
export function bodyRows({ vertebrae, levelsToReview }) {
  return vertebrae.map(({ level, label, centre, heights, wedgeRatio, biconcavityRatio, heightRatio, trabecularHu, canalMm, metal }) => ({
    level, centre, isMarked: isMarked(levelsToReview, ['vertebra'], level), note: metal ? 'Metal close by, not compared' : '',
    cells: [label, plain(heights.anteriorMm), plain(heights.middleMm), plain(heights.posteriorMm), plain(wedgeRatio, 2), plain(biconcavityRatio, 2), plain(heightRatio, 2), plain(trabecularHu, 0), plain(canalMm)],
  }));
}

export const DISC_HEADS = ['Disc space', 'Front (mm)', 'Middle (mm)', 'Back (mm)', 'Against others', 'Opening (degrees)', 'Gas (ml)', 'Calcium (ml)', 'To the front (mm)', 'To the left (mm)'];
/** The disc spaces with the offset of the body above against the one below. */
export function discRows({ discs, alignments, levelsToReview }) {
  return discs.map(({ upperLevel, label, centre, heights, heightRatio, wedgeDegrees, gasMl, calciumMl }) => {
    const offset = alignments.find((alignment) => alignment.upperLevel === upperLevel);
    return {
      level: upperLevel, centre, isMarked: isMarked(levelsToReview, ['disc', 'alignment'], upperLevel), note: '',
      cells: [label, plain(heights.anteriorMm), plain(heights.middleMm), plain(heights.posteriorMm), plain(heightRatio, 2), plain(wedgeDegrees), plain(gasMl, 2), plain(calciumMl, 2), signed(offset?.sagittalMm), signed(offset?.coronalMm)],
    };
  });
}

const CURVES = { visible: 'All levels in the scan', lumbar: 'Lumbar curve', largestCoronal: 'Largest angle seen from the front', requested: 'Chosen levels' };
const angle = (degrees) => `${formatValue(rounded(Math.abs(degrees)))}°`;
/** The angles as sentences. */
export function curveTexts({ curvatures }) {
  return curvatures.map(({ kind, from, to, sagittalDegrees, coronalDegrees }) => {
    const way = sagittalDegrees < 0 ? 'opens to the front' : 'opens to the back';
    return `${CURVES[kind] ?? kind}, ${from} to ${to}: ${angle(sagittalDegrees)} from the side (${way}), ${angle(coronalDegrees)} from the front.`;
  });
}

const changeRow = ({ measurement, unit, before, after, change, changePercent, threshold, marked }) => {
  const sign = unit === 'degrees' ? '°' : unit;
  const share = changePercent === null ? '' : ` (${formatPercent(changePercent)})`;
  return {
    name: measurementText(measurement), before: formatValue(before), after: formatValue(after), isMarked: marked,
    change: `${formatDifference(change)} ${sign}${share}`, threshold: `${formatValue(threshold)} ${sign}`,
  };
};

/** The changes by level, those with a mark first: `{ id, label, centreAfter, isMarked, rows }`. */
export function levelChanges({ levels }) {
  return levels.filter(({ changes }) => changes.length > 0).map(({ kind, label, centreAfter, changes }) => {
    const rows = changes.map(changeRow);
    return { id: `${kind} ${label}`, label: { alignment: `${label}, offset`, curve: `Curve ${label}` }[kind] ?? label, centreAfter, isMarked: rows.some((row) => row.isMarked), rows: rows.toSorted((a, b) => b.isMarked - a.isMarked) };
  }).toSorted((a, b) => b.isMarked - a.isMarked);
}

const MATCHED = { labels: 'the names of the levels', shape: 'the sizes of the vertebral bodies and disc spaces' };
export const spineMatchText = ({ matchedBy }) => `The levels of both dates were matched by ${MATCHED[matchedBy] ?? matchedBy}.`;

/** What the page of results says in sentences. */
export const spineFacts = (spine) => [
  `${spine.vertebrae.length} complete vertebral bodies, ${spine.vertebrae[0].label} to ${spine.vertebrae.at(-1).label}.`, labelNote(spine), ...curveTexts(spine), SPINE_NOTE, ...spine.warnings,
];
