/**
 * The three planes of a series and the way between a drawn picture and the
 * stored voxels. A voxel is `{ slice, row, column }`, counted from 0; a size
 * has the same names. Every plane runs across one of the three.
 */

/** `axis` is what a plane steps through; `color` marks it in the other planes. */
export const PLANES = {
  axial: { label: 'Axial', axis: 'slice', color: '#fbbf24' },
  coronal: { label: 'Coronal', axis: 'row', color: '#22d3ee' },
  sagittal: { label: 'Sagittal', axis: 'column', color: '#f472b6' },
};

const AXES = ['slice', 'row', 'column'];

const clamp = (value, count) => Math.max(0, Math.min(value, count - 1));

/** The colour of the plane that a line across `axis` stands for. */
export function colorOfAxis(axis) {
  return Object.values(PLANES).find((plane) => plane.axis === axis).color;
}

/** `voxel` moved to `index` along `axis`, kept inside `size`. */
export function movedTo(voxel, axis, index, size) {
  return { ...voxel, [axis]: clamp(index, size[axis]) };
}

/** A voxel whose missing parts are the middle of the volume. */
export function placed(voxel, size) {
  return Object.fromEntries(AXES.map((axis) => [axis, clamp(voxel[axis] ?? Math.floor(size[axis] / 2), size[axis])]));
}

/** The axis a step of one pixel moves along. */
const axisOf = (step) => AXES.find((axis) => step[axis] !== 0);

/**
 * How a picture of `width` × `height` pixels lies in the volume, from the
 * facts sent with it: the axis, start and step in each direction and the size
 * in millimetres. An older server sends no mapping; its pictures are axial.
 */
export function pictureGeometry(info, { width, height }) {
  const { origin, stepX, stepY } = info;
  const side = (step, count, pixels, fallback) => {
    if (origin && step) {
      const axis = axisOf(step);
      return { axis, start: origin[axis], step: step[axis] };
    }
    const scale = count / pixels;
    return { axis: fallback, start: (scale - 1) / 2, step: scale };
  };
  return {
    width,
    height,
    across: side(stepX, info.columns, width, 'column'),
    down: side(stepY, info.rows, height, 'row'),
    widthMm: width * (info.pixelWidthMm ?? 1),
    heightMm: height * (info.pixelHeightMm ?? 1),
  };
}

/** `voxel` moved to the point of a picture at the shares `x` and `y` (0 to 1) of its sides. */
export function voxelAt({ x, y }, geometry, voxel, size) {
  const { across, down, width, height } = geometry;
  const at = (side, pixel) => Math.round(side.start + (pixel - 0.5) * side.step);
  const moved = movedTo(voxel, across.axis, at(across, x * width), size);
  return movedTo(moved, down.axis, at(down, y * height), size);
}

/** Where a voxel lies in a picture, in its pixels from the top left corner. */
export function pixelOf(voxel, { across, down }) {
  const at = (side) => (voxel[side.axis] - side.start) / side.step + 0.5;
  return { x: at(across), y: at(down) };
}
