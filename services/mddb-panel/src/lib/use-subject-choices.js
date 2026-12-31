import { useEffect } from 'react';
import mddbClient from './mddb-client';
import { studyChoices } from './dicom-format';
import { STUDY_FILTER } from './use-imaging-collections';
import { useLatest } from './use-latest';

/** How many study documents the suggestions are read from, newest first. */
const STUDY_LIMIT = 500;

const noChoices = { subjects: [], bodyParts: [], modalities: [], total: 0 };

/** One sentence about the search for suggestions, or undefined. */
function choicesNote(data, busy) {
  if (busy) return 'Reading the studies of this collection…';
  if (!data) return undefined;
  if (data.total === 0) return 'This collection has no imaging studies.';
  return data.total > STUDY_LIMIT
    ? `The suggestions come from the newest ${STUDY_LIMIT} of ${data.total} studies. Any other subject ID can be typed.`
    : undefined;
}

/**
 * What the study documents of a collection offer to choose from:
 * `{ choices: { subjects, bodyParts, modalities }, note, error }`.
 */
export function useSubjectChoices(collection) {
  const { data, busy, error, run } = useLatest();
  useEffect(() => {
    if (!collection) return;
    void run(async () => {
      const { documents, totalCount } = await mddbClient.search({
        collection, filterMeta: STUDY_FILTER, sort: 'meta.studyDate', asc: false, limit: STUDY_LIMIT,
      });
      return { ...studyChoices(documents), total: Math.max(totalCount, documents.length) };
    });
  }, [collection, run]);
  return { choices: data ?? noChoices, note: choicesNote(data, busy), error };
}
