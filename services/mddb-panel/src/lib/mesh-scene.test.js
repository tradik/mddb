// Merged geometry and the order of translucent triangles.
import { describe, test, expect } from 'vitest';
import { computeNormals, createTriangleSorter, mergeMeshes } from './mesh-scene';

/** One triangle in the plane y = `y`, facing the front (-y). */
const triangleAt = (y) => ({
  positions: new Float32Array([0, y, 0, 1, y, 0, 0, y, 1]),
  indices: new Uint32Array([0, 1, 2]),
});
/** Two such triangles. */
const pairAt = (a, b) => ({
  positions: new Float32Array([...triangleAt(a).positions, ...triangleAt(b).positions]),
  indices: new Uint16Array([0, 1, 2, 3, 4, 5]),
});
const still = [[0, 0, 0], [0, 0, 0]];

describe('computeNormals', () => {
  test('gives unit vectors on the outer side', () => {
    const { positions, indices } = triangleAt(0);
    const normals = computeNormals(positions, indices);
    for (let i = 0; i < 9; i += 3) expect([...normals.subarray(i, i + 3)].map((v) => v + 0)).toEqual([0, -1, 0]);
  });

  test('a triangle without an area has no direction and no NaN', () => {
    expect([...computeNormals(new Float32Array(9), new Uint32Array([0, 1, 2]))]).toEqual(Array(9).fill(0));
  });
});

describe('mergeMeshes', () => {
  test('joins surfaces, numbers their vertices and moves their indices', () => {
    const normals = new Float32Array(9).fill(0.5);
    const scene = mergeMeshes([{ ...triangleAt(0), normals }, pairAt(1, 2)]);
    expect([...scene.slots]).toEqual([0, 0, 0, 1, 1, 1, 1, 1, 1]);
    expect([...scene.indices]).toEqual([0, 1, 2, 3, 4, 5, 6, 7, 8]);
    expect(scene.normals[0]).toBe(0.5);
    expect(scene.normals[10]).toBe(-1); // worked out
    expect(scene.parts).toEqual([
      { slot: 0, vertexStart: 0, vertexEnd: 3, indexStart: 0, indexEnd: 3 },
      { slot: 1, vertexStart: 3, vertexEnd: 9, indexStart: 3, indexEnd: 9 },
    ]);
  });

  test('of nothing is empty', () => {
    expect(mergeMeshes([])).toMatchObject({ parts: [], indices: new Uint32Array(0) });
  });
});

describe('createTriangleSorter', () => {
  // The second surface lies between the triangles of the first one.
  const scene = mergeMeshes([pairAt(0, 2), triangleAt(1)]);
  const sort = createTriangleSorter(scene);
  /** The triangles in drawing order, by their first vertex. */
  const order = (...args) => [...sort(...args)].filter((_, i) => i % 3 === 0);

  test('puts the farthest first, across surfaces', () => {
    expect(order(scene.parts, still, [0, 1, 0])).toEqual([3, 6, 0]);
    expect(order(scene.parts, still, [0, -1, 0])).toEqual([0, 6, 3]);
  });

  test('keeps the vertices of a triangle together', () => {
    expect([...sort(scene.parts, still, [0, 1, 0])]).toEqual([3, 4, 5, 6, 7, 8, 0, 1, 2]);
  });

  test('counts the shift of a surface', () => {
    expect(order(scene.parts, [[0, 0, 0], [0, 5, 0]], [0, 1, 0])).toEqual([6, 3, 0]);
  });

  test('leaves out surfaces that are not asked for', () => {
    expect(order([scene.parts[1]], still, [0, 1, 0])).toEqual([6]);
  });

  test('triangles at one depth all stay', () => {
    expect(order(scene.parts, still, [0, 0, 0])).toEqual([0, 3, 6]);
  });
});
