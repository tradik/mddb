import { useMemo } from 'react';
import { isFocus } from './dense-foci';
import { fociMesh } from './foci-mesh';

/** The dense foci among `areas` as one surface, which stays the same object while they do, or null without any. */
export function useFociMesh(areas) {
  const text = JSON.stringify(areas.filter(isFocus).map(({ centreMm: point, volumeMm3 }) => ({ point, volumeMm3 })));
  return useMemo(() => {
    const foci = JSON.parse(text);
    return foci.length > 0 ? fociMesh(foci) : null;
  }, [text]);
}
