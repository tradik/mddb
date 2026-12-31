import { useEffect } from 'react';
import mddbClient from './mddb-client';
import { useLatest } from './use-latest';

/** How long the crosshair must rest before the value under it is asked for. */
export const VALUE_DELAY_MS = 250;

const one = (index) => ({ start: index, end: index + 1 });

/**
 * The stored value at a voxel as `{ value, unit, busy, error }`. `value` is
 * null for a voxel outside the scanned area and undefined while the answer
 * for this voxel is not there.
 */
export function useVoxelValue(collection, key, voxel) {
  const { data, busy, error, run, cancel } = useLatest();
  const { slice, row, column } = voxel;
  const place = `${key} ${slice} ${row} ${column}`;

  useEffect(() => {
    const timer = setTimeout(() => run(async (signal) => {
      const { statistics, unit } = await mddbClient.measureDicom({
        collection, key, slices: one(slice), box: { rows: one(row), columns: one(column) },
      }, { signal });
      return { place, value: statistics?.mean ?? null, unit };
    }), VALUE_DELAY_MS);
    return () => {
      clearTimeout(timer);
      cancel();
    };
  }, [collection, key, slice, row, column, place, run, cancel]);

  const isCurrent = data?.place === place;
  return { value: isCurrent ? data.value : undefined, unit: data?.unit, busy, error };
}
