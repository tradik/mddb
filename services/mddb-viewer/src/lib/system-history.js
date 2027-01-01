/**
 * The spine, the aorta and the trunk over the dates of a patient, from the
 * `overTime` of the report. It names the dates nobody has measured.
 */
import { DRAWN_AREAS } from './body';
import { amountOf, changeTables, nameText, partText, trendTexts } from './report';
import { systemOf } from './systems';

/** The values of the whole system in the table of the dates; the rest belongs to a part of the body. */
const COLUMNS = {
  spine: [], aorta: ['aortaMaxMm', 'aortaLengthMm', 'aortaCalciumMm3'], body: [...Object.keys(DRAWN_AREAS), 'circumferenceMm'],
  wall: ['wallPlacesToReview', 'midlineWidestMm', 'groinAsymmetryMl', 'wallAssessedShare'], bowel: ['bowelPlacesToReview', 'bowelTracedShare', 'bowelGasMl', 'bowelFluidMl', 'bowelDenseMl', 'gasFluidLevels'],
  vessels: ['vesselPlacesToReview', 'vesselSmallestMm', 'vesselCalciumMm3'],
  appendix: ['appendixDiameterMm', 'appendixLengthMm', 'appendixWallMm', 'appendixFatDifferenceHu'], entheses: ['enthesisPlacesToReview', 'iliopsoasAreaDifferenceCm2', 'iliopsoasDensityDifferenceHu'],
};
/** The spine has no value of its own to draw: its levels do. What the bowel and the appendix hold differs from hour to hour, so a line through it would mislead. */
const CHARTS = { spine: {}, aorta: { aortaMaxMm: { name: nameText('aortaMaxMm'), color: systemOf('aorta').color } }, body: DRAWN_AREAS, wall: { midlineWidestMm: { name: nameText('midlineWidestMm'), color: systemOf('wall').color } }, bowel: {}, vessels: {}, appendix: {}, entheses: {} };
const CHART_LABELS = { aorta: 'Largest diameter of the aorta by date, mm', body: 'Fat and muscle at the level by date, cm²', wall: 'Largest distance between the rectus muscles by date, mm' };

/** The part that a sentence about a place to review begins with. */
const placeOf = (text) => text.split(':')[0];
const unique = (texts) => [...new Set(texts)];
/** What the table says of the spine, which has values for its levels only. */
const SPINE_COLUMNS = {
  'Vertebral bodies measured': ({ measures }) => String(unique(measures.map(({ at }) => at).filter((at) => /^\w+$/.test(at))).length),
  'Levels to review': ({ toReview = [] }) => unique(toReview.map(placeOf)).join(', ') || 'none',
};

const measureOf = ({ measures }, name, at) => measures.find((measure) => measure.name === name && measure.at === at);
/** A value of the whole system. The largest diameter of the aorta names the place it was found at. */
const wholeOf = ({ measures }, name) => measures.find((measure) => measure.name === name);
const cellOf = (measure) => (measure ? amountOf(measure) : '–');

/** A measure as a point of a chart, with the ends of its error. */
function pointOf(date, { value, uncertainty: { plusMinus = 0, interval } = {} }) {
  return { date, value, low: interval?.low ?? value - plusMinus, high: interval?.high ?? value + plusMinus };
}
const pointsOf = (dates, find) => dates.flatMap((date) => {
  const measure = date.studyDate && find(date);
  return measure ? [pointOf(date.studyDate, measure)] : [];
});

/** Whether a text names a part: "L1" is in "part 2, L1", not in "L12" or in the disc space "L1/L2". */
function isNamed(text, at) {
  const part = at.replaceAll(/[^\w\s]/g, String.raw`\$&`);
  return new RegExp(String.raw`(?<![\w/])${part}(?![\w/])`).test(text);
}

/** Tells the parts of the body to look at first: those that reached a limit on a date or changed beyond one, with the disc spaces beside a vertebra. */
function reviewedParts({ dates, changes }) {
  const marks = [...dates.flatMap(({ toReview = [] }) => toReview.map(placeOf)), ...changes.flatMap(({ differences }) => differences.filter(({ flagged }) => flagged).map(({ at = '' }) => at))];
  return (at) => marks.some((text) => isNamed(text, at) || (!text.includes('/') && at.split('/').some((level) => isNamed(text, level))));
}

/** The measures of the parts against the measured dates: `{ id, title, cells, points, isReviewed }`. */
function partRows(dates, names, isReviewed) {
  const parts = new Map(dates.flatMap(({ measures }) => measures).filter(({ name, at }) => at && !names.includes(name)).map(({ name, at }) => [`${at} ${name}`, { name, at }]));
  return [...parts].map(([id, { name, at }]) => ({
    id, title: partText({ name, at }), isReviewed: isReviewed(at), points: pointsOf(dates, (date) => measureOf(date, name, at)),
    cells: dates.map((date) => cellOf(measureOf(date, name, at))),
  }));
}

/**
 * The history of a system for the page of results, or null while the report
 * has fewer than two dates: `heads` and `rows` are the table of the dates,
 * `parts` that of the levels and sections, `whole` the change from the first to
 * the newest date and `steps` those between. `otherTrends` are of parts that reached no limit.
 */
export function systemHistory(id, section) {
  const over = section?.overTime;
  if (!over || over.dates.length < 2) return null;
  const isReviewed = reviewedParts(over);
  const measured = over.dates.filter(({ notMeasured }) => !notMeasured);
  const names = COLUMNS[id];
  const columns = id === 'spine' ? SPINE_COLUMNS : Object.fromEntries(names.map((name) => [nameText(name), (date) => cellOf(wholeOf(date, name))]));
  const whole = over.changes.find(({ overall }) => overall) ?? (over.changes.length === 1 ? over.changes[0] : null);
  const lines = Object.entries(CHARTS[id]).map(([name, line]) => ({ ...line, points: pointsOf(measured, (date) => wholeOf(date, name)) })).filter(({ points }) => points.length > 1);
  return {
    heads: ['Date', ...Object.keys(columns)],
    rows: over.dates.map((date) => ({
      date: date.studyDate ?? date.when, seriesKey: date.seriesKey, notMeasured: date.notMeasured, notes: [...(date.toReview ?? []).map((text) => `To review: ${text}`), (date.limits ?? []).join(' ')].filter(Boolean),
      cells: Object.values(columns).map((textOf) => textOf(date)),
    })),
    chart: lines.length > 0 ? { label: CHART_LABELS[id], lines, isFromZero: id === 'body' } : null,
    partDates: measured.map(({ studyDate, when }) => studyDate ?? when), parts: partRows(measured, names, isReviewed),
    // The first and the newest date: the whole body, and the parts to look at.
    whole: whole && changeTables({ changes: [{ ...whole, differences: whole.differences.filter(({ at }) => !at || isReviewed(at)) }] })[0],
    steps: changeTables({ changes: over.changes.filter((change) => change !== whole || change.differences.some(({ at }) => at && !isReviewed(at))) }),
    trends: trendTexts({ ...over, trends: over.trends.filter(({ at }) => !at || isReviewed(at)) }), otherTrends: trendTexts({ trends: over.trends.filter(({ at }) => at && !isReviewed(at)) }),
  };
}

/** Whether a report has the history of any system. */
export const hasSystemHistory = (report) => Object.keys(COLUMNS).some((id) => systemHistory(id, report?.[id]) !== null);
