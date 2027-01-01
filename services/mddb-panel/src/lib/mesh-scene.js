/**
 * The geometry of the 3D view, without any GL: several surfaces merged into
 * one vertex list, and the order in which translucent triangles are drawn.
 *
 * Surfaces of two dates usually lie inside each other, so drawing whole
 * surfaces from back to front blends them wrongly. All translucent triangles
 * are therefore sorted together, which one shared vertex list makes possible.
 */
import { dot } from './mesh-math';

/** Depth steps of the triangle sort. */
const DEPTH_STEPS = 16384;

/** Vertex normals as the area-weighted mean of the adjacent faces. */
export function computeNormals(positions, indices) {
  const normals = new Float32Array(positions.length);
  for (let i = 0; i < indices.length; i += 3) {
    const [a, b, c] = [3 * indices[i], 3 * indices[i + 1], 3 * indices[i + 2]];
    const u = [0, 1, 2].map((axis) => positions[b + axis] - positions[a + axis]);
    const v = [0, 1, 2].map((axis) => positions[c + axis] - positions[a + axis]);
    const face = [u[1] * v[2] - u[2] * v[1], u[2] * v[0] - u[0] * v[2], u[0] * v[1] - u[1] * v[0]];
    for (const vertex of [a, b, c]) {
      for (let axis = 0; axis < 3; axis++) normals[vertex + axis] += face[axis];
    }
  }
  for (let i = 0; i < normals.length; i += 3) {
    const length = Math.hypot(normals[i], normals[i + 1], normals[i + 2]) || 1;
    for (let axis = 0; axis < 3; axis++) normals[i + axis] /= length;
  }
  return normals;
}

/**
 * Merges surfaces into one set of arrays.
 *
 * @param {{ positions: Float32Array, normals?: Float32Array, indices: Uint32Array | Uint16Array }[]} meshes
 * @returns {{ positions: Float32Array, normals: Float32Array, slots: Uint8Array, indices: Uint32Array,
 *   parts: { slot: number, vertexStart: number, vertexEnd: number, indexStart: number, indexEnd: number }[] }}
 *   `slots` gives every vertex the number of its surface; `parts` says where each surface lies.
 */
export function mergeMeshes(meshes) {
  const total = (field) => meshes.reduce((sum, mesh) => sum + mesh[field].length, 0);
  const positions = new Float32Array(total('positions'));
  const normals = new Float32Array(positions.length);
  const slots = new Uint8Array(positions.length / 3);
  const indices = new Uint32Array(total('indices'));
  const parts = [];
  let vertexStart = 0;
  let indexStart = 0;
  meshes.forEach((mesh, slot) => {
    const vertexEnd = vertexStart + mesh.positions.length / 3;
    const indexEnd = indexStart + mesh.indices.length;
    positions.set(mesh.positions, 3 * vertexStart);
    normals.set(mesh.normals ?? computeNormals(mesh.positions, mesh.indices), 3 * vertexStart);
    slots.fill(slot, vertexStart, vertexEnd);
    for (let i = 0; i < mesh.indices.length; i++) indices[indexStart + i] = mesh.indices[i] + vertexStart;
    parts.push({ slot, vertexStart, vertexEnd, indexStart, indexEnd });
    vertexStart = vertexEnd;
    indexStart = indexEnd;
  });
  return { positions, normals, slots, indices, parts };
}

/**
 * Prepares the triangle sort of a merged scene. The returned function gives
 * the vertex indices of `parts`, farthest triangle first, for a camera
 * looking along `forward`; `offsets` holds the shift of every slot. It is a
 * counting sort over the depth of the triangle centres, so it stays linear
 * and fast enough to run while the pointer moves. The result is reused by
 * the next call.
 */
export function createTriangleSorter({ positions, indices }) {
  const vertexDepths = new Float32Array(positions.length / 3);
  const triangleDepths = new Float32Array(indices.length / 3);
  const steps = new Uint16Array(indices.length / 3);
  const sorted = new Uint32Array(indices.length);
  const next = new Uint32Array(DEPTH_STEPS + 1);

  // Plain loops and comparisons: these run for every triangle of every frame of a drag.

  /** Fills in the depths of one part's vertices and triangles. */
  const measurePart = ({ slot, vertexStart, vertexEnd, indexStart, indexEnd }, offsets, forward) => {
    const [fx, fy, fz] = forward;
    const shift = dot(offsets[slot], forward);
    for (let v = vertexStart, p = 3 * vertexStart; v < vertexEnd; v++, p += 3) {
      vertexDepths[v] = fx * positions[p] + fy * positions[p + 1] + fz * positions[p + 2] + shift;
    }
    for (let t = indexStart / 3, i = indexStart; i < indexEnd; t++, i += 3) {
      triangleDepths[t] = vertexDepths[indices[i]] + vertexDepths[indices[i + 1]] + vertexDepths[indices[i + 2]];
    }
  };

  /** The depths of the nearest and the farthest triangle. */
  const depthRange = (parts) => {
    let nearest = Infinity;
    let farthest = -Infinity;
    for (const { indexStart, indexEnd } of parts) {
      for (let t = indexStart / 3; t < indexEnd / 3; t++) {
        const depth = triangleDepths[t];
        if (depth < nearest) nearest = depth;
        if (depth > farthest) farthest = depth;
      }
    }
    return { nearest, farthest };
  };

  /** Gives every triangle its depth step, and `next` the place where each step begins. */
  const countSteps = (parts, { nearest, farthest }) => {
    const scale = farthest > nearest ? (DEPTH_STEPS - 1) / (farthest - nearest) : 0;
    next.fill(0);
    for (const { indexStart, indexEnd } of parts) {
      for (let t = indexStart / 3; t < indexEnd / 3; t++) {
        steps[t] = (farthest - triangleDepths[t]) * scale;
        next[steps[t] + 1]++;
      }
    }
    for (let step = 1; step <= DEPTH_STEPS; step++) next[step] += next[step - 1];
  };

  /** Writes the triangles in the order of their steps and returns how many indices that are. */
  const placeTriangles = (parts) => {
    let count = 0;
    for (const { indexStart, indexEnd } of parts) {
      for (let t = indexStart / 3, i = indexStart; i < indexEnd; t++, i += 3) {
        const at = 3 * next[steps[t]]++;
        sorted[at] = indices[i];
        sorted[at + 1] = indices[i + 1];
        sorted[at + 2] = indices[i + 2];
      }
      count += indexEnd - indexStart;
    }
    return count;
  };

  return function sortTriangles(parts, offsets, forward) {
    for (const part of parts) measurePart(part, offsets, forward);
    countSteps(parts, depthRange(parts));
    return sorted.subarray(0, placeTriangles(parts));
  };
}
