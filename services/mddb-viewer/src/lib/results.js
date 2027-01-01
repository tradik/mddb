/**
 * The results of one study: what is stored about its organs, the findings with
 * the clinician's decisions, and both over time. Only measured and stored
 * facts, put side by side; the sheet and the copied text show the same.
 */
import { isUsable, mainSeries, seriesName } from '@panel/lib/dicom-format';
import { liveMasks } from '@panel/lib/dicom-masks';
import { areaFacts, areaName, decisionText } from './areas';
import { organHistories } from './changes';
import { deviationFacts, focusName, isFocus, placeText, stateText, tissueText } from './dense-foci';
import { diametersText, mmText, sliceSpacingOf } from './diameters';
import { bodyHistory, patientFacts } from './patient-facts';
import { DENSITY_CAVEAT, LOW_DENSITY, besideSpleen, dateRows, densitiesOf, densityRows, limitText, partRows } from './liver-density';
import { keysOfFinding } from './entries';
import { clickedAt, isFocusMask, maskOfFocus, organOfFocus } from './focus-masks';
import { isSystemReview } from './system-reviews';
import { cautionsOf, volumeText } from './mask-size';
import { changeText, errorBetween, measured } from './measurement-error';
import { isUnusual, unusualFacts } from './novelty';
import { noteKey } from './organ-note';
import { modelName } from './outlines';
import { isOversized } from './organs';

const huText = (value, uncertainty) => measured(value === undefined ? undefined : Math.round(value), 'HU', uncertainty);
const mm3Text = (value, uncertainty) => measured(value, 'mm³', uncertainty);
const REFUSED = new Set(['rejected', 'notRelevant']);

/** Where the conclusion about a whole study is stored: with its main series. */
export const conclusionKey = (seriesKey) => `${seriesKey}/findings/conclusion`;

/** How the outline of an organ was made. */
export function outlinedBy({ method, located, model }) {
  if (model) return `model ${modelName(model)}`;
  if (method === 'imported') return 'imported';
  return located ? 'automatic' : 'by click';
}

/** The series of a study the results are about: those with masks or notes, else its main one. */
export function seriesOfResults(study, seriesList) {
  const own = study.series.map(({ key }) => seriesList.find((series) => series.key === key)).filter(isUsable);
  const used = own.filter((series) => series.masks.length + series.findings.length > 0);
  return used.length > 0 ? used : [mainSeries(own)].filter(Boolean);
}

/** The organs of these series that have not been analysed: jobs for useReview. */
export function openJobs(series, results) {
  const known = new Set(results.map(({ mask }) => mask.key));
  return series.flatMap((item) => liveMasks(item).filter((mask) => !isFocusMask(mask) && !known.has(mask.key)).map((mask) => ({ series: item, mask })));
}

/** A change as "+0.4 ± 0.9 mm (+12.5 %), within the measurement error", or a dash. */
function changeSince(now, before, unit, uncertainty) {
  if (now === undefined || before === undefined) return '–';
  return changeText(now - before, unit, { uncertainty, percent: before ? ((now - before) / Math.abs(before)) * 100 : null });
}

/** The note a clinician added below the first sentence of a decision. */
const noteOf = ({ text }) => text.split('\n\n').slice(1).join('\n\n');

function sizesOf(area, series) {
  if (!isFocus(area)) return unusualOrDensity(area);
  const { uncertainty = {} } = area;
  const densest = uncertainty.coreHu ? `, densest part ${huText(area.coreHu, uncertainty.coreHu)}` : '';
  return [
    `Largest diameter ${measured(area.maxDiameterMm, 'mm', uncertainty.maxDiameterMm)}: ${diametersText(area.sizeMm, series)}`,
    `Volume ${mm3Text(area.volumeMm3, uncertainty.volumeMm3)}, highest ${huText(area.maxHu)}, mean ${huText(area.meanHu)}${densest}`,
    ...deviationFacts(area.deviation),
  ];
}
function unusualOrDensity(area) {
  if (isSystemReview(area)) return area.facts;
  return isUnusual(area) ? unusualFacts(area) : areaFacts(area);
}

/** A listed area with its decision. */
function areaFinding(area, series, seriesList) {
  const mask = isFocus(area) ? maskOfFocus(series, area) : undefined;
  return {
    id: area.id, area, series, voxel: area.centre, name: areaName(area) ?? 'Area of another density', organ: area.label, outline: mask?.label,
    place: isFocus(area) ? placeText(area.position) : '', facts: sizesOf(area, series),
    about: keysOfFinding(area, seriesList), ...decided(area, series),
  };
}

