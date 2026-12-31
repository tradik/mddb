/** The outlines the server stored with a measured spine, aorta, trunk, abdominal wall, bowel or vessels. They are no organs, so a series keeps them apart. */
import { bowelClass } from './bowel';
import { isSpare } from './outlines';

const METHODS = { spineAnalysis: 'spine', aortaAnalysis: 'aorta', bodyAnalysis: 'body', wallAnalysis: 'wall', bowelAnalysis: 'bowel', vesselsAnalysis: 'vessels' };
export const systemOfMask = ({ method }) => METHODS[method];

/** A series whose `masks` are those of organs and foci in use, with the outlines stored beside them in `spareMasks` and those of the systems in `systemMasks`. */
export function withSystemMasks(series) {
  const own = series.masks.filter((mask) => !systemOfMask(mask));
  return { ...series, masks: own.filter((mask) => !isSpare(mask)), spareMasks: own.filter((mask) => isSpare(mask) && !mask.stale), systemMasks: series.masks.filter((mask) => systemOfMask(mask) && !mask.stale) };
}

export const masksOfSystem = ({ systemMasks }, id) => systemMasks.filter((mask) => systemOfMask(mask) === id);

const SEGMENT = /-bowel-segment-(\d+)$/;
const PARTS = [[/-bowel-gas$/, { label: 'Gas', color: '#80d8ff', isInside: true }], [/-gas-outside-bowel$/, { label: 'Gas that may lie outside bowel', color: '#ff5252' }], [/-bowel-outpouchings$/, { label: 'Outpouchings', color: '#ea80fc' }]];
/**
 * How the outline of a part of the bowel is drawn, with the `segments` that were
 * measured: `{ label, color, box }`. `isInside` is the gas, which the lumen of the parts holds as well.
 */
export function bowelLook({ key }, segments = []) {
  const [, id] = SEGMENT.exec(key) ?? [];
  if (!id) return PARTS.find(([name]) => name.test(key))[1];
  const segment = segments.find((item) => item.id === Number(id));
  const { name: label, color } = bowelClass(segment?.class);
  return { label, color, box: segment?.box };
}

/** One surface made of several, so that a whole spine takes the place of one body in the 3D view. */
export function mergedMesh(meshes) {
  const starts = [0];
  for (const { positions } of meshes) starts.push(starts.at(-1) + positions.length / 3);
  const joined = (Kind, name, change = (value) => value) => {
    const out = new Kind(meshes.reduce((sum, mesh) => sum + mesh[name].length, 0));
    let at = 0;
    meshes.forEach((mesh, i) => mesh[name].forEach((value) => {
      out[at] = change(value, i);
      at += 1;
    }));
    return out;
  };
  const bound = (end, pick) => [0, 1, 2].map((axis) => pick(...meshes.map(({ bounds }) => bounds[end][axis])));
  return {
    positions: joined(Float32Array, 'positions'), normals: joined(Float32Array, 'normals'), indices: joined(Uint32Array, 'indices', (value, i) => value + starts[i]),
    bounds: { min: bound('min', Math.min), max: bound('max', Math.max) },
  };
}
