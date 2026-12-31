import { useCallback, useEffect } from 'react';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';

/** What clinicians entered about a patient, for the station: `events`, and `add(fields)` for another one. */
export function useEntries({ collection, subjectId, isOn }) {
  const { data, error, run } = useLatest();
  const load = useCallback(() => run(async (signal) => (await mddbClient.getDicomEvents({ collection, subjectId }, { signal })).events), [run, collection, subjectId]);
  useEffect(() => {
    if (isOn) void load();
  }, [isOn, load]);
  return {
    isOn, events: data ?? [], error, load,
    add: async (fields) => {
      await mddbClient.addDicomEvent({ collection, subjectId, fields });
      await load();
    },
  };
}
