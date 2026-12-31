import { useCallback, useEffect, useState } from 'react';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';
import { newestOutlines } from './patient-history';
import { whenFree } from './when-free';

/**
 * The history of a patient, `{ history, events, results }` in `data`, where the
 * events have their earlier versions and the results of other examinations are
 * grouped by type. `can` says what the server offers. `save(fields, event)` stores a new event or
 * changes one and `remove(event)` deletes it; both load the history again.
 * `analyse()` looks for findings in the newest outline of every organ, so that
 * the history has them; `at` is the organ it is at.
 */
export function useHistory({ collection, subjectId, can: { events: hasEvents, card: hasCard } }) {
  const { data, error, busy, run } = useLatest();
  const [at, setAt] = useState(null);
  const analysis = useLatest();
  const load = useCallback(() => run(async (signal) => {
    const [history, { events }, { results }] = await Promise.all([
      mddbClient.getDicomHistory({ collection, subjectId }, { signal }), mddbClient.getDicomEvents({ collection, subjectId, history: true }, { signal }),
      hasCard ? mddbClient.getDicomCard({ collection, subjectId }, { signal }) : { results: [] },
    ]);
    return { history, events, results };
  }), [run, collection, subjectId, hasCard]);
  useEffect(() => {
    if (hasEvents) void load();
  }, [hasEvents, load]);

  const save = async (fields, event) => {
    try {
      if (event) await mddbClient.updateDicomEvent({ collection, key: event.key, revision: event.revision, fields });
      else await mddbClient.addDicomEvent({ collection, subjectId, fields });
    } finally {
      await load(); // after a refusal too: somebody else may have changed the event
    }
  };
  const remove = async ({ key }) => {
    await mddbClient.deleteDicomEvent({ collection, key });
    await load();
  };
  const analyse = () => analysis.run(async (signal) => {
    let failure = null;
    for (const { organ, key, mask } of newestOutlines(data.history)) {
      setAt(organ);
      try {
        await whenFree(() => mddbClient.reviewDicom({ collection, key, mask }, { signal }), signal);
      } catch (error) {
        signal.throwIfAborted();
        failure = error;
      }
    }
    setAt(null);
    await load();
    if (failure) throw failure;
  });
  return { data, error, busy, load, save, remove, analyse, at, analysisError: analysis.error };
}
