import { useCallback, useEffect, useState } from 'react';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';
import { inputsOf, settingsOf } from './hypotheses';
import { whenFree } from './when-free';

/** What names a focus again as it was found. */
const namesOf = ({ mask, centre, denseMinHu, denseMinVoxels }) => ({ mask, centre, denseMinHu, denseMinVoxels });
const signOf = (inputs) => JSON.stringify(settingsOf(inputs));

/**
 * The explanations for the `focus` of a patient, or the stored calculation
 * `storedKey`. `answer` is the calculation on screen, `inputs` what is typed by
 * factor and `isChanged` whether it was typed after the answer.
 * `calculate({ store })` asks the server and `open(item)` shows a stored one.
 */
export function useHypotheses({ collection, subjectId, focus, storedKey }) {
  const { error, busy, run } = useLatest();
  const { data: stored, error: storedError, run: list } = useLatest();
  const [answer, setAnswer] = useState(null);
  const [inputs, setInputs] = useState({});
  const [sign, setSign] = useState(signOf({}));

  const show = useCallback((next, typed) => {
    setAnswer(next);
    setInputs(typed);
    setSign(signOf(typed));
  }, []);
  const load = useCallback(() => list(async (signal) => (await mddbClient.getStoredDicomHypotheses({ collection, subjectId }, { signal })).hypotheses.toReversed()), [list, collection, subjectId]);
  const ask = useCallback((of, typed, store) => run(async (signal) => {
    const request = { collection, subjectId, focus: of, settings: settingsOf(typed), store };
    const next = await whenFree(() => mddbClient.weighDicomHypotheses(request, { signal }), signal);
    show(next, typed);
    if (store) await load();
  }), [run, load, show, collection, subjectId]);
  useEffect(() => void load(), [load]);
  useEffect(() => {
    if (focus) void ask(focus, {}, undefined);
    // Once: `focus` is what the page was opened for.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ask]);

  const open = (item) => show(item, inputsOf(item.settings));
  const asked = storedKey && !answer && stored?.find(({ key }) => key === storedKey);
  if (asked) open(asked);
  return {
    answer, inputs, stored: stored ?? [], isLoaded: stored !== null, error, storedError, busy, open,
    isChanged: signOf(inputs) !== sign,
    change: (id, name, text) => setInputs((all) => ({ ...all, [id]: { ...all[id], [name]: text } })),
    calculate: ({ store } = {}) => {
      const about = focus ?? (answer && namesOf(answer.focus));
      return about ? ask(about, inputs, store) : undefined;
    },
  };
}
