/**
 * The same place of every date in one frame. The server registers the dates
 * that have the organ; the others, and those that do not fit, are placed
 * around the same point as well as can be (placed-around).
 */
import { placed } from '@panel/lib/plane-geometry';
import { hasOutline } from './guides';
import { fetchVolume } from './organ-box';
import { placeAround } from './placed-around';
import { gridFor } from './region';
import { placeRegistered } from './registered-region';
import { isDoubtful } from './registration';
import { voxelOf } from './series-place';
import { WHOLE } from './time-dates';

/** What is shown around a place no organ holds, and the most that is shown of a whole scan, in millimetres. */
const PLACE_MM = [90, 90, 90];
const BODY_MM = [360, 260, 400];

/** Why a date is not registered on the organ. */
function reasonOf(date) {
  if (!date.mask) return 'missing';
  return hasOutline(date) ? undefined : 'outline';
}

/** Registered dates, and the others around the middle of the organ. Null when the server does not register. */
async function placeByOutline(request, withOutline, signal) {
  const { collection, dates, boxOf } = request;
  const answer = await placeRegistered({ collection, dates: withOutline }, signal);
  if (!answer) return null;
  const { grid, reference: key, middleMm, items } = answer;
  if (!grid) return null; // no outline could be read
  const good = items.filter(({ error, placement }) => !error && !isDoubtful(placement.registration));
  const rest = dates.filter((date) => !good.some((item) => item.key === date.key));
  if (rest.length === 0) return answer;
  const reference = dates.find((date) => date.key === key);
  const isCut = [reference, ...rest].some(({ mask }) => mask?.incomplete);
  const errorOf = ({ key: at }) => items.find((item) => item.key === at)?.error;
  const why = (date) => reasonOf(date) ?? (errorOf(date) && 'unread') ?? (isCut ? 'cut' : 'fit');
  try {
    const centre = voxelOf(await boxOf(reference.series, reference.mask), middleMm);
    const others = await placeAround({ ...request, grid, reference, centre, why }, rest, signal);
    return { ...answer, items: [...good, ...others.map((item) => ({ outlineError: errorOf(item), ...item }))] };
  } catch (error) {
    return { ...answer, items: [...good, ...rest.map((date) => ({ key: date.key, error }))] };
  }
}

/** Where the images start without a registered organ: `{ reference, centre, grid }`. */
async function startOf({ collection, dates, anchor, boxOf }, withOutline, signal) {
  if (anchor) return { reference: dates.find(({ key }) => key === anchor.seriesKey), centre: anchor.voxel, spineMm: anchor.mm, grid: gridFor([{ sizeMm: PLACE_MM }]) };
  const boxes = (await Promise.all(withOutline.map(async (date) => ({ date, box: await boxOf(date.series, date.mask).catch(() => null) })))).filter(({ box }) => box);
  if (boxes.length > 0) return { reference: boxes[0].date, centre: boxes[0].box.centre, grid: gridFor(boxes.map(({ box }) => box)) };
  const reference = dates.at(-1);
  const { size, spacing, axes } = await fetchVolume(collection, reference.series, signal);
  const lengths = Object.keys(size).map((axis) => [axes?.[axis].patient, size[axis] * spacing[axis]]);
  const sizeMm = BODY_MM.map((most, axis) => Math.min(most, lengths.find(([patient]) => patient === axis)?.[1] ?? most));
  return { reference, centre: placed({}, size), grid: gridFor([{ sizeMm }]) };
}

/**
 * Places all `dates` (time-dates) of the organ `label`, or around the place
 * `anchor`, `{ seriesKey, voxel, mm }`, where `mm` is there for one the spine carries over: `{ grid, reference, items }`, see
 * placeRegistered and placeAround.
 */
export async function placeDates(request, signal) {
  const { dates, anchor, label } = request;
  const withOutline = dates.filter(hasOutline).toReversed();
  const registered = !anchor && withOutline.length > 0 && await placeByOutline(request, withOutline, signal);
  if (registered) return registered;
  try {
    const start = await startOf(request, withOutline, signal);
    const items = await placeAround({ ...request, ...start, why: anchor || label === WHOLE ? () => undefined : reasonOf }, dates, signal);
    return { grid: start.grid, reference: start.reference.key, items };
  } catch (error) {
    return { items: dates.map(({ key }) => ({ key, error })) };
  }
}
