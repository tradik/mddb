import { useEffect, useState } from 'react';
import { useImagingCollections } from '@panel/lib/use-imaging-collections';
import { useLatest } from '@panel/lib/use-latest';
import { CONFIG_PATH } from '../../viewer-config';

async function readConfig(signal) {
  const answer = await fetch(CONFIG_PATH, { signal });
  if (!answer.ok) throw new Error(`The settings of the viewer could not be read (${answer.status}).`);
  return answer.json();
}

/**
 * The collection with studies of other patients that organs are compared with:
 * `{ name, choose, choices, isRefused, isReady }`. It is empty unless the operator
 * named one (VIEWER_REFERENCE_COLLECTION) or the person picks one. The open
 * collection is only on offer when the operator named it. `isRefused` says
 * that the account may not read the named one, and `isReady` that all of this
 * is known.
 */
export function useReference(collection) {
  const { data, error, run } = useLatest();
  const { names, busy } = useImagingCollections();
  const [chosen, setChosen] = useState(null);
  useEffect(() => void run(readConfig), [run]);
  const named = data?.referenceCollection ?? '';
  const isRefused = named !== '' && names !== null && !names.includes(named);
  const usual = isRefused ? '' : named;
  const others = (names ?? []).filter((name) => name !== collection);
  return { name: chosen ?? usual, choose: setChosen, choices: [...new Set([usual, ...others])].filter(Boolean), isRefused, isReady: Boolean(data ?? error) && !busy };
}