/** The clinician's part of a listed suggestion. */
function decided(area, series) {
  const stored = series.findings.find(({ key }) => key === area.findingKey);
  return {
    status: stored ? decisionText(area, stored.reviewStatus) : 'Suggested', decisionKey: stored?.key, note: stored && noteOf(stored),
    isRefused: REFUSED.has(stored?.reviewStatus),
  };
}

/** The suggestions about the density of the liver, which have no place in the images. */
const densityFindings = ({ suggestions, series }) => suggestions.map((suggestion) => ({
  about: keysOfFinding(suggestion, [series]),
  id: suggestion.id, area: suggestion, series, name: LOW_DENSITY, organ: suggestion.label, place: '', facts: [...suggestion.reasons, DENSITY_CAVEAT], ...decided(suggestion, series),
}));

/** The medians of an uneven liver in one sentence. */
function unevenText(density) {
  const parts = partRows(density).map(({ name, median, difference }) => `${name} ${median} (${difference})`).join(', ');
  return `Uneven. Median of the parts by the sides of the patient, and the difference from the whole liver: ${parts}.`;
}

/** What is said about the density of a liver below the organs, as sentences. */
const densityFacts = (density) => [
  ...densityRows(density).map(({ name, mean, median }) => `${name}: mean ${mean}, median ${median}.`),
  besideSpleen(density),
  ...(density.limit === null ? [] : [limitText(density.limit)]),
  ...(density.parts.length > 0 ? [unevenText(density)] : []),
];

/** A stored outline of a dense focus that the analysis does not list, such as one a person clicked. */
function maskFinding(mask, series) {
  const { focus, sizeMm, volumeMm3, meanHu, uncertainty = {} } = mask;
  const highest = focus ? `highest ${huText(focus.maxHu)}, ` : '';
  return {
    id: mask.key, series, voxel: clickedAt(mask), name: focus ? focusName(focus) : 'Dense focus', organ: organOfFocus(mask), outline: mask.label, place: placeText(focus?.position), status: 'Outlined',
    facts: [sizeMm && `Diameters ${diametersText(sizeMm, series)}`, `Volume ${mm3Text(volumeMm3, uncertainty.volumeMm3)}, ${highest}mean ${huText(meanHu, uncertainty.meanHu)}`].filter(Boolean),
    isRefused: false, about: { keys: [mask.key], link: mask.key },
  };
}

/** Whether a volume can stand in a change: not a lower bound, nor an outline that has likely run into its neighbours. */
const isSound = (mask) => !mask.incomplete && !isOversized(mask);

function organRows({ points }) {
  return points.map(({ date, mask, ml, mean, errors }, at) => {
    const before = points[at - 1];
    return { date, size: `${volumeText(mask)}${isOversized(mask) ? ', check the outline' : ''}`, density: huText(mean, errors.mean), change: before && isSound(mask) && isSound(before.mask) ? changeSince(ml, before.ml, 'ml', errorBetween(before.errors.ml, errors.ml)) : '–' };
  });
}

function focusRows({ dates }) {
  return dates.map((entry, at) => {
    const { studyDate, focus, place } = entry;
    const before = dates.slice(0, at).findLast((date) => date.focus)?.focus;
    return {
      date: studyDate, state: stateText(entry), size: focus ? measured(focus.maxDiameterMm, 'mm', focus.uncertainty?.maxDiameterMm) : 'not measured', density: focus || !place ? huText(focus?.maxHu) : huText(place.peakHu, place.uncertainty?.peakHu),
      change: focus || !place ? changeSince(focus?.maxDiameterMm, before?.maxDiameterMm, 'mm', errorBetween(before?.uncertainty?.maxDiameterMm, focus?.uncertainty?.maxDiameterMm)) : tissueText(place),
    };
  });
}

/**
 * Everything the sheet shows. `seriesList` is that of the station, with what
 * was stored since, `studies` are all of the patient and `review` holds what
 * was found. `systems` are the measured spine, aorta and trunk of the open
 * series, `{ id, label, data, reviews }`.
 */
