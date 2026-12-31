/**
 * Masks of a series (module `dicom`): a region grown from points, or a label
 * volume made elsewhere. A mask is a document, so deleteDocument removes it.
 */
import { postJson } from './http';

/** The language every document of the module is stored under. */
export const DICOM_LANG = 'en_US';

export const dicomMaskMethods = {
  /**
   * Grows a region from `seeds` (`{ slice, row, column }`, from 0) through
   * values from `huMin` to `huMax`, or within `tolerance` of the seeds, and
   * stores it as a mask, in place of one with the same label. `slices` is
   * `{ start, end }`, end not included.
   */
  segmentDicom({ collection, key, label, seeds, huMin, huMax, tolerance, slices, openingRadius }, { signal } = {}) {
    return postJson(this, '/dicom/segment', { collection, key, label, seeds, huMin, huMax, tolerance, slices, openingRadius }, { signal });
  },

  /**
   * Stores the labels of a label volume as masks: `{ masks, problems }`.
   * `labels` maps "1".."255" to texts. The server needs the file last.
   */
  importDicomMask({ collection, key, labels, file }, { signal } = {}) {
    const form = new FormData();
    form.append('collection', collection);
    form.append('key', key);
    form.append('labels', JSON.stringify(labels));
    form.append('volume', file);
    return this.postForm('/dicom/mask', form, { signal });
  },
};
