/**
 * Which series are open in the viewer and where:
 * `{ sides: [{ key, voxel }], locked, only }`. One side is the usual layout;
 * two sides show the same plane of two series. `voxel` may miss parts until
 * the size of the series is known; plane-geometry places them in the middle.
 * `only` is the plane, or `surface`, shown alone; null shows all of them.
 */

/** A series opened at a slice, or at its middle. */
export const sideOf = (key, slice) => ({ key, voxel: slice === undefined ? {} : { slice } });

export function openedViewer({ key, index }) {
  return { sides: [sideOf(key, index)], locked: true, only: null };
}

/** Shows another series on the first side; a series cannot stand beside itself. */
export function openMain(state, key) {
  const others = state.sides.slice(1).filter((side) => side.key !== key);
  return { ...state, sides: [sideOf(key), ...(state.locked ? others.map((side) => sideOf(side.key)) : others)] };
}

/** Whether the place of a side was never set; a locked one then follows the first side. */
export const isUnset = ({ voxel }) => Object.keys(voxel).length === 0;

/** Locks the sides, which brings the second to the first, or leaves it at `voxel`. */
export function setLocked(state, locked, voxel) {
  const [main, second] = state.sides;
  return { ...state, locked, sides: [main, { ...second, voxel: locked ? {} : voxel }] };
}

/** Puts a series beside the first one, or takes it away when it is there. */
export function toggleBeside(state, key) {
  const [main, second] = state.sides;
  if (second?.key === key) return { ...state, sides: [main], only: null };
  return { ...state, sides: [main, sideOf(key)], only: state.only === 'surface' ? null : state.only };
}

/** Moves one side; `match` gives the place on the other side while they are locked. */
export function moveSide(state, slot, voxel, match) {
  const sides = state.sides.map((side, i) => {
    if (i === slot) return { ...side, voxel };
    return state.locked && match ? { ...side, voxel: match(voxel) } : side;
  });
  return { ...state, sides };
}
