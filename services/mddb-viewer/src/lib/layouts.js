/** Which panes the station shows. A pane is a plane of one side, or the 3D view. */
import { PLANES } from '@panel/lib/plane-geometry';

export const LAYOUTS = {
  single: 'One image',
  wide: 'One large, two small',
  grid: 'Three planes and 3D',
};

export const SURFACE = { id: 'surface', kind: 'surface' };

const PLANE_IDS = Object.keys(PLANES);
const planePane = (plane, slot = 0) => ({ id: `${slot} ${plane}`, kind: 'plane', slot, plane });

/**
 * The panes in order. `isFlat` is a series of one image, which has no other
 * planes; `beside` puts the second side next to the first.
 */
export function panesOf({ layout, plane, isFlat, beside }) {
  const shown = isFlat ? 'axial' : plane;
  if (beside) return [planePane(shown), planePane(shown, 1)];
  if (isFlat || layout === 'single') return [planePane(shown)];
  const others = PLANE_IDS.filter((id) => id !== plane);
  if (layout === 'wide') return [planePane(plane), ...others.map((id) => planePane(id))];
  return [...PLANE_IDS.map((id) => planePane(id)), SURFACE];
}

/** The class of the grid for a list of panes. */
export function gridClass(panes, isWide) {
  if (panes.length === 1) return 'grid-cols-1 grid-rows-1';
  if (panes.length === 2) return 'grid-cols-1 grid-rows-2 md:grid-cols-2 md:grid-rows-1';
  if (isWide) return 'grid-cols-[2fr_1fr] grid-rows-2 *:first:row-span-2';
  return 'grid-cols-2 grid-rows-2';
}
