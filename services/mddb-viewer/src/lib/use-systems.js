import { useState } from 'react';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';
import { withReduced } from './reduced';
import { reviewsOf } from './system-reviews';
import { SYSTEMS, systemOf } from './systems';
import { whenFree } from './when-free';

const SPINE = 'spine';
const idOf = (id, seriesKey) => `${id} ${seriesKey}`;

/** The answer of the server as one object: the measured system with what is said beside it. */
const flat = (id, { [id]: measured, spineUsed, organsUsed, stated, references, disclaimer }) => ({ ...withReduced(measured), spineUsed, organsUsed, stated, references, disclaimer });
/** Published values stand beside the measurements of these. */
const COMPARED = new Set(['spine', 'aorta', 'body']);

/**
 * The spine, the aorta and the build of the trunk, for as long as the station
 * is open. `measure(id, seriesList)` asks for one of them on each series, one
 * after the other, `measureAll(seriesList)` for all that are not known yet and
 * `store(id, series)` also keeps the outlines, which `onStored(series)` then
 * reads. The spine of a series comes first, because the server uses it for the
 * other two, and those it did not go into are asked for again after it.
 *
 * `dataOf(id, series)` is what was measured, `errorOf(id, series)` why it could not
 * be, and `at` what is being measured. `shown` is the system on screen, and
 * `hasMarks` shows the lines and `hasTissue` the colours on the images. `select(area)` goes to one of its places, through `onSelect`.
 */
export function useSystems({ collection, available, references, onStored, onSelect }) {
  const [answers, setAnswers] = useState({});
  const [at, setAt] = useState(null);
  const [shown, setShown] = useState(null);
  const [selected, setSelected] = useState(null);
  const [hasMarks, setHasMarks] = useState(true);
  const [hasTissue, setHasTissue] = useState(true);
  const [solid, setSolid] = useState([]);
  const { run, cancel } = useLatest();
  const systems = SYSTEMS.filter(({ id }) => available.includes(id));
  const hasSpine = available.includes(SPINE);
  const answerOf = (id, series) => answers[idOf(id, series.key)];

  const work = (jobs, withReferences = references) => run(async (signal) => {
    const known = { ...answers };
    const queue = [...jobs];
    let place = 0;
    while (queue.length > 0) {
      place += 1;
      const { id, series, storeMasks } = queue.shift();
      const { label, method } = systemOf(id);
      setAt({ id, seriesKey: series.key, label, date: series.studyDate, place, total: place + queue.length });
      const name = idOf(id, series.key);
      let answer;
      try {
        answer = { id, series, isWithoutReferences: COMPARED.has(id) && withReferences === false, data: flat(id, await whenFree(() => mddbClient[method]({ collection, key: series.key, storeMasks, ...(COMPARED.has(id) && { references: withReferences }) }, { signal }), signal)) };
        if (storeMasks) {
          await onStored(series);
          setSolid((all) => [...new Set([...all, id])]);
        }
      } catch (error) {
        answer = { ...(storeMasks && known[name]), error };
      }
      if (signal.aborted) return;
      known[name] = answer;
      setAnswers((all) => ({ ...all, [name]: answer }));
      if (id === SPINE && answer.data) {
        const again = systems.filter((system) => known[idOf(system.id, series.key)]?.data?.spineUsed === false);
        queue.push(...again.map((system) => ({ id: system.id, series })));
      }
    }
    setAt(null);
  });
  /** The spine of a series, unless it was asked for already. */
  const spineFirst = (series) => (hasSpine && !answerOf(SPINE, series) ? [{ id: SPINE, series }] : []);
  return {
    systems, at, shown, setShown, selected, hasMarks, setMarks: setHasMarks, hasTissue, setTissue: setHasTissue, solid,
    toggleSolid: (id) => setSolid((all) => (all.includes(id) ? all.filter((item) => item !== id) : [...all, id])),
    dataOf: (id, series) => answerOf(id, series)?.data,
    errorOf: (id, series) => answerOf(id, series)?.error,
    reviewsOf: (id, series) => {
      const data = answerOf(id, series)?.data;
      return data && id !== 'body' ? reviewsOf(id, series, data) : [];
    },
    measure: (id, list) => {
      setShown(id);
      void work(list.flatMap((series) => [...(id === SPINE ? [] : spineFirst(series)), { id, series }]));
    },
    /** The same without showing it. */
    measureOne: (id, series) => void work([...(id === SPINE ? [] : spineFirst(series)), { id, series }]),
    measureAll: (list) => {
      const jobs = list.flatMap((series) => systems.filter(({ id }) => !answerOf(id, series)?.data).map(({ id }) => ({ id, series })));
      if (jobs.length > 0) void work(jobs);
    },
    /** Asks again for what was asked without published values. */
    addReferences: () => {
      const jobs = Object.values(answers).filter(({ isWithoutReferences }) => isWithoutReferences).map(({ id, series }) => ({ id, series }));
      if (jobs.length > 0) void work(jobs, true);
    },
    store: (id, series) => void work([{ id, series, storeMasks: true }]),
    select: (area) => {
      setSelected(area);
      onSelect(area);
    },
    stop: () => {
      cancel();
      setAt(null);
    },
  };
}
