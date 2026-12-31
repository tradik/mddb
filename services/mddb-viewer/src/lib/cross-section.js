/** An image at right angles to a vessel, cut from the slices around one place of its centreline. */
import { fillCube, emptyCube } from './region';

/** Holds soft tissue and blood with contrast agent. */
const WINDOW = { center: 150, width: 700 };
const STEP_MM = 1;
/** What is shown beside the vessel on each side, in millimetres. */
const MARGIN_MM = 12;

const dot = (a, b) => a.reduce((sum, value, axis) => sum + value * b[axis], 0);
const unit = (a) => a.map((value) => value / Math.hypot(...a));
/** What is left of `a` at right angles to `direction`. */
const across = (a, direction) => unit(a.map((value, axis) => value - dot(a, direction) * direction[axis]));

/** The sides of the image, from left to right and from top to bottom, as an axial image has them where the vessel runs down. */
export function sidesOf(direction) {
  const right = across(Math.abs(direction[0]) < 0.9 ? [1, 0, 0] : [0, 1, 0], direction);
  const cross = [direction[1] * right[2] - direction[2] * right[1], direction[2] * right[0] - direction[0] * right[2], direction[0] * right[1] - direction[1] * right[0]];
  const isDown = Math.abs(cross[1]) > 0.5 ? cross[1] > 0 : cross[2] < 0;
  return { right, down: isDown ? cross : cross.map((value) => -value) };
}

/** Half the side of the image, in millimetres. */
export const halfOf = ({ maxMm }) => Math.ceil(maxMm / 2 + MARGIN_MM);

/** The outline of the cross-section in the image, in its pixels. */
export function outlineIn({ centre, direction, outline, maxMm }) {
  const { right, down } = sidesOf(direction);
  const half = halfOf({ maxMm });
  return outline.map((mm) => {
    const from = mm.map((value, axis) => value - centre.mm[axis]);
    return { x: dot(from, right) + half + 0.5, y: dot(from, down) + half + 0.5 };
  });
}

function sample(cube, { size, origin }, point) {
  const at = point.map((mm, axis) => Math.max(0, Math.min(size[axis] - 1.001, (mm - origin[axis]) / STEP_MM)));
  const low = at.map(Math.floor);
  let sum = 0;
  for (let corner = 0; corner < 8; corner += 1) {
    const place = low.map((value, axis) => Math.min(size[axis] - 1, value + ((corner >> axis) & 1)));
    const weight = at.reduce((share, value, axis) => share * (((corner >> axis) & 1) ? value - low[axis] : 1 - value + low[axis]), 1);
    sum += weight * cube[place[0] + size[0] * (place[1] + size[1] * place[2])];
  }
  return sum;
}

/** The grey levels of the image, row by row, `{ levels, side }`; only the slices it goes through are read. */
export async function crossSection({ collection, series, volume, station }, signal) {
  const { centre, direction } = station;
  const { right, down } = sidesOf(direction);
  const half = halfOf(station);
  const reach = [0, 1, 2].map((axis) => Math.ceil((Math.abs(right[axis]) + Math.abs(down[axis])) * half) + 1);
  const grid = { step: STEP_MM, size: reach.map((count) => 2 * count + 1), origin: reach.map((count) => -count) };
  const cube = emptyCube(grid);
  await fillCube(cube, { collection, series, grid, box: { centre: centre.voxel, volume }, stored: WINDOW }, { signal, onProgress: () => {} });
  const side = 2 * half + 1;
  const levels = new Uint8ClampedArray(side * side);
  for (let y = 0; y < side; y += 1) {
    for (let x = 0; x < side; x += 1) levels[y * side + x] = sample(cube, grid, right.map((value, axis) => value * (x - half) + down[axis] * (y - half)));
  }
  return { levels, side };
}
