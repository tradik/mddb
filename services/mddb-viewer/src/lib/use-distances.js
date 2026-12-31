import { useCallback, useState } from 'react';

/** Shorter drags are clicks, in millimetres. */
const MIN_MM = 0.5;

const clamp = (share) => Math.max(0, Math.min(1, share));

/** The length between two points of a displayed picture, which are shares of its sides. */
export function distanceMm({ a, b, widthMm, heightMm }) {
  return Math.hypot((b.x - a.x) * widthMm, (b.y - a.y) * heightMm);
}

/**
 * The distances measured on the images. They live in the page until the
 * studies are closed; the server has no place for them. A distance is
 * `{ id, seriesKey, studyDate, plane, index, a, b, widthMm, heightMm }`.
 * `begin(place, point)` starts one, `extend` moves its end, `finish` keeps it
 * and `mark` does either with the keyboard.
 */
export function useDistances() {
  const [{ list, draft }, setState] = useState({ list: [], draft: null, nextId: 1 });
  const at = ({ x, y }) => ({ x: clamp(x), y: clamp(y) });

  const begin = useCallback((place, point) => setState((s) => ({ ...s, draft: { ...place, a: at(point), b: at(point) } })), []);
  const extend = useCallback((point) => setState((s) => (s.draft ? { ...s, draft: { ...s.draft, b: at(point) } } : s)), []);
  const cancel = useCallback(() => setState((s) => ({ ...s, draft: null })), []);
  const keep = (s, draft) => (distanceMm(draft) < MIN_MM ? { ...s, draft: null }
    : { list: [...s.list, { ...draft, id: s.nextId }], draft: null, nextId: s.nextId + 1 });
  const finish = useCallback(() => setState((s) => (s.draft && !s.draft.isMarked ? keep(s, s.draft) : s)), []);
  const mark = useCallback((place, point) => setState((s) => {
    const isSamePlace = s.draft?.seriesKey === place.seriesKey && s.draft.plane === place.plane && s.draft.index === place.index;
    if (isSamePlace) return keep(s, { ...s.draft, b: at(point) });
    return { ...s, draft: { ...place, isMarked: true, a: at(point), b: at(point) } };
  }), []);
  const remove = useCallback((id) => setState((s) => ({ ...s, list: s.list.filter((item) => item.id !== id) })), []);

  return { list, draft, begin, extend, finish, cancel, mark, remove };
}
