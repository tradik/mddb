/**
 * Which dates the 3D view shows. A selection is a list of MAX_SURFACES slots,
 * each holding a model's id or null; a slot has a fixed colour, so a date
 * keeps its colour while others are switched on and off.
 */
import { MAX_SURFACES } from './mesh-gpu';

/** Colour tokens of the slots (src/index.css). None of them is the red or green of a good or bad result. */
export const SLOT_COLORS = ['accent', 'warning', 'note', 'fg-subtle'];

/**
 * Gives every model an `id`: its date, and a number when a date occurs
 * again. The id outlives a new `url`, so the choice of dates stays when the
 * value range changes.
 */
export function withIds(models) {
  const seen = new Map();
  return models.map((model) => {
    const count = (seen.get(model.date) ?? 0) + 1;
    seen.set(model.date, count);
    return { ...model, id: `${model.date}#${count}` };
  });
}

/** A selection of one model. */
const only = (id) => Array.from({ length: MAX_SURFACES }, (_, slot) => (slot === 0 ? id : null));

/**
 * The selection as it can be shown now: without models that are gone, one
 * date unless `overlay`, and the latest date when nothing else is left.
 * `chosen` is null until the user picks something; an overlay the user has
 * emptied stays empty.
 */
export function shownSlots(chosen, models, overlay) {
  if (models.length === 0) return only(null);
  const latest = models.reduce((a, b) => (b.date > a.date ? b : a)).id;
  if (!chosen) return only(latest);
  const known = chosen.map((id) => (models.some((model) => model.id === id) ? id : null));
  const first = known.find(Boolean);
  if (overlay) return first || chosen.every((id) => id === null) ? known : only(latest);
  return first ? known.map((id) => (id === first ? id : null)) : only(latest);
}

/** The selection with only `id`. */
export const selectOne = (id) => only(id);

/** The selection with `id` switched off or, in the first free slot, on. */
export function toggle(slots, id) {
  const at = slots.includes(id) ? slots.indexOf(id) : slots.indexOf(null);
  return slots.map((value, slot) => {
    if (slot !== at) return value;
    return value === id ? null : id;
  });
}
