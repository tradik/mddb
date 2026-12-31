/**
 * The way between the voxels of a series and the scanner's millimetres, by
 * the box of an organ (organ-box), and where a place lies to a surface.
 */
import { fetchOrganBox } from './organ-box';

const AXES = ['slice', 'row', 'column'];
const MM = 1000;

/** The voxel, with fractions, at a place in millimetres. */
export const voxelOf = ({ centre, centreMm, volume: { axes, spacing } }, mm) => Object.fromEntries(AXES.map((axis) => {
  const { patient, sign } = axes[axis];
  return [axis, centre[axis] + (sign * (mm[patient] - centreMm[patient])) / spacing[axis]];
}));

/** The place in millimetres of a voxel. */
export function mmOf({ centre, centreMm, volume: { axes, spacing } }, voxel) {
  const mm = [...centreMm];
  for (const axis of AXES) mm[axes[axis].patient] += axes[axis].sign * (voxel[axis] - centre[axis]) * spacing[axis];
  return mm;
}

/** Whether a line from the place to the left leaves the surface once more than it enters it. */
function isInside({ positions, indices }, [x, y, z]) {
  let isIn = false;
  for (let at = 0; at < indices.length; at += 3) {
    const [a, b, c] = [indices[at] * 3, indices[at + 1] * 3, indices[at + 2] * 3];
    const [ay, az, by, bz, cy, cz] = [positions[a + 1] - y, positions[a + 2] - z, positions[b + 1] - y, positions[b + 2] - z, positions[c + 1] - y, positions[c + 2] - z];
    const [u, v, w] = [by * cz - bz * cy, cy * az - cz * ay, ay * bz - az * by];
    if (!((u > 0 && v > 0 && w > 0) || (u < 0 && v < 0 && w < 0))) continue;
    if ((u * positions[a] + v * positions[b] + w * positions[c]) / (u + v + w) > x) isIn = !isIn;
  }
  return isIn;
}

/** How far a place in millimetres lies from a surface; 0 inside it. */
export function distanceMm(mesh, mm) {
  // A hair off the grid the vertices lie on, so that the line meets no edge.
  const [x, y, z] = mm.map((value, axis) => value / MM + axis * 1.3e-6);
  if (isInside(mesh, [x, y, z])) return 0;
  let least = Infinity;
  for (let at = 0; at < mesh.positions.length; at += 3) {
    least = Math.min(least, (mesh.positions[at] - x) ** 2 + (mesh.positions[at + 1] - y) ** 2 + (mesh.positions[at + 2] - z) ** 2);
  }
  return Math.sqrt(least) * MM;
}

/** `boxOf(series, mask)` as fetchOrganBox, which asks for each outline once. */
export function boxStore(collection) {
  const boxes = new Map();
  return (series, mask) => {
    const id = `${mask.key} ${mask.voxelCount}`;
    if (!boxes.has(id)) {
      const box = fetchOrganBox({ collection, series, mask }, new AbortController().signal);
      boxes.set(id, box);
      box.catch(() => boxes.delete(id));
    }
    return boxes.get(id);
  };
}
