import { useCallback, useMemo, useState } from 'react';
import { allSeries } from './dicom-format';

/** What is made and deleted on the page, by the name of its list in a series. */
const LISTS = ['masks', 'descriptions', 'findings'];

/**
 * The series of a loaded timeline, oldest first, each with its `masks` and
 * `descriptions` and `findings`, kept up to date while the page makes and deletes them.
 * `version` grows with every change of a mask: a mask made again can have the
 * key of the one before. `masks`, `descriptions` and `findings` are `{ add, remove }`.
 */
export function useSeriesMasks(studies) {
  const listed = useMemo(() => allSeries(studies), [studies]);
  const [{ lists, version }, setState] = useState(() => ({
    lists: Object.fromEntries(listed.map((series) => [series.key, Object.fromEntries(LISTS.map((name) => [name, series[name] ?? []]))])),
    version: 0,
  }));

  const actionsOf = useCallback((name) => {
    const change = (seriesKey, edit) => setState((s) => ({
      lists: { ...s.lists, [seriesKey]: { ...s.lists[seriesKey], [name]: edit(s.lists[seriesKey][name]) } },
      version: name === 'masks' ? s.version + 1 : s.version,
    }));
    return {
      add(seriesKey, added) {
        const keys = new Set(added.map(({ key }) => key));
        change(seriesKey, (all) => [...all.filter(({ key }) => !keys.has(key)), ...added]);
      },
      remove(seriesKey, key) {
        change(seriesKey, (all) => all.filter((item) => item.key !== key));
      },
    };
  }, []);
  const masks = useMemo(() => actionsOf('masks'), [actionsOf]);
  const descriptions = useMemo(() => actionsOf('descriptions'), [actionsOf]);
  const findings = useMemo(() => actionsOf('findings'), [actionsOf]);

  const series = useMemo(() => listed.map((s) => ({ ...s, ...lists[s.key] })), [listed, lists]);
  return { series, version, masks, descriptions, findings };
}
