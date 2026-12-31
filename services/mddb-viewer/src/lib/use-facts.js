import { useCallback, useEffect, useState } from 'react';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';
import { neededGroups } from './facts';

/**
 * The facts about a patient: `facts` with the `kinds` there can be, and what is
 * `needed`. `save(facts)` enters some and `remove(fact)` deletes one; `version`
 * changes with them. `isAsking` holds while a report would gain from a missing
 * fact, until somebody goes on without (`skip`).
 */
export function useFacts({ collection, subjectId, isOn }) {
  const { data, error, busy, run } = useLatest();
  const [isSkipped, setSkipped] = useState(false);
  const load = useCallback(() => run(async (signal) => {
    const [{ facts, kinds }, { needed }] = await Promise.all([mddbClient.getDicomFacts({ collection, subjectId }, { signal }), mddbClient.getNeededDicomFacts({ collection, subjectId }, { signal })]);
    return { facts, kinds, needed };
  }), [run, collection, subjectId]);
  useEffect(() => {
    if (isOn) void load();
  }, [isOn, load]);
  const { facts = [], kinds = [], needed = [] } = data ?? {};
  return {
    isOn, facts, kinds, needed, error, load, version: JSON.stringify(facts), isLoading: isOn && busy && !data,
    isAsking: !isSkipped && neededGroups(needed).values.length > 0, skip: () => setSkipped(true),
    save: async (entered) => {
      await mddbClient.setDicomFacts({ collection, subjectId, facts: entered });
      await load();
    },
    remove: async ({ key }) => {
      await mddbClient.deleteDicomFact({ collection, key });
      await load();
    },
  };
}
