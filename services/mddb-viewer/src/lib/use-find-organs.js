import { useState } from 'react';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';
import { whenFree } from './when-free';

/**
 * Lets the server look for everything it can find in a series, in one request.
 * `find(series)` looks for all, and `find(series, { organs, replace })` for some.
 * `onStored([key])` then reads the outlines. `of(series)` is what the server
 * said last about each structure of a series, with `notLocated` and `caveats`,
 * or undefined; it is gone when the page is left. `at` is the key of the
 * series it works on.
 */
export function useFindOrgans({ collection, onStored }) {
  const [answers, setAnswers] = useState({});
  const [at, setAt] = useState(null);
  const { error, run, cancel } = useLatest();

  const find = ({ key }, { organs, replace } = {}) => {
    setAt(key);
    void run(async (signal) => {
      try {
        const { organs: found, notLocated, caveats } = await whenFree(() => mddbClient.findDicomOrgans({ collection, key, organs, replace }, { signal }), signal);
        const isNew = ({ organ }) => found.some((item) => item.organ === organ);
        setAnswers((all) => ({ ...all, [key]: { organs: [...(all[key]?.organs ?? []).filter((item) => !isNew(item)), ...found], notLocated, caveats } }));
      } finally {
        // What was found before the time ran out or somebody stopped it is stored.
        await onStored([key]);
        if (!signal.aborted) setAt(null);
      }
    });
  };
  return {
    at, error, find, of: ({ key }) => answers[key],
    cancel: () => {
      cancel();
      setAt(null);
    },
  };
}
