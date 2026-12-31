/**
 * Where an organ lies in its series. The server gives the surface of a mask
 * in the scanner's millimetres and pictures in voxels, but nothing that says
 * how both belong together across a slice. The outline of the mask on one
 * slice does: its middle is that of the surface at the same height.
 */
import { fetchSurface } from '@panel/lib/fetch-surface';
import { parseGlb } from '@panel/lib/glb';
import { fetchPicture } from '@panel/lib/slice-picture';
import { factsRequest, volumeOf } from '@panel/lib/use-pictures';
import { BLACK_WINDOW, OUTLINE } from './mask-picture';
import { maskSurface } from './organ-surface';
import { whenFree } from './when-free';

const MM = 1000;
const HEAD = 2;

/** The size and scale of a series, from its first and last picture. */
export async function fetchVolume(collection, series, signal) {
  const facts = (index) => whenFree(() => fetchPicture(factsRequest(collection, series, index), { signal }), signal);
  const [first, last] = await Promise.all([facts(0), facts(series.sliceCount - 1)]);
  return volumeOf(series, first, last);
}

/** Whether the slices run along the body and their places are known. */
export const isPlaceable = ({ axes, firstMm, lastMm }) => axes?.slice.patient === HEAD && firstMm !== null && lastMm !== null && firstMm !== lastMm;

const middle = ([low, high]) => (low + high) / 2;

/** Lowest and highest place of the surface to the left and to the back, at a height, within half a slice. */
function surfaceAt(positions, heightMm, reachMm) {
  const range = [[Infinity, -Infinity], [Infinity, -Infinity]];
  for (let at = 0; at < positions.length; at += 3) {
    if (Math.abs(positions[at + HEAD] * MM - heightMm) > reachMm) continue;
    for (const axis of [0, 1]) {
      const place = positions[at + axis] * MM;
      if (place < range[axis][0]) range[axis][0] = place;
      if (place > range[axis][1]) range[axis][1] = place;
    }
  }
  return range;
}

/** Lowest and highest row and column of the outline on a picture. */
function outlineOf({ bitmap, geometry }) {
  const { width, height } = bitmap;
  const canvas = Object.assign(document.createElement('canvas'), { width, height });
  const context = canvas.getContext('2d', { willReadFrequently: true });
  context.drawImage(bitmap, 0, 0);
  const { data } = context.getImageData(0, 0, width, height);
  const [x, y] = [[Infinity, -Infinity], [Infinity, -Infinity]];
  for (let at = 0; at < width * height; at += 1) {
    if (data[at * 4] < OUTLINE) continue;
    const [column, row] = [at % width, Math.floor(at / width)];
    x[0] = Math.min(x[0], column);
    x[1] = Math.max(x[1], column);
    y[0] = Math.min(y[0], row);
    y[1] = Math.max(y[1], row);
  }
  const voxel = (side, range) => side.start + middle(range) * side.step;
  return { [geometry.across.axis]: voxel(geometry.across, x), [geometry.down.axis]: voxel(geometry.down, y) };
}

/**
 * The surface of a mask and its place: `{ mesh, volume, centre, centreMm,
 * sizeMm }`. `centre` is a voxel with fractions; the millimetres count along
 * the patient's axes: to the left, to the back, to the head.
 */
export async function fetchOrganBox({ collection, series, mask }, signal) {
  const [volume, file] = await Promise.all([
    fetchVolume(collection, series, signal),
    whenFree(() => fetchSurface(maskSurface(collection, series, mask), { signal }), signal),
  ]);
  if (!isPlaceable(volume)) throw new Error('This series was scanned at an angle or does not say where its slices lie, so it cannot be placed.');
  const mesh = parseGlb(file);
  if (mesh.empty) throw new Error('The stored outline of this organ is empty.');
  const { min, max } = mesh.bounds;
  const centreMm = [0, 1, 2].map((axis) => middle([min[axis], max[axis]]) * MM);
  const { firstMm, lastMm, size, spacing, axes } = volume;
  const sliceAt = (heightMm) => ((heightMm * axes.slice.sign - firstMm) / (lastMm - firstMm)) * (size.slice - 1);

  const index = Math.round(sliceAt(centreMm[HEAD]));
  const outline = outlineOf(await whenFree(() => fetchPicture({ collection, key: series.key, plane: 'axial', index, ...BLACK_WINDOW, mask: mask.key }, { signal }), signal));
  const heightMm = axes.slice.sign * (firstMm + (index / (size.slice - 1)) * (lastMm - firstMm));
  const ranges = surfaceAt(mesh.positions, heightMm, spacing.slice);
  const across = (axis) => {
    const { patient, sign } = axes[axis];
    return outline[axis] + (sign * (centreMm[patient] - middle(ranges[patient]))) / spacing[axis];
  };
  const centre = { slice: sliceAt(centreMm[HEAD]), row: across('row'), column: across('column') };
  if (!Object.values(centre).every(Number.isFinite)) throw new Error('The outline of this organ could not be placed in its series.');
  return { mesh, volume, centre, centreMm, sizeMm: [0, 1, 2].map((axis) => (max[axis] - min[axis]) * MM) };
}
