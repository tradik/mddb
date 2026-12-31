import { useCallback, useEffect } from 'react';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';
import { whenFree } from './when-free';

/**
 * The report of the server about a study, asked for once `isReady`:
 * `{ data, error, busy, retry }`, and again when `version` changes. The server makes one report at a time and
 * says so when it is busy; then it is asked again.
 */
export function useReport({ collection, study, referenceCollection, references, isReady, version }) {
  const { data, error, busy, run } = useLatest();
  const load = useCallback(() => run((signal) => whenFree(() => mddbClient.getDicomReport({ collection, study, referenceCollection, references }, { signal }), signal)), [run, collection, study, referenceCollection, references]);
  useEffect(() => {
    if (isReady) void load();
  }, [isReady, load, version]);
  return { data, error, busy, retry: load };
}
