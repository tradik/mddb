/** Dense foci as bodies of the 3D view: balls, each as large as its focus. */

const RINGS = 10;
const SEGMENTS = 16;
/** A ball of radius 1: its normals, which are its vertices too, and its triangles. */
const BALL = (() => {
  const normals = [];
  const indices = [];
  for (let ring = 0; ring <= RINGS; ring += 1) {
    const polar = (ring / RINGS) * Math.PI;
    for (let segment = 0; segment <= SEGMENTS; segment += 1) {
      const around = (segment / SEGMENTS) * 2 * Math.PI;
      normals.push(Math.sin(polar) * Math.cos(around), Math.sin(polar) * Math.sin(around), Math.cos(polar));
      if (ring === RINGS || segment === SEGMENTS) continue;
      const at = ring * (SEGMENTS + 1) + segment;
      const below = at + SEGMENTS + 1;
      indices.push(at, below, at + 1, at + 1, below, below + 1);
    }
  }
  return { normals, indices };
})();

/**
 * One surface with a ball for each focus, as large as the focus by its volume,
 * in metres. `foci` is `[{ point, volumeMm3 }]` with points in millimetres.
 */
export function fociMesh(foci) {
  const balls = foci.map(({ point, volumeMm3 }) => {
    const radius = Math.cbrt((volumeMm3 * 3) / (4 * Math.PI)) / 1000;
    return { radius, centre: point.map((mm) => mm / 1000) };
  });
  const count = BALL.normals.length / 3;
  return {
    positions: Float32Array.from(balls.flatMap(({ radius, centre }) => BALL.normals.map((value, at) => centre[at % 3] + value * radius))),
    normals: Float32Array.from(balls.flatMap(() => BALL.normals)),
    indices: Uint32Array.from(balls.flatMap((_, ball) => BALL.indices.map((vertex) => vertex + ball * count))),
    bounds: {
      min: [0, 1, 2].map((axis) => Math.min(...balls.map(({ centre, radius }) => centre[axis] - radius))),
      max: [0, 1, 2].map((axis) => Math.max(...balls.map(({ centre, radius }) => centre[axis] + radius))),
    },
  };
}
