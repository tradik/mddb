/**
 * Descriptions of a series written by a language model (module `dicom`, off
 * unless the server is set up for it). A description is a document, so
 * deleteDocument removes it; the timeline lists the stored ones.
 */
import { postJson } from './http';

export const dicomDescribeMethods = {
  /**
   * Sends slices of a series to the model provider of the server and stores
   * the answer: `{ description }`. `slices` are up to 16 indexes from 0; with
   * `count` the server spreads that many over the series. `focus` goes to the
   * model as typed. `allowRecognizable` repeats a request the server refused
   * because the series shows a head or a face.
   */
  describeDicom({ collection, key, slices, count, window, language, focus, allowRecognizable }, { signal } = {}) {
    return postJson(this, '/dicom/describe', { collection, key, slices, count, window, language, focus, allowRecognizable }, { signal });
  },
};
