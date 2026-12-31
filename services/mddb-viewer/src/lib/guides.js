/** The organs that can say where a place lies: those with an outline that is not far too large. */
import { liveMasks } from '@panel/lib/dicom-masks';
import { isFocusMask } from './focus-masks';
import { isBackground } from './organ-groups';
import { isOversized } from './organs';
import { distanceMm, mmOf, voxelOf } from './series-place';

export const sameLabel = (label) => (mask) => mask.label.toLowerCase() === label.toLowerCase();

/** `label` lets a stored dense focus of that name count too. */
export const guidesOf = (series, label) => liveMasks(series).filter((mask) => !isOversized(mask) && (!isFocusMask(mask) || mask.label === label));

/** Whether a date (time-dates) has an outline of its organ that can be used. */
export const hasOutline = ({ mask }) => mask !== undefined && !isOversized(mask);

/**
 * The organ of a series that holds a place or lies nearest to it, those that
 * another date also has first: `{ label, mm, voxel, distanceMm }`, or null without
 * any. The place is `{ mm }` or `{ voxel }`.
 */
export async function organAt({ series, others, place, boxOf }) {
  const own = guidesOf(series).filter(({ label }) => !isBackground(label));
  const shared = own.filter(({ label }) => others.some((other) => guidesOf(other).some(sameLabel(label))));
  const found = await Promise.all((shared.length > 0 ? shared : own).map(async (mask) => {
    const box = await boxOf(series, mask).catch(() => null);
    if (!box) return null;
    const mm = place.mm ?? mmOf(box, place.voxel);
    return { label: mask.label, mm, voxel: place.voxel ?? voxelOf(box, mm), distanceMm: distanceMm(box.mesh, mm) };
  }));
  return found.filter(Boolean).sort((a, b) => a.distanceMm - b.distanceMm)[0] ?? null;
}
