/** How large a dense focus is: its longest diameter and its extents along the axes of the patient. */
import { formatValue } from '@panel/lib/dicom-format';
import { patientAxes } from '@panel/lib/reading-layout';

/** The axes of the patient, as DICOM counts them. */
export const DIRECTIONS = ['left to right', 'front to back', 'head to feet'];
/** The order of the server's `sizeMm`. */
const AXES = ['column', 'row', 'slice'];
/** For a series scanned at an angle, or that does not say how the patient lay. */
const STORED_DIRECTIONS = { column: 'across the image', row: 'down the image', slice: 'across the slices' };

const rounded = (mm) => Math.round(mm * 10) / 10;
export const mmText = (mm) => `${formatValue(rounded(mm))} mm`;

/** The distance from slice to slice, which is not their thickness. Undefined when the series does not say. */
export const sliceSpacingOf = ({ coverageMm, sliceCount }) => (coverageMm === undefined ? undefined : coverageMm / sliceCount);

/** The three extents, the largest first: `{ mm, direction, axis }`, where `axis` is that of the stored volume. */
export function diametersOf(sizeMm, { orientation }) {
  const axes = patientAxes(orientation);
  return sizeMm.map((mm, at) => ({ mm, axis: AXES[at], direction: axes ? DIRECTIONS[axes[AXES[at]].patient] : STORED_DIRECTIONS[AXES[at]] })).sort((a, b) => b.mm - a.mm);
}

/** The extents as one text. That across the slices names their spacing, on which its precision depends. */
export function diametersText(sizeMm, series) {
  const spacing = sliceSpacingOf(series);
  const spacingNote = spacing === undefined ? '' : ` (slices ${mmText(spacing)} apart)`;
  return diametersOf(sizeMm, series).map(({ mm, axis, direction }) => `${mmText(mm)} ${direction}${axis === 'slice' ? spacingNote : ''}`).join(', ');
}

/** The longest diameter of a stored focus; the server measures it between voxels in any direction. */
export const longestMm = ({ focus, sizeMm }) => focus?.maxDiameterMm ?? (sizeMm && Math.max(...sizeMm));
