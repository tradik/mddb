/**
 * Medical imaging (module `dicom`): studies of one subject by date, drawn
 * slices, measurements, comparison across dates and 3D surfaces. Mixed into
 * the MDDB client through client/index.js, so `this` is the client. Series
 * keys come from getDicomTimeline. `signal` aborts a request.
 */
import { getWithQuery, postJson, withQuery } from './http';

/** A numeric header, or null when the answer has none. */
function numberHeader(headers, name) {
  const raw = headers.get(name);
  return raw === null || raw === '' ? null : Number(raw);
}

/** A header "column,row,slice" as an object of the three, or null. */
function voxelHeader(headers, name) {
  const raw = headers.get(name);
  if (!raw) return null;
  const [column, row, slice] = raw.split(',').map(Number);
  return { column, row, slice };
}

/**
 * What a picture shows, from the headers of its answer. `index` counts along
 * its plane; `rows`, `columns` and `sliceCount` are those of the stored
 * series in every plane. `origin` is the voxel at the centre of the top left
 * pixel and `stepX` and `stepY` lead to the next pixel to the right and below.
 */
export function dicomImageInfo(headers) {
  return {
    plane: headers.get('X-Dicom-Plane') || 'axial',
    index: numberHeader(headers, 'X-Dicom-Index'),
    rows: numberHeader(headers, 'X-Dicom-Rows'),
    columns: numberHeader(headers, 'X-Dicom-Columns'),
    sliceCount: numberHeader(headers, 'X-Dicom-Slice-Count'),
    center: numberHeader(headers, 'X-Dicom-Window-Center'),
    width: numberHeader(headers, 'X-Dicom-Window-Width'),
    unit: headers.get('X-Dicom-Unit') || '',
    positionMm: numberHeader(headers, 'X-Dicom-Slice-Position-Mm'),
    pixelWidthMm: numberHeader(headers, 'X-Dicom-Pixel-Width-Mm'),
    pixelHeightMm: numberHeader(headers, 'X-Dicom-Pixel-Height-Mm'),
    origin: voxelHeader(headers, 'X-Dicom-Voxel-Origin'),
    stepX: voxelHeader(headers, 'X-Dicom-Voxel-Step-X'),
    stepY: voxelHeader(headers, 'X-Dicom-Voxel-Step-Y'),
    mask: headers.get('X-Dicom-Mask') || '',
    burnedIn: headers.get('X-Dicom-Burned-In') || 'unknown',
    warning: headers.get('X-Dicom-Warning') || '',
  };
}

export const dicomMethods = {
  /** `{ collection, subjectId, total, truncated, studies }`, oldest study first. */
  getDicomTimeline({ collection, subjectId, bodyPart, modality }, { signal } = {}) {
    return getWithQuery(this, '/dicom/timeline', { collection, subjectId, bodyPart, modality }, { signal });
  },

  /**
   * One picture as `{ blob, info }`; `plane` is axial (the default), coronal
   * or sagittal. Without center and width, the stored window. `mask` is the
   * key of a mask whose outline is drawn on it.
   */
  async getDicomImage({ collection, key, plane, index, center, width, maxSize, mask }, { signal } = {}) {
    const path = withQuery('/dicom/image', { collection, key, plane, index, center, width, maxSize, mask });
    const { blob, headers } = await this.requestBlob(path, { signal });
    return { blob, info: dicomImageInfo(headers) };
  },

  /**
   * Statistics of a series, of a part of it, or inside `mask`. `slices` and
   * the `rows` and `columns` of `box` are `{ start, end }`, end not included.
   */
  measureDicom({ collection, key, slices, box, mask }, { signal } = {}) {
    return postJson(this, '/dicom/measure', { collection, key, slices, box, mask }, { signal });
  },

  /** Compares 2 to 64 series, or their masks with `label`; `baseline` is a series key. */
  compareDicom({ collection, series, label, baseline, minChangePercent }, { signal } = {}) {
    return postJson(this, '/dicom/compare', { collection, series, label, baseline, minChangePercent }, { signal });
  },

  /**
   * The address of a surface, of a range or of `mask`, for fetchDicomSurface.
   * `reference`, a mask of another date, puts it into the frame of that one.
   */
  dicomSurfaceUrl({ collection, key, huMin, huMax, mask, reference }) {
    return this.baseUrl + withQuery('/dicom/surface', { collection, key, huMin, huMax, mask, reference });
  },

  /** The bytes of the GLB file at an address from dicomSurfaceUrl. */
  async fetchDicomSurface(url, { signal } = {}) {
    const { blob } = await this.requestBlob(url.slice(this.baseUrl.length), { signal });
    return blob.arrayBuffer();
  },
};
