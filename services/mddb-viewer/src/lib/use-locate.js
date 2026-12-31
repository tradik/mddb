import { useState } from 'react';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';
import { organOf } from './organs';
import { whenFree } from './when-free';

const IDLE = { at: null, refusals: [] };
const idOf = ({ key }, label) => `${key} ${label}`;

/** Whether a refusal says that an organ is not there, which happens after an operation. */
const isAbsence = (label, { body }) => Boolean(organOf(label).mayBeMissing) && body?.reason === 'notFound';

/**
 * Lets the server find organs in a series, one after the other: it works on
 * few at a time. `find(series, labels)` stores each as a mask and calls
 * `onFound(series, mask, isOnly)`. `at` is `{ label, place, total, key }`
 * while it runs; `refusals` holds `{ label, series, error }` for each organ it
 * could not find, until `dismiss()`. An organ that a person can do without is
 * no refusal: `isMissing(series, label)` says that it was looked for.
 */
export function useLocate({ collection, onFound }) {
  const [state, setState] = useState(IDLE);
  const [missing, setMissing] = useState([]);
  const { run, cancel } = useLatest();

  const find = (series, labels) => run(async (signal) => {
    const refusals = [];
    for (const [i, label] of labels.entries()) {
      setState({ at: { label, place: i + 1, total: labels.length, key: series.key }, refusals });
      try {
        const mask = await whenFree(() => mddbClient.segmentDicom({ collection, key: series.key, organ: organOf(label).name }, { signal }), signal);
        if (signal.aborted) return;
        onFound(series, mask, labels.length === 1);
      } catch (error) {
        if (signal.aborted) return;
        if (isAbsence(label, error)) setMissing((all) => [...all, idOf(series, label)]);
        else refusals.push({ label, series, error });
      }
    }
    setState({ at: null, refusals });
  });

  return {
    ...state, find,
    isMissing: (series, label) => missing.includes(idOf(series, label)),
    cancel: () => {
      cancel();
      setState(IDLE);
    },
    dismiss: () => setState(IDLE),
  };
}
