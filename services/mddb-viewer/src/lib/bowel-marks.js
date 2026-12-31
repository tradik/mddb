/** The middle lines of the parts of the bowel near an image, in the colour of their class; dashed where the section does not show the whole lumen. */
import { PLANES } from '@panel/lib/plane-geometry';
import { bowelClass } from './bowel';

const NEAR_MM = 6;

/** The lines of an image, each `{ id, points, isClear, color }`. */
export function bowelMarks({ segments }, volume, plane, index) {
  const { axis } = PLANES[plane];
  const isNear = ({ place: { voxel } }) => Math.abs(voxel[axis] - index) * volume.spacing[axis] <= NEAR_MM;
  return segments.flatMap(({ id, class: type, centreline }) => centreline.slice(1).flatMap((section, at) => {
    const before = centreline[at];
    if (!isNear(before) || !isNear(section)) return [];
    return [{ id: `${id} ${at}`, color: bowelClass(type).color, isClear: before.wholeLumen && section.wholeLumen, points: [before.place.voxel, section.place.voxel] }];
  }));
}
