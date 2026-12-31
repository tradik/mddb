/** What the worklist says about a study, and which studies belong together. */
import { isUsable, mainSeries } from '@panel/lib/dicom-format';
import { systemOfMask } from './system-masks';

/** The rows of the list, newest first: `{ study, main, seriesCount, imageCount, organCount }`; `main` opens the study. */
export function worklistRows(studies) {
  return studies.toReversed().map((study) => ({
    study,
    main: mainSeries(study.series),
    seriesCount: study.series.length,
    imageCount: study.series.reduce((sum, { sliceCount }) => sum + sliceCount, 0),
    organCount: new Set(study.series.flatMap(({ masks = [] }) => masks.filter((mask) => !systemOfMask(mask)).map(({ label }) => label))).size,
  }));
}

export const plural = (count, one, many = `${one}s`) => `${count} ${count === 1 ? one : many}`;

/** The study a series belongs to. */
export const studyOfSeries = (studies, key) => studies.find(({ series }) => series.some((item) => item.key === key));

/**
 * The series to compare `current` with: the main one of the nearest other
 * study, of the same modality where there is one, else another of its own
 * study. Undefined when there is nothing to compare with.
 */
export function counterpartOf(studies, current) {
  const own = studies.indexOf(studyOfSeries(studies, current.key));
  const others = studies
    .map((study, at) => ({ series: mainSeries(study.series), far: Math.abs(at - own) }))
    .filter(({ series, far }) => series && far > 0)
    .sort((a, b) => a.far - b.far)
    .map(({ series }) => series);
  return others.find(({ modality }) => modality === current.modality) ?? others[0]
    ?? studies[own].series.find((series) => isUsable(series) && series.key !== current.key);
}