export function resultsOf({ subjectId, study, studies, seriesList, review: { areas, results }, systems = [] }) {
  const used = seriesOfResults(study, seriesList);
  const main = mainSeries(used);
  const organs = used.flatMap((series) => liveMasks(series).filter((mask) => !isFocusMask(mask)).map((mask) => ({
    key: mask.key, label: mask.label, volume: volumeText(mask), density: huText(mask.meanHu, mask.uncertainty?.meanHu), outlined: outlinedBy(mask), cautions: cautionsOf(mask), hasError: Boolean(mask.uncertainty),
    references: results.find((result) => result.mask.key === mask.key)?.answer?.references,
    conclusion: series.findings.find(({ key }) => key === noteKey(series.key, mask.label))?.text,
  })));

  const own = areas.filter(({ seriesKey }) => used.some(({ key }) => key === seriesKey)).map((area) => areaFinding(area, used.find(({ key }) => key === area.seriesKey), seriesList));
  const listed = own.filter(({ area, decisionKey }) => isFocus(area) || isUnusual(area) || decisionKey);
  const outlines = used.flatMap((series) => liveMasks(series).filter((mask) => isFocusMask(mask) && !own.some(({ area }) => isFocus(area) && maskOfFocus(series, area)?.key === mask.key)).map((mask) => maskFinding(mask, series)));
  const densities = densitiesOf(results.map((result) => ({ ...result, series: used.find(({ key }) => key === result.series.key) })).filter(({ series }) => series));
  const places = systems.flatMap(({ reviews }) => reviews).map((place) => areaFinding(place, seriesList.find(({ key }) => key === place.seriesKey), seriesList));
  const findings = [...listed, ...places, ...densities.flatMap(densityFindings), ...outlines];

  const conclusions = organs.flatMap(({ label, conclusion }) => (conclusion ? [{ label, text: conclusion }] : []));
  const shownKeys = new Set([...findings.map(({ decisionKey }) => decisionKey), ...used.flatMap((series) => [conclusionKey(series.key), ...series.masks.map(({ label }) => noteKey(series.key, label))])]);
  const notes = used.flatMap((series) => series.findings.filter(({ key }) => !shownKeys.has(key)));

  const labels = new Set(organs.map(({ label }) => label));
  const overTime = [
    ...organHistories(seriesList).filter(({ label }) => labels.has(label)).map((history) => ({ id: history.label, title: history.label, sizeHead: 'Volume', densityHead: 'Mean', rows: organRows(history) })),
    ...listed.filter(({ area, isRefused }) => !isRefused && area.dates?.length > 1).map(({ id, name, organ, outline, area }) => ({ id, title: `${name}, ${organ.toLowerCase()}`, outline, sizeHead: 'Largest diameter', densityHead: 'Highest', rows: focusRows(area), isFocus: true })),
    ...bodyHistory(studies),
  ];
  return {
    main,
    header: [
      ['Patient ID', subjectId], ['Study date', study.studyDate], ['Modality', study.modality], ['Body part', study.bodyPart || '–'], ...patientFacts(study),
      ['Series', used.map((series) => [seriesName(series), sliceSpacingOf(series) && `slices ${mmText(sliceSpacingOf(series))} apart`].filter(Boolean).join(', ')).join('; ')],
    ],
    organs, conclusions, notes, overTime, systems,
    densityFacts: densities.flatMap(densityFacts),
    /** The answer with the density of the liver on more than one date, and its rows. */
    densityOverTime: densities.filter(({ dates }) => dates.length > 1).slice(0, 1).map((density) => ({ density, rows: dateRows(density) })),
    hasErrors: organs.some(({ hasError }) => hasError),
    isSized: findings.some(({ area }) => !area || area.sizeMm),
    findings: findings.filter(({ isRefused }) => !isRefused),
    refused: findings.filter(({ isRefused }) => isRefused),
    otherAreas: own.length - listed.length,
    /** Suggestions a clinician has not decided about. Unusual regions are left out, as an explanation leaves them out. */
    undecided: [...own.filter(({ area }) => !isUnusual(area)), ...densities.flatMap(densityFindings)].filter(({ decisionKey }) => !decisionKey).length,
    conclusion: main?.findings.find(({ key }) => key === conclusionKey(main.key))?.text ?? '',
  };
}

/** Said once below the sizes. */
export const PRECISION = 'A size across the slices is known to about half a slice spacing either way (±). In the image it is limited by the size of a pixel.';
export const CHANGE_PRECISION = 'A change of a diameter by less than a slice spacing or a pixel can come from the measurement alone.';
