import { useMemo, useState } from 'react';
import { liveMasks } from '@panel/lib/dicom-masks';
import mddbClient from '@panel/lib/mddb-client';
import { START_VIEW } from '@panel/lib/plane-view';
import { useLatest } from '@panel/lib/use-latest';
import { FOCUS_WINDOW, isFocus } from './dense-foci';
import { isFocusMask } from './focus-masks';
import { organAt } from './guides';
import { STORED, STORED_DENSE } from './region';
import { clampPoint, isInGrid } from './region-planes';
import { boxStore } from './series-place';
import { vertebraAt } from './spine-guide';
import { WHOLE, datesOf } from './time-dates';
import { useRegions } from './use-regions';
import { whenFree } from './when-free';

const MIDDLE = [0, 0, 0];
const SOFT_TISSUE = { center: 50, width: 360 };
const DENSE = { window: { center: FOCUS_WINDOW.center, width: FOCUS_WINDOW.width }, isDense: true };
const START = {
  label: null, target: null, seek: null, anchor: null, home: MIDDLE, isPicking: false, isSeeking: false,
  plane: 'axial', point: MIDDLE, view: START_VIEW, window: SOFT_TISSUE, hidden: [], isStoredFocus: false, isDense: false, closeUp: null, opacity3d: null,
  hasOutlines: true, hasCut: true, hasCross: true, mode: 'dates', pair: null, opacity: 50, curtain: 50, threshold: 60,
};

/** Where to look for a marked area once its date is placed. */
const seekOf = ({ seriesKey, centreMm, ...area }) => ({ seriesKey, mm: centreMm, isClose: isFocus(area) });

/** The state after the place that was looked for is known in the common frame. */
function found(state, grid, toCommon) {
  const { seek, target } = state;
  const isPlace = target.kind === 'place';
  const exact = toCommon?.(seek.mm);
  // Outside of what the server cuts out around the organ, the images are placed around the place itself.
  if (isPlace && !(exact && isInGrid(grid, exact))) return { ...state, seek: null, anchor: { seriesKey: seek.seriesKey, voxel: target.place.voxel } };
  if (!exact) return { ...state, seek: null };
  const point = clampPoint(grid, exact.map(Math.round));
  return { ...state, seek: null, point, ...(isPlace && { home: point }), closeUp: seek.isClose ? exact : null };
}

/**
 * The same place on all dates of a person at once. `target` says what is
 * shown: `{ kind }` with `organ`, `whole`, `finding` (`id`) or `place`
 * (`place`: `{ seriesKey, date, voxel, guide, distanceMm }`), and `label` is
 * the organ the dates are laid onto each other by.
 *
 * `open(label)` shows an organ, `openAt(area)` a marked area,
 * `openPlace(series, { voxel } | { mm })` any place, `close()` goes back to
 * the station and `resume()` to what was shown last.
 */
