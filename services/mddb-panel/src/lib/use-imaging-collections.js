import { useEffect } from 'react';
import mddbClient from './mddb-client';
import { useLatest } from './use-latest';

/** The metadata that marks a study document of the `dicom` module. */
export const STUDY_FILTER = { kind: ['dicomStudy'] };

/** With more collections than this, all are offered instead of asking each for studies. */
const MAX_CHECKED = 100;

const NO_ACCESS = {};

/** Whether a collection holds a study; one that cannot be asked stays on offer. */
async function hasStudies(collection) {
  try {
    const { documents } = await mddbClient.search({ collection, filterMeta: STUDY_FILTER, limit: 1 });
    return documents.length > 0;
  } catch {
    return true;
  }
}

async function findCollections() {
  const listed = await mddbClient.listImagingCollections();
  if (listed) return { names: listed.map(({ name }) => name), access: Object.fromEntries(listed.map(({ name, canWrite }) => [name, canWrite])) };
  const names = await mddbClient.listReadableCollections();
  if (names === null || names.length > MAX_CHECKED) return { names };
  const found = await Promise.all(names.map(hasStudies));
  return { names: names.filter((_, i) => found[i]) };
}

/**
 * The collections with imaging studies that the account may read:
 * `{ names, access, busy, error }`. `names` is null while they are looked up
 * and when the server does not list them; the name then has to be typed.
 * `access` says by name whether the account may write, where the server does.
 */
export function useImagingCollections() {
  const { data, error, run } = useLatest();
  useEffect(() => void run(findCollections), [run]);
  return { names: data?.names ?? null, access: data?.access ?? NO_ACCESS, busy: !data && !error, error };
}
