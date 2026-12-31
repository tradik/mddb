/**
 * The segmentation model the operator connected (module `dicom`). Running it
 * sends the values of a series from the server to that service, which needs
 * write access. What comes back are masks beside those of the server; for each
 * organ and series one of them is the current one, which reports use.
 */
import { getWithQuery, postJson } from './http';

export const dicomSegmenterMethods = {
  /** `{ model, ready, structures, embeddingDimension, problem, maxJobs, jobs }`; the jobs are those of the collection, the latest first. */
  getDicomSegmenter({ collection }, { signal } = {}) {
    return getWithQuery(this, '/dicom/segmenter', { collection }, { signal });
  },

  /** Starts a job for a series (`key`) or a `study` and answers with it. `allowRecognizable` also sends a scan of the head. */
  runDicomSegmenter({ collection, key, study, allowRecognizable }, { signal } = {}) {
    return postJson(this, '/dicom/segmenter/run', { collection, key, study, allowRecognizable }, { signal });
  },

  /** A job with its series: `{ id, state, series: [{ key, state, progress, masks, notStored }] }`. Jobs end with the server process. */
  getDicomSegmenterJob({ collection, id }, { signal } = {}) {
    return getWithQuery(this, '/dicom/segmenter/job', { collection, id }, { signal });
  },

  /** Ends a job; the answer may still say that it is running. */
  cancelDicomSegmenterJob({ collection, id }, { signal } = {}) {
    return postJson(this, '/dicom/segmenter/cancel', { collection, id }, { signal });
  },

  /** Makes `mask` the outline of its organ that reports and comparisons use: `{ organ, outlines }`. */
  setCurrentDicomMask({ collection, mask }) {
    return postJson(this, '/dicom/mask/current', { collection, mask });
  },
};
