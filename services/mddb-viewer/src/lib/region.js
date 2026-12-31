/**
 * The part of a series around an organ as a cube of equal steps along the
 * patient's axes, so that the same place of every date has the same address.
 * The cubes are cut in the browser: moving through them asks the server for
 * nothing.
 */
import { pixelOf } from '@panel/lib/plane-geometry';
import { drawMatrix, readingGeometry } from '@panel/lib/reading-layout';
import { fetchPicture } from '@panel/lib/slice-picture';
import { whenFree } from './when-free';

/**
 * The windows the pictures are asked for in. A grey level stands for 2 HU in
 * the first, which holds soft tissue, and for 8 HU in the second, which also
 * holds bone and dense foci.
 */
export const STORED = { center: 50, width: 512 };
export const STORED_DENSE = { center: 900, width: 2048 };
/** What is kept around the organ, in millimetres. */
const MARGIN_MM = 15;
/** An organ longer than this is kept in steps of 2 mm. */
const FINE_MM = 180;
/** Pictures asked for at a time, for each date. */
const PARALLEL = 3;

/** The grid all dates share: `{ step, size, origin }` in millimetres around the middle of the organ. */
export function gridFor(boxes) {
  const reach = [0, 1, 2].map((axis) => Math.max(...boxes.map(({ sizeMm }) => sizeMm[axis])) / 2 + MARGIN_MM);
  const step = Math.max(...reach) * 2 > FINE_MM ? 2 : 1;
  const half = reach.map((mm) => Math.ceil(mm / step));
  return { step, size: half.map((count) => 2 * count + 1), origin: half.map((count) => -count * step) };
}

/** The slice of the series at each height of the grid, those nearest the middle first: `[slice, heights]`. */
function slicesOf({ step, size, origin }, { centre, volume }) {
  const bySlice = new Map();
  for (let z = 0; z < size[2]; z += 1) {
    const slice = Math.round(centre.slice + (volume.axes.slice.sign * (origin[2] + z * step)) / volume.spacing.slice);
    if (slice >= 0 && slice < volume.size.slice) bySlice.set(slice, [...(bySlice.get(slice) ?? []), z]);
  }
  return [...bySlice].sort(([a], [b]) => Math.abs(a - centre.slice) - Math.abs(b - centre.slice));
}

/** Draws the picture of a slice onto the grid and returns its grey levels. */
function levelsOf(context, { bitmap, geometry }, { step, size, origin }, { centre, volume }) {
  const [width, height] = size;
  const shown = readingGeometry(geometry, volume.axes);
  const middle = pixelOf(centre, shown);
  const scale = [shown.widthMm / shown.width / step, shown.heightMm / shown.height / step];
  context.resetTransform();
  context.clearRect(0, 0, width, height);
  context.setTransform(scale[0], 0, 0, scale[1], 0.5 - origin[0] / step - middle.x * scale[0], 0.5 - origin[1] / step - middle.y * scale[1]);
  context.transform(...drawMatrix(shown));
  context.drawImage(bitmap, 0, 0);
  return context.getImageData(0, 0, width, height).data;
}

/** A cube without any grey level yet. */
export const emptyCube = ({ size }) => new Uint8Array(size[0] * size[1] * size[2]);

/**
 * Fills `cube` with the grey levels of a series around `box` (organ-box), in
 * the window `stored`, and calls `onProgress(done, total)`. The middle of the organ comes first.
 */
export async function fillCube(cube, { collection, series, grid, box, stored }, { signal, onProgress }) {
  const [width, height] = grid.size;
  const canvas = Object.assign(document.createElement('canvas'), { width, height });
  const context = canvas.getContext('2d', { willReadFrequently: true });
  const slices = slicesOf(grid, box);
  const total = slices.length;
  let done = 0;
  const work = async () => {
    for (let next = slices.shift(); next; next = slices.shift()) {
      const [index, heights] = next;
      const picture = await whenFree(() => fetchPicture({ collection, key: series.key, plane: 'axial', index, ...stored }, { signal }), signal);
      signal.throwIfAborted();
      const levels = levelsOf(context, picture, grid, box);
      for (const z of heights) {
        const start = z * width * height;
        for (let at = 0; at < width * height; at += 1) cube[start + at] = levels[at * 4];
      }
      done += 1;
      onProgress(done, total);
    }
  };
  await Promise.all(Array.from({ length: PARALLEL }, work));
}
