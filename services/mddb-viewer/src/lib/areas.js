/**
 * Areas the server lists for review: parts of an organ whose values differ
 * from the rest of it. An area is a suggestion to look at; whether it matters
 * is the decision of the clinician, which is stored with the series.
 */
import { PLANES } from '@panel/lib/plane-geometry';
import { deviationFacts, focusFacts, focusName, followedFocus, isFocus, isPossibleStone, isRaised, isSearched } from './dense-foci';
import { LOW_DENSITY, isLowDensity } from './liver-density';
import { measured, rounded } from './measurement-error';
import { isUnusual, unusualFacts } from './novelty';
import { slug } from './slug';
import { isSystemReview } from './system-reviews';
import { formatDifference, formatValue } from '@panel/lib/dicom-format';

/** What a clinician can say of an area, and of a suggestion with a name: the stored status and its words. */
const AREA_DECISIONS = [{ verdict: 'relevant', label: 'Relevant' }, { verdict: 'notRelevant', label: 'Not relevant' }];
const SUGGESTION_DECISIONS = [{ verdict: 'confirmed', label: 'Confirm', past: 'Confirmed' }, { verdict: 'rejected', label: 'Reject', past: 'Rejected' }];
export const decisionsFor = (area) => (isFocus(area) || isLowDensity(area) || isSystemReview(area) ? SUGGESTION_DECISIONS : AREA_DECISIONS);
/** What an area is called in front of its organ; one that only differs in density has no name. */
export function areaName(area) {
  if (isSystemReview(area)) return area.name;
  if (isFocus(area)) return focusName(area);
  if (isLowDensity(area)) return LOW_DENSITY;
  return isUnusual(area) ? 'Unusual region' : null;
}
/** A stored status in words. */
export function decisionText(area, verdict) {
  const decision = decisionsFor(area).find((item) => item.verdict === verdict);
  return decision?.past ?? decision?.label ?? verdict;
}

/** Where a decision about an area is stored. */
export const findingKeyOf = (seriesKey, kind, label, { slice, row, column }) => `${seriesKey}/findings/${kind}-${slug(label)}-${[slice, row, column].map(Math.round).join('-')}`;

/**
 * The areas, dense foci and unusual regions of one answer of /v1/dicom/review, told apart by
 * `kind`. `centre` is a voxel and `exact` what the server gave. `findingKey` is where a decision about one is stored.
 */
export function areasOf(series, { mask, candidates, denseFoci = [], focusHistory, novelty }) {
  const placed = (kind) => (item) => {
    const place = ['slice', 'row', 'column'].map((axis) => Math.round(item.centre[axis]));
    return {
      ...item, kind, exact: item.centre, label: mask.label, organKey: mask.key, seriesKey: series.key, date: series.studyDate,
      centre: { slice: place[0], row: place[1], column: place[2] },
      id: `${mask.key} ${place.join(' ')} ${kind} ${item.direction ?? ''}`,
      findingKey: findingKeyOf(series.key, kind, mask.label, item.centre),
      ...(kind === 'focus' && followedFocus(item, focusHistory, series.key)),
    };
  };
  return [...denseFoci.map(placed('focus')), ...candidates.map(placed('area')), ...(novelty?.regions ?? []).map(placed('unusual'))];
}

function rankOf(area) {
  if (isPossibleStone(area)) return 0;
  if (isFocus(area)) return 1;
  return isUnusual(area) ? 3 : 2;
}

/** The order inside one of these ranks. */
const byWeight = (a, b) => {
  if (isFocus(a)) return b.volumeMm3 - a.volumeMm3;
  if (isUnusual(a)) return b.flaggedBy.length - a.flaggedBy.length || b.score - a.score;
  return Math.abs(b.z) - Math.abs(a.z);
};

/** Possible stones first, then the other dense foci, each by size, then the areas furthest from the rest of their organ, then the unusual regions, those unlike most sets first. */
export function rankedAreas(areas) {
  return areas.toSorted((a, b) => rankOf(a) - rankOf(b) || byWeight(a, b));
}

/** What sets an area apart, in words and numbers. */
export function areaFacts(area) {
  if (isFocus(area)) return focusFacts(area);
  if (isUnusual(area)) return unusualFacts(area);
  const { direction, differenceHu, meanHu, z, volumeMl, uncertainty = {}, deviation } = area;
  return [
    `${direction === 'lower' ? 'Less dense' : 'Denser'} than the rest of the organ: ${formatDifference(rounded(differenceHu))} HU, mean ${measured(meanHu, 'HU', uncertainty.meanHu)}`,
    `${formatValue(rounded(Math.abs(z)))} times the spread of the organ, ${measured(volumeMl, 'ml', uncertainty.volumeMl)}`,
    ...deviationFacts(deviation),
  ];
}

/** The marked areas of the organ over time on a date: `{ area, point }`. None where only its place in the scan is known. */
export function areasOn({ review, overTime }, { key }) {
  const toCommon = overTime.regions[key]?.toCommon;
  if (!review.hasMarks || !toCommon) return [];
  return review.areas.filter((area) => area.seriesKey === key && area.label === overTime.label).map((area) => ({ area, point: toCommon(area.centreMm) }));
}

/** Where the server looked for the chosen dense focus on a date that does not show it: `{ point, radiusMm, isRaised }`, or null. */
export function searchedOn({ review: { areas, hasMarks }, overTime: { regions, target } }, { key }) {
  const area = hasMarks && target.kind === 'finding' && areas.find(({ id }) => id === target.id);
  const entry = area && isFocus(area) && area.dates.find((date) => date.seriesKey === key && isSearched(date));
  const toCommon = regions[key]?.toCommon;
  return entry && toCommon ? { point: toCommon(entry.place.centreMm), radiusMm: entry.place.radiusMm, isRaised: isRaised(entry) } : null;
}

/** Whether an image at `index` of a plane goes through an area. */
export function reaches({ bounds }, plane, index) {
  const { start, end } = bounds[`${PLANES[plane].axis}s`];
  return index >= start && index < end;
}

/** The document that keeps a decision, for /v1/add. */
export function findingOf(area, { subjectId, studyInstanceUid }, verdict, note) {
  return {
    key: area.findingKey,
    lang: 'en_US',
    meta: {
      kind: ['dicomFinding'], parent: [area.seriesKey], subjectId: [subjectId], ...(studyInstanceUid && { studyInstanceUid: [studyInstanceUid] }),
      studyDate: [area.date], ...(area.centre && { sliceIndex: [String(area.centre.slice)] }), source: ['clinician'], reviewStatus: [verdict],
    },
    contentMd: [`${areaName(area) ?? 'Area'} in: ${area.label}. ${decisionText(area, verdict)}, by a clinician.`, note].filter(Boolean).join('\n\n'),
  };
}
