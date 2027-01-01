/**
 * Cuts through the cubes of region.js. A point is `[left, back, head]` in
 * millimetres from the middle of the organ. Each plane runs across `through`
 * and shows `across` from left to right and `down` from top to bottom, as
 * images are read: the patient's right on the left, the head or the front up.
 */
import { PLANES } from '@panel/lib/plane-geometry';

export const CUTS = {
  axial: { ...PLANES.axial, through: 2, across: 0, down: 1, downSign: 1, letters: { left: 'R', right: 'L', top: 'A', bottom: 'P' } },
  coronal: { ...PLANES.coronal, through: 1, across: 0, down: 2, downSign: -1, letters: { left: 'R', right: 'L', top: 'H', bottom: 'F' } },
  sagittal: { ...PLANES.sagittal, through: 0, across: 1, down: 2, downSign: -1, letters: { left: 'A', right: 'P', top: 'H', bottom: 'F' } },
};

/** Where a positive and a negative offset lead, by axis. */
const WAYS = [['to the patient’s left', 'to the patient’s right'], ['to the back', 'to the front'], ['towards the head', 'towards the feet']];

/** "12 mm towards the head", from the middle of the organ. */
export function offsetText(axis, mm) {
  const rounded = Math.round(mm);
  if (rounded === 0) return '0 mm';
  return `${Math.abs(rounded)} mm ${WAYS[axis][rounded > 0 ? 0 : 1]}`;
}

/** The sides of a cut: its pixels and millimetres, and where its top left corner lies. */
export function cutGeometry({ step, size, origin }, { across, down, downSign }) {
  const [width, height] = [size[across], size[down]];
  const last = origin[down] + (height - 1) * step;
  return {
    width, height, widthMm: width * step, heightMm: height * step,
    left: origin[across] - step / 2, top: (downSign > 0 ? origin[down] : -last) - step / 2,
  };
}

/** The place of a point in a cut, in millimetres from its top left corner. */
export const placeIn = (geometry, { across, down, downSign }, point) => ({ x: point[across] - geometry.left, y: downSign * point[down] - geometry.top });

/** `point` moved to a place of a cut, given as shares of its sides. */
export function pointAt(geometry, { across, down, downSign }, point, { x, y }) {
  const moved = [...point];
  moved[across] = Math.round(geometry.left + x * geometry.widthMm);
  moved[down] = Math.round(geometry.top + y * geometry.heightMm) * downSign;
  return moved;
}

/** The first and last offset of the grid along an axis. */
export const reachOf = ({ step, size, origin }, axis) => ({ min: origin[axis], max: origin[axis] + (size[axis] - 1) * step });

export function clampPoint(grid, point) {
  return point.map((mm, axis) => {
    const { min, max } = reachOf(grid, axis);
    return Math.max(min, Math.min(max, mm));
  });
}

export const isInGrid = (grid, point) => point.every((mm, axis) => {
  const { min, max } = reachOf(grid, axis);
  return mm >= min && mm <= max;
});

/** The stored grey levels of the cut at `mm` along its axis, row by row. */
export function cutLevels(cube, { step, size, origin }, { through, across, down, downSign }, mm) {
  const strides = [1, size[0], size[0] * size[1]];
  const [width, height] = [size[across], size[down]];
  const start = Math.round((mm - origin[through]) / step) * strides[through];
  const levels = new Uint8Array(width * height);
  for (let y = 0; y < height; y += 1) {
    const row = start + (downSign > 0 ? y : height - 1 - y) * strides[down];
    for (let x = 0; x < width; x += 1) levels[y * width + x] = cube[row + x * strides[across]];
  }
  return levels;
}

/** A value of the images for a grey level of the window `stored`. */
const valueOf = (level, stored) => stored.center - stored.width / 2 + (level / 255) * stored.width;

/** Grey levels of the window `stored` as RGBA in another window; with `tint`, `[r, g, b]`, in that colour. */
export function paintLevels(pixels, levels, stored, { center, width }, tint = [255, 255, 255]) {
  const shades = Array.from({ length: 256 }, (_, level) => Math.max(0, Math.min(1, (valueOf(level, stored) - center) / width + 0.5)));
  levels.forEach((level, at) => {
    const shade = shades[level];
    pixels.set([tint[0] * shade, tint[1] * shade, tint[2] * shade, 255], at * 4);
  });
}

/** The mean of every pixel with its neighbours: less noise in a difference. */
export function smoothed(levels, width, height) {
  const out = new Uint8Array(levels.length);
  for (let y = 0; y < height; y += 1) {
    for (let x = 0; x < width; x += 1) {
      let [sum, count] = [0, 0];
      for (let row = Math.max(0, y - 1); row <= Math.min(height - 1, y + 1); row += 1) {
        for (let column = Math.max(0, x - 1); column <= Math.min(width - 1, x + 1); column += 1) {
          sum += levels[row * width + column];
          count += 1;
        }
      }
      out[y * width + x] = Math.round(sum / count);
    }
  }
  return out;
}
