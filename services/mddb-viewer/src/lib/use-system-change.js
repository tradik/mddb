import { useCallback, useEffect } from 'react';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';
import { systemOf } from './systems';
import { whenFree } from './when-free';

/**
 * What the server says changed in a system from one series to a later one:
 * `{ data, error, busy, retry }`. With `hasSpine` the spines are measured first,
 * because the server matches heights by them; one that cannot be measured is
 * left to the comparison.
 */
export function useSystemChange({ collection, id, beforeKey, afterKey, hasSpine }) {
  const { data, error, busy, run } = useLatest();
  const load = useCallback(() => run(async (signal) => {
    if (hasSpine && id !== 'spine') {
      for (const key of [beforeKey, afterKey]) {
        await whenFree(() => mddbClient.getDicomSpine({ collection, key }, { signal }), signal).catch(() => signal.throwIfAborted());
      }
    }
    return { of: `${id} ${beforeKey} ${afterKey}`, ...await whenFree(() => mddbClient[systemOf(id).compare]({ collection, beforeKey, afterKey }, { signal }), signal) };
  }), [run, collection, id, beforeKey, afterKey, hasSpine]);
  useEffect(() => void load(), [load]);
  return { data: data?.of === `${id} ${beforeKey} ${afterKey}` ? data : null, error, busy, retry: () => void load() };
}
