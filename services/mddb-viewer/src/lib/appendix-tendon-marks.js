/** The appendix and the dense foci at attachments of tendons where an image goes through them. */
import { PLANES } from '@panel/lib/plane-geometry';
import { FOCUS_KINDS } from './entheses';
import { ringAt, vesselsMarks } from './vessels-marks';

/** How wide a cross-section is drawn whose diameter was not measured. */
const USUAL_MM = 6;
/** A ring is drawn a little outside of a focus, so that the focus shows. */
const MARGIN_MM = 2;

/** The tube from the caecum to its end, drawn like a vessel: dashed where its diameter was not measured. */
export function appendixMarks({ centreline }, volume, plane, index) {
  const stations = centreline.map(({ place, diameterMm }) => ({ centre: place, radiusMm: (diameterMm?.value ?? USUAL_MM) / 2, disturbed: diameterMm === null }));
  return vesselsMarks({ systems: [{ system: 'appendix', segments: [{ id: 0, name: 'appendix', stations }] }] }, volume, plane, index).map((line) => ({ ...line, color: undefined }));
}

/** A ring around each dense focus, in the colour of what it may be. */
export function enthesesMarks({ foci }, { spacing }, plane, index) {
  const { axis } = PLANES[plane];
  return foci.flatMap(({ centre: { voxel }, diametersMm: [longest], kind }, at) => {
    const radiusMm = longest.value / 2 + MARGIN_MM;
    return Math.abs(voxel[axis] - index) * spacing[axis] <= radiusMm ? [{ id: at, isClear: true, color: FOCUS_KINDS[kind]?.color, points: ringAt({ voxel, radiusMm }, axis, spacing) }] : [];
  });
}
