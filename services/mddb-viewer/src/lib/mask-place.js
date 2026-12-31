import { DICOM_LANG } from '@panel/lib/client/dicom-masks';
import mddbClient from '@panel/lib/mddb-client';

/**
 * A voxel inside a mask: the first point it was grown from, or null for a
 * mask that was imported and has none.
 */
export async function placeOfMask(collection, mask) {
  const { meta } = await mddbClient.getDocument({ collection, key: mask.key, lang: DICOM_LANG });
  const [slice, row, column] = (meta?.seeds?.[0] ?? '').split(',').map(Number);
  return column === undefined ? null : { slice, row, column };
}
