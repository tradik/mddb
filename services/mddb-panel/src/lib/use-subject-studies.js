import { useCallback, useState } from 'react';
import mddbClient from './mddb-client';
import { useLatest } from './use-latest';

/**
 * The studies of one subject: `{ timeline, busy, error, loads, load }`.
 * `load({ collection, subjectId, bodyPart, modality, mayWrite })` asks for
 * them, and for the write access unless `mayWrite` says it already; the
 * timeline then also says with `readOnly` that the account may not change the
 * collection. `loads` counts the requests, to start afresh with each one.
 */
export function useSubjectStudies() {
  const { data: timeline, busy, error, run } = useLatest();
  const [loads, setLoads] = useState(0);
  const load = useCallback((query) => {
    setLoads((n) => n + 1);
    void run(async (signal) => {
      const [studies, mayWrite] = await Promise.all([
        mddbClient.getDicomTimeline(query, { signal }), query.mayWrite ?? mddbClient.mayWriteCollection(query.collection, { signal }),
      ]);
      return { ...studies, readOnly: !mayWrite };
    });
  }, [run]);
  return { timeline, busy, error, loads, load };
}
