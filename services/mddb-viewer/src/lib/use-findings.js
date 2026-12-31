import { useCallback } from 'react';
import mddbClient from '@panel/lib/mddb-client';

/**
 * Stores a note with a series, in place of one with the same key, and shows it
 * at once. `findings` is the list of the page (useSeriesMasks).
 */
export function useSaveFinding(collection, findings) {
  return useCallback(async (seriesKey, document) => {
    await mddbClient.addDocument({ collection, ...document });
    const { key, meta, contentMd: text } = document;
    const [sliceIndex] = meta.sliceIndex ?? [];
    findings.add(seriesKey, [{ key, text, source: meta.source[0], reviewStatus: meta.reviewStatus[0], ...(sliceIndex !== undefined && { sliceIndex: Number(sliceIndex) }) }]);
  }, [collection, findings]);
}
