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
   * `{ start, end }`, end not included, and so are the `rows` and `columns` of
   * `box`; both keep the region inside a part of the volume. With `organ`
   * (`liver`, `spleen`, `leftKidney`, `rightKidney`) in place of all of these
   * the server finds the organ and labels the mask itself. `name` makes the
   * key of the mask in place of the label, so another label renames it. `focus`
   * (`{ mask, centre }`) stores a dense focus of reviewDicom, by the mask that
   * was reviewed and the centre given there.
   */
  segmentDicom({ collection, key, organ, focus, label, name, seeds, huMin, huMax, tolerance, slices, box, openingRadius }, { signal } = {}) {
    return postJson(this, '/dicom/segment', { collection, key, organ, focus, label, name, seeds, huMin, huMax, tolerance, slices, box, openingRadius }, { signal });
  },

  /**
   * Lets the server look for all organs it can find in a series, or for those
   * named in `organs`, and store a mask of each. `replace` makes those that are
   * there again. The answer is `{ organs: [{ organ, label, status, reason,
   * message, maskKey, caveats }], notLocated, caveats }`; it can take minutes.
   */
  findDicomOrgans({ collection, key, organs, prefer, replace }, { signal } = {}) {
    return postJson(this, '/dicom/organs', { collection, key, organs, prefer, replace }, { signal });
  },

  /**
   * Measures inside `mask` of a series and lists areas that differ from the
   * rest of it, and changes between the dates. Stores nothing. The limits
   * default to those of the server. `novelty` (`{ sets, minZ, space,
   * referenceCollection, similarTo }`) also compares small cubes of the
   * structure by vectors, those of the server or with the `space` `segmenter`
   * those of the segmentation model, and with `similarTo`, a voxel, lists places like it.
   * `references` is false to leave out the published values beside the measurements.
   */
  reviewDicom({ collection, key, mask, minZ, minVolumeMl, minVolumeChangePercent, minMeanChangeHu, novelty, references }, { signal } = {}) {
    return postJson(this, '/dicom/review', { collection, key, mask, minZ, minVolumeMl, minVolumeChangePercent, minMeanChangeHu, novelty, references }, { signal });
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
