/** The words of the 3D view: what is on screen, for people who do not see the canvas. */

const count = (n) => n.toLocaleString('en-US');

/** "values 300 to 3071", or "" when the file does not say. */
export function valueRange(meta) {
  const { intervalMin, intervalMax } = meta;
  if (!Number.isFinite(intervalMin) || !Number.isFinite(intervalMax)) return '';
  return `values ${intervalMin} to ${intervalMax}`;
}

/** "1,234 triangles". */
export const triangles = (mesh) => `${count(mesh.indices.length / 3)} triangles`;

/** "x -20 to 35 mm, y …, z …": where the surface lies in its scanner's coordinates. */
export function boundsText({ min, max }) {
  const mm = (metres) => Math.round(metres * 1000);
  return ['x', 'y', 'z'].map((axis, i) => `${axis} ${mm(min[i])} to ${mm(max[i])} mm`).join(', ');
}

/** The state of one shown date in words. `result` is undefined while it loads. */
export function describeResult(result) {
  if (!result) return 'loading';
  if (result.error) return 'could not be loaded';
  const range = valueRange(result.mesh.meta);
  if (result.mesh.empty) return range ? `no voxels in this range (${range})` : 'no voxels in this range';
  return [range, triangles(result.mesh)].filter(Boolean).join(', ');
}

/** The text alternative of the canvas. */
export function describeScene(shown) {
  if (shown.length === 0) return '3D view, no date shown.';
  const parts = shown.map(({ model, result }) => `${model.date}: ${describeResult(result)}`);
  return `3D surface view. ${parts.join('; ')}.`;
}
