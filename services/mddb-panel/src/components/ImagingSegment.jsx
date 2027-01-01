import { pointLabel } from '../lib/dicom-segment';
import ImagingSegmentForm from './ImagingSegmentForm';
import { hintClass, secondaryButton } from './training-styles';

/**
 * Sets points at the crosshair, from any plane, and grows a region from them.
 * `voxel` is the place of the crosshair; `seeds` are the points of useSeeds.
 */
export default function ImagingSegment({ collection, series, voxel, seeds, onCreated }) {
  return (
    <section aria-label="Mark a structure" className="space-y-3">
      <p className={hintClass}>Put the crosshair inside the structure in any plane, then set a point there. Enter does the same while an image has the focus.</p>
      <output className="block text-sm text-fg">Crosshair at {pointLabel(voxel)}. Points set: {seeds.points.length}.</output>
      <button type="button" className={secondaryButton} onClick={() => seeds.add(voxel)}>Segment from this point</button>
      <ImagingSegmentForm collection={collection} series={series} slice={voxel.slice} points={seeds.points} onRemovePoint={seeds.remove} onCreated={onCreated} />
    </section>
  );
}
