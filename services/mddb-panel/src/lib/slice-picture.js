import mddbClient from './mddb-client';
import { pictureGeometry } from './plane-geometry';

/**
 * Fetches and decodes one picture for the slice loader:
 * `{ bitmap, info, geometry }`. `outline` is the label of the mask in the
 * request and comes back as `info.outline` when the mask reaches this
 * picture. `version` only tells apart masks made again under the same key.
 */
export async function fetchPicture({ outline, version: _version, ...request }, { signal }) {
  const { blob, info } = await mddbClient.getDicomImage(request, { signal });
  if (info.plane !== request.plane) {
    throw Object.assign(new Error('This server draws axial slices only.'), { status: 501 });
  }
  const bitmap = await createImageBitmap(blob);
  return {
    bitmap,
    info: { ...info, outline: info.mask === 'none' ? undefined : outline },
    geometry: pictureGeometry(info, bitmap),
  };
}
