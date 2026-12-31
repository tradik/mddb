import { useCallback, useEffect, useRef, useState } from 'react';
import { placeDates } from './placed-dates';
import { emptyCube } from './region';
import { levelsOfValues } from './registered-region';

/** The cut is drawn again after this many new slices. */
const REDRAW = 6;
const NOTHING = { name: null, items: [], regions: {} };

/**
 * Reads the part around an organ, or around a place (`anchor`), of every date
 * and lays them into one frame (placed-dates). `request` is `{ collection,
 * label, dates, anchor, boxOf }`.
 *
 * `{ grid, reference, regions, retry }`: `regions` holds, by the key of the
 * series, `{ mesh, toCommon, locate, placement, cube, stored, done, total,
 * error }`: the surface in the common millimetres, the way there from those of
 * the series and back, how the date was placed, and the grey levels, which are
 * those of the window `stored`. Another window makes the levels again and
 * keeps the rest.
 */
export function useRegions(request, stored) {
  const { collection, label, dates, anchor } = request;
  const name = dates.length === 0 ? null : JSON.stringify([label, anchor, dates.map(({ key, mask }) => [key, mask?.key, mask?.voxelCount])]);
  const [state, setState] = useState(NOTHING);
  const [attempt, setAttempt] = useState(0);
  const latest = useRef(request);
  useEffect(() => {
    latest.current = request;
  });

  useEffect(() => {
    if (name === null) return undefined;
    const controller = new AbortController();
    const { signal } = controller;
    const place = async () => {
      const { grid, reference, items } = await placeDates(latest.current, signal);
      if (signal.aborted) return;
      setState({ name, grid, reference, items, regions: Object.fromEntries(items.map(({ key, read: _read, ...region }) => [key, region])) });
    };
    void place();
    return () => {
      controller.abort();
      setState(NOTHING);
    };
  }, [collection, name, attempt]);

  const { items, grid } = state;
  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    const change = (key, patch) => {
      if (!signal.aborted) setState((s) => ({ ...s, regions: { ...s.regions, [key]: { ...s.regions[key], ...patch } } }));
    };
    const fill = async () => {
      const cubes = items.filter(({ error }) => !error).map(({ key, values, read }) => ({ key, read, cube: values ? levelsOfValues(values, stored) : emptyCube(grid) }));
      for (const { key, cube, read } of cubes) change(key, { cube, stored, done: 0, total: read ? undefined : 0, error: undefined });
      // All dates at once, each from its middle on, so that every pane has its first image soon.
      await Promise.all(cubes.filter((item) => item.read).map(async ({ key, cube, read }) => {
        try {
          await read(cube, stored, { signal, onProgress: (done, total) => (done === 1 || done % REDRAW === 0 || done === total) && change(key, { done, total }) });
        } catch (error) {
          change(key, { error });
        }
      }));
    };
    void fill();
    return () => controller.abort();
  }, [items, grid, stored]);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);
  // The first picture after a change of the organ must not show the one before.
  return { ...(state.name === name ? state : NOTHING), retry };
}
