import { useState } from 'react';
import { DICOM_LANG } from '@panel/lib/client/dicom-masks';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';
import { growFocus, isFocusMask, storeFocus } from './focus-masks';
import { growOrgan } from './grow-organ';
import { organOf } from './organs';
import { useLocate } from './use-locate';

const IDLE = { armed: null, parent: null, points: [], seriesKey: null, review: null };

/**
 * Extracting an organ: `arm(label)` waits for a click, `click(side, voxel)`
 * grows the region and stores it, and `review` then holds the stored mask
 * until it is kept or discarded. `addPoint()` waits for another click, which
 * grows the region again from all points. `find(series, labels)` leaves the
 * search to the server (`locate`, see useLocate). `armFocus(organ, label)`
 * waits for a click on a dense focus inside the mask `organ`, and
 * `takeFocus(jobs)` stores foci of the review, on every date they were seen.
 * `masks` is the list of the page; `onStored(mask)` and `onRemoved(mask)` follow its changes.
 */
export function useOrgans({ collection, masks, onStored, onRemoved }) {
  const [state, setState] = useState(IDLE);
  const { busy, error, run, cancel: abort } = useLatest();
  const { armed, parent, points, seriesKey, review } = state;

  const found = (series, mask, isOnly) => {
    masks.add(series.key, [mask]);
    if (isOnly) setState({ ...IDLE, points: mask.seeds ?? [], seriesKey: series.key, review: mask });
    onStored(mask);
  };
  const locate = useLocate({ collection, onFound: found });

  const start = (next) => {
    void run(async () => null); // drops the refusal of the attempt before
    setState(next);
  };
  const arm = (label) => {
    locate.dismiss();
    start({ ...IDLE, armed: label });
  };
  const armFocus = (organ, label) => {
    locate.dismiss();
    start({ ...IDLE, armed: label, parent: organ });
  };
  /** Lets the server find the organs; the ones it cannot find wait for a click. */
  const find = (series, labels) => {
    start(IDLE);
    void locate.find(series, labels);
  };
  const cancel = () => {
    abort();
    start(review ? { ...state, armed: null } : IDLE);
  };

  const click = ({ series, volume }, voxel) => {
    if (busy) return;
    const all = seriesKey === series.key ? [...points, voxel] : [voxel];
    void run(async (signal) => {
      const request = { collection, series, volume };
      const mask = parent
        ? await growFocus({ ...request, organ: parent, label: armed, voxel }, { signal })
        : await growOrgan({ ...request, organ: organOf(armed), points: all }, { signal });
      masks.add(series.key, [mask]);
      setState({ ...IDLE, points: all, seriesKey: series.key, review: mask });
      onStored(mask);
    });
  };
  /** Each job is a request for storeFocus. */
  const takeFocus = (jobs) => run(async (signal) => {
    for (const { series, ...job } of jobs) {
      const mask = await storeFocus({ collection, series, ...job }, { signal });
      masks.add(series.key, [mask]);
      onStored(mask);
    }
  });
  const addPoint = () => {
    if (review) setState({ ...state, armed: review.label });
  };
  const keep = () => setState(IDLE);
  const remove = (key, mask) => run(async () => {
    await mddbClient.deleteDocument({ collection, key: mask.key, lang: DICOM_LANG });
    masks.remove(key, mask.key);
    setState(IDLE);
    await onRemoved(mask);
  });
  const discard = () => remove(seriesKey, review);

  const canAddPoint = Boolean(review) && !isFocusMask(review);

  return { armed, parent, points, seriesKey, review, busy, error, locate, find, arm, armFocus, takeFocus, canAddPoint, cancel, click, addPoint, keep, discard, remove };
}
