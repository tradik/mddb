import { useCallback, useState } from 'react';
import { organColor } from './organs';

/**
 * How masks are drawn, by label, so an organ looks the same on every date and
 * in the 3D view: `lookOf(label)` is `{ isShown, opacity, color }` and
 * `change(label, patch)` changes it.
 */
export function useMaskLooks(labels) {
  const [looks, setLooks] = useState({});
  const change = useCallback((label, patch) => setLooks((all) => ({ ...all, [label]: { ...all[label], ...patch } })), []);
  const lookOf = (label) => ({ isShown: true, opacity: 100, color: organColor(label, labels), ...looks[label] });
  return { lookOf, change };
}
