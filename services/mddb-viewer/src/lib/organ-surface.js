import { liveMasks } from '@panel/lib/dicom-masks';
import mddbClient from '@panel/lib/mddb-client';

/**
 * The address of the surface of a mask. A mask made again keeps its key, so
 * its size stands in the fragment: the address changes with it, and the
 * browser does not send that part. `reference` is a mask of another date whose
 * frame the surface is put into.
 */
export function maskSurface(collection, series, mask, reference) {
  return `${mddbClient.dicomSurfaceUrl({ collection, key: series.key, mask: mask.key, reference })}#${mask.voxelCount}`;
}

export const organSurface = (collection, series, label) => maskSurface(collection, series, liveMasks(series, label)[0]);

/** The masks of `first` whose label also has a mask on `second`, the largest first. */
export function sharedOrgans(first, second) {
  return liveMasks(first).filter(({ label }) => liveMasks(second, label).length > 0).sort((a, b) => b.voxelCount - a.voxelCount);
}
