import { pixelOf } from '@panel/lib/plane-geometry';

/** From shares of the sides of a picture to the pixels of its pane; `box` is where the picture lies there. */
export const shareIn = (box) => ({ x, y }) => ({ x: box.left + x * box.width, y: box.top + y * box.height });

/** From a voxel, with or without fractions, to the pixels of its pane. */
export function voxelIn(box, geometry) {
  const share = shareIn(box);
  return (voxel) => {
    const { x, y } = pixelOf(voxel, geometry);
    return share({ x: x / geometry.width, y: y / geometry.height });
  };
}
