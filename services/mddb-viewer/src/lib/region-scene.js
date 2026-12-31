/** A surface moved by millimetres along the axes of the patient; a surface is in metres. */
export function movedMesh(mesh, moveMm) {
  const by = moveMm.map((mm) => mm / 1000);
  const move = (point) => point.map((value, axis) => value + by[axis]);
  return { ...mesh, positions: mesh.positions.map((value, at) => value + by[at % 3]), bounds: { min: move(mesh.bounds.min), max: move(mesh.bounds.max) } };
}
