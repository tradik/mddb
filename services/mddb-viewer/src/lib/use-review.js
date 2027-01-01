import { useMemo, useState } from 'react';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';
import { liveMasks } from '@panel/lib/dicom-masks';
import { areasOf, rankedAreas } from './areas';
import { ALL_SETS, othersThan, scoreMapOf } from './novelty';
import { whenFree } from './when-free';

/** A mask made again keeps its key, but not its answer. */
const idOf = ({ key, voxelCount }) => `${key} ${voxelCount}`;

/**
 * The answer about one mask. With `novelty` it includes the comparison by
 * vectors; when that is refused the rest is asked for alone, and
 * `noveltyError` says why.
 */
async function askAbout(request, novelty, signal) {
  const ask = (more) => whenFree(() => mddbClient.reviewDicom({ ...request, ...more }, { signal }), signal);
  if (!novelty) return { answer: await ask() };
  let noveltyError;
  try {
    const answer = await ask({ novelty });
    return { answer, scoreMap: scoreMapOf(answer) };
  } catch (error) {
    signal.throwIfAborted();
    noveltyError = error;
  }
  return { answer: await ask(), noveltyError };
}

/**
 * The areas of the organs for review. `analyse(jobs)` asks for each
 * `{ series, mask }`, one after the other; `areas` holds what came back for
 * masks that still exist, the most different first. `selected` is the area
 * that was jumped to and `step(by)` goes on in the list, through `onSelect`.
 * `findSimilar(area)` fills `similar`, and `scoreSet` is the comparison whose
 * scores are drawn on the images, one of `sets`, or empty. `space` says whose
 * vectors are compared, empty for those of the server.
 */
export function useReview({ collection, seriesList, hasNovelty, space, referenceCollection, references, onSelect }) {
  // Other patients are compared with only when somebody chose the collection for it.
  const novelty = hasNovelty ? { ...(space && { space }), ...(referenceCollection && { referenceCollection }) } : null;
  const [answers, setAnswers] = useState({});
  const [at, setAt] = useState(null);
  const [selectedId, setSelectedId] = useState(null);
  const [hasMarks, setHasMarks] = useState(true);
  const [scoreSet, setScoreSet] = useState('');
  const { run, cancel } = useLatest();
  const { run: search, data: found, busy, error: searchError } = useLatest();
  const [similarId, setSimilarId] = useState(null);

  const results = useMemo(() => seriesList.flatMap((series) => liveMasks(series)
    .filter((mask) => answers[idOf(mask)]).map((mask) => ({ series, mask, ...answers[idOf(mask)] }))), [seriesList, answers]);
  const areas = useMemo(() => rankedAreas(results.filter(({ answer }) => answer).flatMap(({ series, answer }) => areasOf(series, answer))), [results]);

  const analyse = (jobs, withReferences = references) => run(async (signal) => {
    for (const [i, { series, mask }] of jobs.entries()) {
      setAt({ label: mask.label, date: series.studyDate, place: i + 1, total: jobs.length });
      let result;
      try {
        result = { ...await askAbout({ collection, key: series.key, mask: mask.key, references: withReferences }, novelty, signal), isWithoutReferences: withReferences === false };
      } catch (error) {
        result = { error };
      }
      if (signal.aborted) return;
      setAnswers((all) => ({ ...all, [idOf(mask)]: result }));
    }
    setAt(null);
  });
  const findSimilar = (area) => {
    setSimilarId(area.id);
    void search(async (signal) => {
      const { novelty: found } = await whenFree(() => mddbClient.reviewDicom({ collection, key: area.seriesKey, mask: area.organKey, novelty: { ...novelty, similarTo: area.centre } }, { signal }), signal);
      return { id: area.id, places: othersThan(area, area.organKey, found.similar ?? [], found.cubeMm) };
    });
  };
  const select = (area) => {
    setSelectedId(area.id);
    onSelect(area);
  };
  return {
    results, areas, at, analyse,
    /** Asks again for what was asked without published values. */
    addReferences: () => {
      const jobs = results.filter(({ isWithoutReferences }) => isWithoutReferences);
      if (jobs.length > 0) void analyse(jobs, true);
    },
    hasMarks, setMarks: setHasMarks, select, scoreSet, setScoreSet, findSimilar,
    similar: { id: similarId, busy, error: searchError, places: found?.id === similarId ? found.places : undefined },
    sets: [...new Set(results.flatMap(({ scoreMap }) => (scoreMap ? Object.keys(scoreMap.scores) : [])))].filter((name) => name !== ALL_SETS),
    selected: areas.find(({ id }) => id === selectedId),
    step: (by) => {
      if (areas.length === 0) return;
      const now = areas.findIndex(({ id }) => id === selectedId);
      select(areas.at(now === -1 ? Math.min(0, by) : (now + by) % areas.length));
    },
    cancel: () => {
      cancel();
      setAt(null);
    },
  };
}
