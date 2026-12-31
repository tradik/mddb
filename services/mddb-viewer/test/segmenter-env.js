// Made-up answers of /v1/dicom/segmenter for the patient of station-env.
import { mask, patient, withFeatures } from './station-env';

export const SERIES = 'dicom/s2/a';
export const MODEL = { id: 'made-up', version: '2' };
export const BUILTIN = { source: 'builtin', organ: 'leftKidney', current: true };
/** An outline of the left kidney or of a structure the server has no organ for, made by the model. */
export const modelMask = (tail, label, patch = {}) => mask(2, label, { key: `${SERIES}/masks/model-0a1b2c3d-${tail}`, method: 'segmenter', source: 'segmenter', model: MODEL, current: true, ...patch });
export const KIDNEY = modelMask('leftkidney', 'Left kidney', { organ: 'leftKidney', volumeMm3: 140000, current: false });
export const DUODENUM = modelMask('duodenum', 'duodenum', { structure: 'model:duodenum', volumeMm3: 50000 });

/** The patient with the outlines of the server, and those of the model when `hasRun`. */
export function outlined(hasRun = true, kidney = {}) {
  const timeline = patient();
  const series = timeline.studies[1].series[0];
  series.masks[0] = { ...series.masks[0], ...BUILTIN, ...kidney };
  if (hasRun) series.masks.push({ ...KIDNEY, current: kidney.current === false }, DUODENUM);
  return timeline;
}

export const jobOf = (state, series = {}, patch = {}) => ({ id: 'job1', collection: 'scans', state, startedAt: 1700000000, series: [{ key: SERIES, state: state === 'running' ? 'queued' : state, masks: [], notStored: [], ...series }], ...patch });
export const statusOf = (patch = {}) => ({
  contractVersion: 1, model: MODEL, ready: true, structures: [{ name: 'kidney_left', organ: 'leftKidney', stored: true }, { name: 'small_bowel', stored: false }], embeddingDimension: 4, maxJobs: 1, jobs: [], ...patch,
});
export const segmenterAnswers = (patch = {}) => ({
  ...withFeatures({ dicomSegmenter: true, dicomNovelty: true, dicomReview: true }), getDicomSegmenter: async () => statusOf(), runDicomSegmenter: async () => jobOf('running'),
  getDicomSegmenterJob: async () => jobOf('done'), cancelDicomSegmenterJob: async () => jobOf('running'), ...patch,
});
