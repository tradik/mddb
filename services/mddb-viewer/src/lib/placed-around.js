/**
 * Dates that cannot be registered on the organ on screen, placed around one
 * point: by the vertebrae beside it if it lies there, by another organ that both dates have, else by the middle of an
 * organ, else by the position in the scan. They are moved and not turned, and
 * their grey levels are read from their slices.
 */
import mddbClient from '@panel/lib/mddb-client';
import { matchedVoxel } from '@panel/lib/series-sync';
import { guidesOf, hasOutline, sameLabel } from './guides';
import { fetchVolume, isPlaceable } from './organ-box';
import { fillCube } from './region';
import { movedMesh } from './region-scene';
import { forwards, isAbsent } from './registered-region';
import { isDoubtful } from './registration';
import { mmOf, voxelOf } from './series-place';
import { placeBySpine } from './spine-guide';
import { whenFree } from './when-free';

/** Only the way between both dates is wanted, so the smallest region will do. */
const SMALLEST = { size: 16, spacing: 5 };
const NEAR_MM = 15;
const distance = (a, b) => Math.hypot(...a.map((mm, axis) => mm - b[axis]));

/**
 * A place carried over by the way `to` of an organ with the box `from`. Its
 * turn holds in and at the organ; further away only its move is used, because
 * an organ turns more than the body around it.
 */
function carried(to, from, mm) {
  const isNear = mm.every((value, axis) => Math.abs(value - from.centreMm[axis]) <= from.sizeMm[axis] / 2 + NEAR_MM);
  if (isNear) return to(mm);
  return to(from.centreMm).map((value, axis) => value + mm[axis] - from.centreMm[axis]);
}

/** The organs both dates have, `label` first and the others by their distance from the point: `{ label, mask, from, mm }`. */
async function commonGuides({ label, reference, centre, boxOf }, date) {
  const own = guidesOf(date.series, label);
  const pairs = guidesOf(reference.series, label).map((mask) => ({ by: mask, mask: own.find(sameLabel(mask.label)) })).filter(({ mask }) => mask);
  const found = await Promise.all(pairs.map(async ({ by, mask }) => {
    const from = await boxOf(reference.series, by).catch(() => null);
    return from && { label: mask.label, by, mask, from, mm: mmOf(from, centre) };
  }));
  const rank = (guide) => (sameLabel(label)(guide) ? -1 : distance(guide.mm, guide.from.centreMm));
  return found.filter(Boolean).sort((a, b) => rank(a) - rank(b));
}

/** Where the point lies on a date: `{ centre, mm, volume, placement }`, by the first organ that fits. */
async function placeByOrgan({ collection, boxOf }, date, guides, signal) {
  for (const { label, by, mask, from, mm } of guides) {
    try {
      const { transform, registration } = await whenFree(() => mddbClient.getDicomRegion({ collection, key: date.series.key, mask: mask.key, reference: by.key, ...SMALLEST }, { signal }), signal);
      if (isDoubtful(registration)) continue;
      const box = await boxOf(date.series, mask);
      const there = carried(forwards(transform), from, mm);
      return { centre: voxelOf(box, there), mm: there, volume: box.volume, placement: { by: 'organ', guide: label, registration } };
    } catch (error) {
      signal.throwIfAborted();
      if (isAbsent(error)) break;
    }
  }
  const [nearest] = guides;
  const box = nearest && await boxOf(date.series, nearest.mask).catch(() => null);
  if (!box) return null;
  const there = nearest.mm.map((value, axis) => value - nearest.from.centreMm[axis] + box.centreMm[axis]);
  return { centre: voxelOf(box, there), mm: there, volume: box.volume, placement: { by: 'middle', guide: nearest.label } };
}

/** By the vertebrae above and below a place whose millimetres `spineMm` are known; null where the server cannot tell which they are. */
async function placeByVertebrae({ collection, reference, spineMm }, { series }, signal) {
  if (!spineMm) return null;
  const volume = await fetchVolume(collection, series, signal);
  const found = isPlaceable(volume) && await placeBySpine({ collection, from: reference.series, to: series, mm: spineMm, volume }, signal).catch(() => signal.throwIfAborted());
  return found ? { centre: found.centre, mm: found.mm, volume, placement: { by: 'spine', matchedBy: found.matchedBy } } : null;
}

async function placeByScan({ collection, reference, centre }, { series }, signal) {
  const [from, volume] = await Promise.all([reference.series, series].map((item) => fetchVolume(collection, item, signal)));
  const nearest = Object.fromEntries(Object.entries(centre).map(([axis, at]) => [axis, Math.round(at)]));
  return { centre: matchedVoxel('relative', nearest, from, volume), volume, placement: { by: 'scan' } };
}

/** The date the point was chosen on. */
async function placeItself({ collection, label, centre, spineMm, boxOf }, { series }, signal) {
  const [guide] = guidesOf(series, label);
  const box = guide && await boxOf(series, guide).catch(() => null);
  return { centre, mm: spineMm ?? (box && mmOf(box, centre)), volume: box?.volume ?? await fetchVolume(collection, series, signal), placement: { by: 'itself' } };
}

/**
 * Places `dates` in `grid` around the voxel `centre` of the date `reference`.
 * `why(date)` says why a date is not registered. An item is `{ key, mesh,
 * toCommon, locate, placement, read }` or `{ key, error }`; the first two are
 * missing where only the position in the scan is known, and `outlineError` says
 * that the outline of the date could not be read.
 */
export function placeAround(request, dates, signal) {
  const { collection, reference, grid, boxOf, why } = request;
  return Promise.all(dates.map(async (date) => {
    const { key, series, mask } = date;
    try {
      let outlineError;
      const outline = hasOutline(date) && await boxOf(series, mask).catch((error) => { outlineError = error; });
      const placed = date === reference
        ? await placeItself(request, date, signal)
        : await placeByVertebrae(request, date, signal) ?? await placeByOrgan(request, date, await commonGuides(request, date), signal) ?? await placeByScan(request, date, signal);
      const { centre, mm, volume, placement } = placed;
      if (!isPlaceable(volume)) throw new Error('This series was scanned at an angle or does not say where its slices lie, so it cannot be placed.');
      const move = mm?.map((value) => -value);
      const box = { centre, volume };
      return {
        key, ...(outlineError && { outlineError }), placement: { ...placement, why: outlineError ? 'unread' : why(date) },
        mesh: outline && move ? movedMesh(outline.mesh, move) : undefined,
        toCommon: move && ((point) => point.map((value, axis) => value + move[axis])),
        locate: (point) => ({ voxel: voxelOf({ ...box, centreMm: [0, 0, 0] }, point) }),
        read: (cube, stored, options) => fillCube(cube, { collection, series, grid, box, stored }, options),
      };
    } catch (error) {
      return { key, error };
    }
  }));
}
