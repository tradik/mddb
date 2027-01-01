/** What of the measured spine lies in an image, as lines between voxels. */
import { PLANES } from '@panel/lib/plane-geometry';

/** The ends of an endplate that lie in a plane. */
const ENDS = { sagittal: ['front', 'back'], coronal: ['left', 'right'] };
const holds = ({ start, end }, index) => index >= start && index < end;

/**
 * `{ centreline, plates, labels }`: the levels the image goes through, with a
 * line for each endplate and a label at the middle, and the line through all of
 * them. An axial image has the label only.
 */
export function spineMarks({ vertebrae, centreline, levelsToReview }, plane, index) {
  const { axis } = PLANES[plane];
  const shown = vertebrae.filter(({ box }) => holds(box[`${axis}s`], index));
  const ends = ENDS[plane];
  const marked = new Set(levelsToReview.map(({ level }) => level));
  return {
    centreline: ends && shown.length > 0 ? centreline.map(({ voxel }) => voxel) : [],
    plates: ends ? shown.flatMap(({ level, upperEndplate, lowerEndplate }) => [upperEndplate, lowerEndplate].map((plate, side) => ({ id: `${level} ${side}`, from: plate[ends[0]].voxel, to: plate[ends[1]].voxel }))) : [],
    labels: shown.map(({ level, label, centre }) => ({ level, label, at: centre.voxel, isMarked: marked.has(level) })),
  };
}
