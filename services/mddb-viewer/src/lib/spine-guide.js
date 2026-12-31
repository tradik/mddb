/**
 * Carrying a place from one date to another by the vertebrae near it. Every
 * vertebra moved by its own way between the scans, and a place moves with the
 * ones above and below it. It is moved and not turned.
 */
import mddbClient from '@panel/lib/mddb-client';
import { fetchVolume } from './organ-box';
import { voxelOf } from './series-place';
import { whenFree } from './when-free';

/** Beyond this distance from the middle of the nearest vertebral body the spine says too little about a place. */
const REACH_MM = 150;
/** About as far as a vertebral body reaches from its middle. */
const BODY_MM = 20;
const HEAD = 2;
const between = (a, b) => Math.hypot(...a.map((mm, axis) => mm - b[axis]));

/** The place in millimetres of a voxel, from one the server gave both of. */
export function mmBeside({ voxel, mm }, volume, place) {
  if (!volume.axes) return null;
  const out = [...mm];
  for (const axis of ['slice', 'row', 'column']) out[volume.axes[axis].patient] += volume.axes[axis].sign * (place[axis] - voxel[axis]) * volume.spacing[axis];
  return out;
}

/** The vertebra nearest to a place, `{ label, distanceMm }` from its surface, or null when the spine is far away. */
export function nearestLevel({ vertebrae }, mm) {
  const [nearest] = vertebrae.map(({ label, centre }) => ({ label, away: between(centre.mm, mm) })).sort((a, b) => a.away - b.away);
  return nearest.away <= REACH_MM ? { label: nearest.label, distanceMm: Math.max(0, nearest.away - BODY_MM) } : null;
}

/** `mm` on the other date; `pairs` are `{ from, to }`, places of the same vertebrae. */
export function carriedAlong(pairs, mm) {
  const sorted = pairs.toSorted((a, b) => b.from.mm[HEAD] - a.from.mm[HEAD]);
  const wayOf = ({ from, to }) => to.mm.map((value, axis) => value - from.mm[axis]);
  const below = sorted.findIndex(({ from }) => from.mm[HEAD] <= mm[HEAD]);
  const [upper, lower] = [sorted[Math.max(0, below - 1)], sorted.at(below)];
  if (below <= 0) return mm.map((value, axis) => value + wayOf(lower)[axis]);
  const share = (upper.from.mm[HEAD] - mm[HEAD]) / (upper.from.mm[HEAD] - lower.from.mm[HEAD]);
  return mm.map((value, axis) => value + wayOf(upper)[axis] * (1 - share) + wayOf(lower)[axis] * share);
}

/**
 * The place `voxel` of a series beside its spine: `{ label, distanceMm, mm }`,
 * or null where the spine is not measured (`spine`) or too far away.
 */
export async function vertebraAt({ collection, series, spine, voxel }, signal) {
  if (!spine) return null;
  const mm = mmBeside(spine.vertebrae[0].centre, await fetchVolume(collection, series, signal), voxel);
  const nearest = mm && nearestLevel(spine, mm);
  return nearest && { ...nearest, mm };
}

/** Where a place of `from` lies on `to`: `{ centre, mm, matchedBy }`, a voxel, its millimetres and how the server found which vertebrae are the same. Null where it did not. */
export async function placeBySpine({ collection, from, to, mm, volume }, signal) {
  const isLater = to.studyDate >= from.studyDate;
  const [before, after] = isLater ? [from, to] : [to, from];
  const { comparison } = await whenFree(() => mddbClient.compareDicomSpine({ collection, beforeKey: before.key, afterKey: after.key }, { signal }), signal);
  const pairs = comparison.levels.filter(({ kind }) => kind === 'vertebra').map(({ centreBefore, centreAfter }) => (isLater ? { from: centreBefore, to: centreAfter } : { from: centreAfter, to: centreBefore }));
  if (pairs.length === 0) return null;
  const there = carriedAlong(pairs, mm);
  return { mm: there, matchedBy: comparison.matchedBy, centre: voxelOf({ centre: pairs[0].to.voxel, centreMm: pairs[0].to.mm, volume }, there) };
}