export function useOverTime({ collection, studies, seriesList, spineOf }) {
  const [state, setState] = useState(START);
  const [isOpen, setOpen] = useState(false);
  const { label, target, anchor, seek, hidden, pair, isDense } = state;
  const [boxOf] = useState(() => boxStore(collection));
  const { run, busy: isPlacing, error: placeError } = useLatest();
  const chosenKey = target?.place?.seriesKey;
  const dates = useMemo(() => (isOpen && target ? datesOf(studies, seriesList, label, chosenKey) : []), [isOpen, target, label, studies, seriesList, chosenKey]);
  const { grid, reference, regions, retry } = useRegions({ collection, label, dates, anchor, boxOf }, isDense ? STORED_DENSE : STORED);

  const sought = seek && regions[seek.seriesKey];
  if (sought && !sought.error) setState((s) => found(s, grid, sought.toCommon));

  const shown = useMemo(() => dates.filter(({ key }) => !hidden.includes(key)), [dates, hidden]);
  const change = (patch) => setState((s) => ({ ...s, ...patch }));
  /** What the person moves by hand stays where it is. */
  const moved = (patch) => change({ ...patch, isSeeking: false });
  /** Drops a place that is still being looked for. */
  const cancel = () => void run(async () => null);
  const show = (patch) => {
    cancel();
    setOpen(true);
    setState((s) => ({ ...START, plane: s.plane, ...patch }));
  };
  /** By the organ or the vertebra nearest to it. With `isBySpine` the spine is measured for that where it was not yet. */
  const openPlace = (series, place, isBySpine = false) => {
    setOpen(true);
    setState((s) => ({ ...s, label: s.label ?? WHOLE, isPicking: false, isSeeking: false }));
    void run(async (signal) => {
      const others = datesOf(studies, seriesList, WHOLE, series.key).filter(({ key }) => key !== series.key).map((date) => date.series);
      const guide = await organAt({ series, others, place, boxOf });
      const { voxel, mm } = guide ?? place;
      const spine = spineOf(series) ?? (isBySpine ? (await whenFree(() => mddbClient.getDicomSpine({ collection, key: series.key }, { signal }), signal)).spine : undefined);
      const level = await vertebraAt({ collection, series, spine, voxel }, signal);
      signal.throwIfAborted();
      const isLevel = level !== null && (!guide || level.distanceMm < guide.distanceMm);
      const { label: by, distanceMm } = (isLevel ? level : guide) ?? {};
      const next = { target: { kind: 'place', place: { seriesKey: series.key, date: series.studyDate, voxel, guide: by, distanceMm, isLevel, isBySpine } } };
      const byPlace = { label: WHOLE, anchor: { seriesKey: series.key, voxel, ...(isLevel && { mm: level.mm }) } };
      setState((s) => ({ ...START, plane: s.plane, ...next, ...(guide && !isLevel ? { label: guide.label, seek: { seriesKey: series.key, mm } } : byPlace) }));
    });
  };

  const placed = dates.filter(({ key }) => regions[key]?.cube);
  const [older, newer] = placed.slice(-2);
  const chosen = pair?.every((key) => placed.some((date) => date.key === key)) ? pair : (newer && [older.key, newer.key]);
  return {
    ...state, change, isOpen, dates, placed, grid, regions, retry, isPlacing, placeError, openPlace, shown,
    referenceDate: dates.find(({ key }) => key === reference)?.date,
    pair: chosen ?? null,
    /** A dense focus is so small that a cut would hide it in 3D, and it starts in the window for such foci. */
    open: (next, isSeeking = false) => {
      const isStoredFocus = seriesList.some((series) => liveMasks(series, next).some(isFocusMask));
      show({ label: next, target: { kind: next === WHOLE ? 'whole' : 'organ' }, isSeeking, ...(isStoredFocus && { ...DENSE, isStoredFocus, hasCut: false }) });
    },
    /** A dense focus is shown from close up. An area of the organ on screen only moves the images. */
    openAt: (area) => {
      const next = { target: { kind: 'finding', id: area.id }, seek: seekOf(area), isSeeking: false };
      if (isOpen && area.label === label && !anchor) change(next);
      else show({ label: area.label, ...next });
    },
    close: () => {
      cancel();
      setOpen(false);
    },
    resume: () => setOpen(true),
    /** Takes a point of the images of a date as the place to show. */
    pick: (key, point) => openPlace(dates.find((date) => date.key === key).series, regions[key].locate(point)),
    /** Zoom and pan by hand end a close-up. */
    setView: (view) => moved({ view, closeUp: null }),
    toggleDate: (key) => change({ hidden: hidden.includes(key) ? hidden.filter((item) => item !== key) : [...hidden, key] }),
    setPoint: (point) => moved({ point: clampPoint(grid, point) }),
    moveAlong: (axis, mm) => setState((s) => ({ ...s, isSeeking: false, point: clampPoint(grid, s.point.with(axis, mm)) })),
  };
}
