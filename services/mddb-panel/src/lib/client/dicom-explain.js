/**
 * Explanations of the results of a study for the patient (module `dicom`),
 * drafted by the model provider of the server and approved by a clinician.
 */
import { getWithQuery, postJson } from './http';

export const dicomExplainMethods = {
  /**
   * Sends measurements and the status of the findings of the study `key` to the
   * model provider and stores the draft: `{ explanation, notIncluded }`.
   * `explanation.sent` is what the model got, and `notIncluded` the keys of
   * confirmed findings it was not told of. `readingLevel` is `simple` or
   * `standard`. `focus` goes to the model as typed, and
   * `includeOutcomeEstimates` adds the published estimates for a stone.
   */
  explainDicom({ collection, key, language, readingLevel, focus, includeOutcomeEstimates }, { signal } = {}) {
    return postJson(this, '/dicom/explain', { collection, key, language, readingLevel, focus, includeOutcomeEstimates }, { signal });
  },

  /** Stores the text a clinician approves for the draft `key` beside it: `{ explanation }`. */
  approveDicomExplanation({ collection, key, text }, { signal } = {}) {
    return postJson(this, '/dicom/explain/approve', { collection, key, text }, { signal });
  },

  /** The explanations of the study `key`, the oldest first; without write access the approved ones only. */
  getDicomExplanations({ collection, key }, { signal } = {}) {
    return getWithQuery(this, '/dicom/explanations', { collection, key }, { signal });
  },
};
