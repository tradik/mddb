/** The report of the server about one study (module `dicom`): everything stored and measured, with errors. */
import { getWithQuery, withQuery } from './http';

const paramsOf = ({ collection, study, deidentify, referenceCollection, references }) => ({ collection, study, deidentify, referenceCollection, references });

export const dicomReportMethods = {
  /**
   * The report about the study with the key `study`. `deidentify` leaves out
   * keys, the subject and dates, and `referenceCollection` has the organs
   * compared with those of other subjects. `references` is false to leave out
   * the published values beside the measurements. Measuring can take a minute.
   */
  getDicomReport(request, { signal } = {}) {
    return getWithQuery(this, '/dicom/report', paramsOf(request), { signal });
  },

  /** The same as plain text. */
  async getDicomReportText(request, { signal } = {}) {
    const { blob } = await this.requestBlob(withQuery('/dicom/report', { ...paramsOf(request), format: 'text' }), { signal });
    return blob.text();
  },
};
