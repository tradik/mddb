/**
 * The places the spine, the aorta, the abdominal wall, the bowel, the blood vessels, the appendix and the attachments of tendons are marked at, as suggestions like those
 * of the organs: each has a place in the images, says what was compared with
 * what, and keeps the decision of the clinician.
 */
import { formatValue } from '@panel/lib/dicom-format';
import { amountWithError } from './measurement-error';
import { slug } from './slug';
import { measurementText } from './systems';
import { appendixReview } from './appendix';
import { bowelReview } from './bowel';
import { enthesisReview } from './entheses';
import { vesselReview } from './vessels';
import { wallReview } from './wall';

const PERCENT = 100;
const SHARES = new Set(['calciumShare', 'endplateUnclear']);
const zoneText = { ascendingOrArch: 'ascending aorta or arch', thoracic: 'thoracic part', abdominalAboveRenal: 'abdominal part above the renal arteries', abdominalBelowRenal: 'abdominal part below the renal arteries', abdominal: 'abdominal part' };

/** The part of the aorta in words, empty where it is not known. */
export const zoneName = (zone) => zoneText[zone] ?? '';

function valueText({ measurement, unit, value }, uncertainty) {
  if (SHARES.has(measurement)) return amountWithError(formatValue(Math.round(value * PERCENT)), value, '%', uncertainty, { scale: PERCENT });
  return amountWithError(formatValue(value), value, unit === 'ratio' ? '' : unit, uncertainty);
}

/** From when on the server marks a level: a share of the levels beside it, or a fixed limit. */
function spineRule({ measurement, unit, comparison, threshold }) {
  if (comparison !== null) return `${formatValue(comparison)} ${unit} at the levels beside it, marked below ${formatValue(Math.round(threshold * PERCENT))} % of that`;
  if (unit === 'ratio') return `marked below ${valueText({ measurement, unit, value: threshold })}`;
  return `marked from ${formatValue(threshold)} ${unit}`;
}

function aortaRule(review) {
  const limit = `marked from ${valueText({ ...review, value: review.threshold })}`;
  return review.comparison === null ? limit : `the vessel beside it measures ${formatValue(review.comparison)} mm, ${limit}`;
}

const RULES = { spine: spineRule, aorta: aortaRule };

const placeOf = {
  spine: ({ label }) => label,
  aorta: ({ zone, level, station }) => (station < 0 ? 'common iliac artery' : ['aorta', zoneName(zone), level && `at ${level}`].filter(Boolean).join(', ')),
};

/** A limit reached by the spine or the aorta: its name, sentences, and what its key is made of. */
const limitReview = (id) => (review) => {
  const label = placeOf[id](review);
  const isWithinError = review.beyondMeasurementError === false;
  return {
    label, name: measurementText(review.measurement), isWithinError, slug: `${review.kind} ${review.measurement} ${label}`,
    facts: [
      review.reason, `${valueText(review, review.uncertainty)}; ${RULES[id](review)}`,
      ...(review.lengthMm ? [`Over ${formatValue(Math.round(review.lengthMm))} mm of the vessel`] : []),
      ...(isWithinError ? ['The limit lies within the measurement error'] : []),
    ],
  };
};
const REVIEWS = { spine: limitReview('spine'), aorta: limitReview('aorta'), wall: wallReview, bowel: bowelReview, vessels: vesselReview, appendix: appendixReview, entheses: enthesisReview };

export const isSystemReview = ({ kind }) => Object.hasOwn(REVIEWS, kind);

/** Cells on each side of a place for which the server gives no box. */
const HALF = 8;
const boxAround = (centre) => Object.fromEntries(Object.entries(centre).map(([axis, at]) => [`${axis}s`, { start: at - HALF, end: at + HALF + 1 }]));

/** The marked places of an answer: areas with a `name`, `facts` and `isWithinError`. */
export function reviewsOf(id, series, answer) {
  const list = id === 'spine' ? answer.levelsToReview : answer.placesToReview;
  return (list ?? []).map((review, at) => {
    const { slug: name, ...described } = REVIEWS[id](review);
    const centre = Object.fromEntries(Object.entries(review.centre.voxel).map(([axis, value]) => [axis, Math.round(value)]));
    return {
      ...described, kind: id, id: `${series.key} ${id} ${at}`, seriesKey: series.key, date: series.studyDate,
      centre, exact: review.centre.voxel, centreMm: review.centre.mm, bounds: review.box ?? boxAround(centre),
      findingKey: `${series.key}/findings/${id}-${slug(name)}-${[centre.slice, centre.row, centre.column].join('-')}`,
    };
  });
}
