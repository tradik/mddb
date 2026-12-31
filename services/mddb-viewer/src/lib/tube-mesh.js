/** The followed vessels as bodies of the 3D view: tubes along their middle lines, in metres. */
import { mergedMesh } from './system-masks';
import { VESSEL_LOOKS, lookOf } from './vessels';

const SIDES = 14;
const MM = 1000;
/** A stretch without contrast agent is drawn as short pieces with gaps as long. */
const DASH_MM = 2.5;

const minus = (a, b) => a.map((value, at) => value - b[at]);
const dot = (a, b) => a.reduce((sum, value, at) => sum + value * b[at], 0);
const cross = ([a, b, c], [x, y, z]) => [b * z - c * y, c * x - a * z, a * y - b * x];
const unit = (a) => a.map((value) => value / Math.hypot(...a));
const between = (a, b, share) => a.map((value, at) => value + share * (b[at] - value));

/** Two directions across the way, turned as little as possible from those of the ring before, so that the tube does not twist. */
function acrossOf(way, last) {
  const helper = last ?? (Math.abs(way[2]) < 0.9 ? [0, 0, 1] : [1, 0, 0]);
  const first = unit(minus(helper, way.map((value) => value * dot(helper, way))));
  return [first, cross(way, first)];
}

/** An open tube through `line`, a list of `{ mm, radiusMm }` in different places. */
export function tubeMesh(line) {
  const positions = [];
  const normals = [];
  const indices = [];
  let last;
  line.forEach(({ mm, radiusMm }, at) => {
    const way = unit(minus((line[at + 1] ?? line[at]).mm, (line[at - 1] ?? line[at]).mm));
    const [first, second] = acrossOf(way, last);
    last = first;
    for (let side = 0; side < SIDES; side += 1) {
      const angle = (side / SIDES) * 2 * Math.PI;
      const normal = first.map((value, axis) => value * Math.cos(angle) + second[axis] * Math.sin(angle));
      normals.push(...normal);
      positions.push(...normal.map((value, axis) => (mm[axis] + value * radiusMm) / MM));
      if (at === line.length - 1) continue;
      const [here, next] = [at * SIDES + side, at * SIDES + ((side + 1) % SIDES)];
      indices.push(here, next, here + SIDES, next, next + SIDES, here + SIDES);
    }
  });
  const bound = (pick) => [0, 1, 2].map((axis) => pick(...line.map(({ mm, radiusMm }) => pick(mm[axis] - radiusMm, mm[axis] + radiusMm) / MM)));
  return { positions: Float32Array.from(positions), normals: Float32Array.from(normals), indices: Uint32Array.from(indices), bounds: { min: bound(Math.min), max: bound(Math.max) } };
}

/** The way from the vessel before to the start of a segment, in pieces with gaps. */
function dashes(from, to) {
  const long = Math.hypot(...minus(to.mm, from.mm));
  const at = (mm) => ({ mm: between(from.mm, to.mm, Math.min(1, mm / long)), radiusMm: Math.min(from.radiusMm, to.radiusMm) });
  return Array.from({ length: Math.ceil(long / DASH_MM / 2) }, (_, i) => [at(2 * i * DASH_MM), at((2 * i + 1) * DASH_MM)]);
}

const pointOf = ({ centre, radiusMm }) => ({ mm: centre.mm, radiusMm });
/** Two stations in one place have no direction. */
const apart = (line) => line.filter(({ mm }, at) => at === 0 || Math.hypot(...minus(mm, line[at - 1].mm)) > 0.01);

function linesOf({ stations, parent, gapMm }, segments) {
  const line = apart(stations.map(pointOf));
  const before = gapMm > 0 && segments.find(({ id }) => id === parent);
  if (!before || line.length === 0) return [line];
  const nearest = before.stations.map(pointOf).reduce((best, point) => (Math.hypot(...minus(point.mm, line[0].mm)) < Math.hypot(...minus(best.mm, line[0].mm)) ? point : best));
  return [line, ...dashes(nearest, line[0])];
}

/** The iliac arteries as far as the measured aorta shows them, for a scan whose branches cannot be followed. */
const iliacLines = ({ bifurcation } = {}) => (bifurcation ? [bifurcation.leftIliac, bifurcation.rightIliac].filter(Boolean).map(({ centre, equivalentMm }) => [bifurcation, { centre, equivalentMm }].map((part) => ({ mm: part.centre.mm, radiusMm: equivalentMm / 2 }))) : []);

/** One surface for each colour: `{ name, color, mesh }`. `aorta` is the measured aorta, if there is one. */
export function vesselTubes({ treeAvailable, systems }, aorta) {
  const lines = systems.flatMap(({ system, segments }) => segments.flatMap((segment) => linesOf(segment, segments).map((line) => ({ look: lookOf(system, segment.name), line }))));
  if (!treeAvailable) lines.push(...iliacLines(aorta).map((line) => ({ look: VESSEL_LOOKS.arterial, line })));
  const groups = Map.groupBy(lines.filter(({ line }) => line.length > 1), ({ look }) => look);
  return [...groups].map(([{ name, color }, items]) => ({ name, color, mesh: mergedMesh(items.map(({ line }) => tubeMesh(line))) }));
}
