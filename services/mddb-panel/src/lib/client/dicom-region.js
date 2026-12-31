/** The part of a series around one of its masks, laid into the frame of a mask of another date (module `dicom`). */
import { withQuery } from './http';

const numbers = (headers, name) => headers.get(name).split(',').map(Number);

export const dicomRegionMethods = {
  /**
   * The grey values around `mask` as `{ values, dimensions, spacingMm,
   * originMm, transform, registration }`: 16-bit values in HU, first along x (to the
   * left), then y (to the back), then z (to the head). With `reference`, a
   * mask of another series, the grid is that of the reference, so regions with
   * the same one lie voxel on voxel. `transform` is a 4×4 matrix by rows from
   * the millimetres of the reference to those of the series, and
   * `registration` says how well both fit. `size` is the most voxels a side
   * may have and `spacing` their side in millimetres, where that allows it.
   */
  async getDicomRegion({ collection, key, mask, reference, size, spacing }, { signal } = {}) {
    const { blob, headers } = await this.requestBlob(withQuery('/dicom/region', { collection, key, mask, reference, size, spacing }), { signal });
    return {
      values: new Int16Array(await blob.arrayBuffer()), // little endian, as every browser's machine
      dimensions: numbers(headers, 'X-Dicom-Dimensions'),
      spacingMm: Number(headers.get('X-Dicom-Spacing-Mm')),
      originMm: numbers(headers, 'X-Dicom-Origin-Mm'),
      transform: numbers(headers, 'X-Dicom-Transform'),
      registration: JSON.parse(headers.get('X-Dicom-Registration')),
    };
  },
};
