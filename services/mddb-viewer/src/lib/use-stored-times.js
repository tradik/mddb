import { useCallback, useEffect } from 'react';
import { DICOM_LANG } from '@panel/lib/client/dicom-masks';
import { writtenAt } from '@panel/lib/dicom-description';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';

/**
 * When documents were stored, by the clock of the server: `timeOf(key)`, empty
 * until it is known and where it cannot be read. The server does not keep who
 * stored them.
 */
export function useStoredTimes(collection, keys) {
  const { data, run } = useLatest();
  const list = keys.join('\n');
  useEffect(() => {
    if (!list) return;
    void run(async () => Object.fromEntries(await Promise.all(list.split('\n').map(async (key) => {
      const stored = await mddbClient.getDocument({ collection, key, lang: DICOM_LANG }).catch(() => null);
      return [key, stored?.updatedAt ? writtenAt(stored.updatedAt) : ''];
    }))));
  }, [run, collection, list]);
  return useCallback((key) => data?.[key] ?? '', [data]);
}
