import { useEffect, useMemo, useState, useSyncExternalStore } from 'react';
import { byCharacterCode } from './dicom-format';
import { patientAxes } from './reading-layout';
import { createSliceLoader, sliceId } from './slice-loader';
import { fetchPicture } from './slice-picture';

/** Neighbours fetched ahead, on each side of the position. */
const AHEAD = 6;

/** One loader for the pictures of all panes of a viewer. */
export function useSliceLoader() {
  const [loader] = useState(() => createSliceLoader(fetchPicture));
  return loader;
}

/** Keeps `requests` wanted under `name` while mounted; null wants nothing. */
function useWanted(loader, name, requests) {
  // The requests are rebuilt on every render; their text tells real changes.
  const text = JSON.stringify(requests);
  useEffect(() => {
    const wanted = JSON.parse(text);
    if (wanted) loader.want(name, wanted);
  }, [loader, name, text]);
  useEffect(() => () => loader.drop(name), [loader, name]);
}

/** The positions around `index`, nearest first, that exist. */
function around(index, count) {
  const steps = Array.from({ length: AHEAD }, (_, i) => [i + 1, -i - 1]).flat();
  return [index, ...steps.map((step) => index + step).filter((i) => i >= 0 && i < count)];
}

/**
 * The picture of a pane at `index`: `{ picture, isCurrent, error, retry }`.
 * While the picture of the position loads, `picture` is the one before it and
 * `isCurrent` is false. `request` is everything but the index.
 */
export function usePicture(loader, name, request, index, count) {
  const requests = around(index, count).map((i) => ({ ...request, index: i }));
  useWanted(loader, name, requests);
  const shown = useSyncExternalStore(loader.subscribe, () => loader.shown(name));
  return {
    picture: shown?.error ? null : shown,
    error: shown?.error,
    isCurrent: shown?.id === sliceId(requests[0]),
    retry: () => loader.retry(name),
  };
}

/** Whether the loader waits for a busy server. */
export function useIsPaused(loader) {
  return useSyncExternalStore(loader.subscribe, loader.isPaused);
}

/** The distinct warnings the server sent with the pictures on screen. */
export function useWarnings(loader) {
  const text = useSyncExternalStore(loader.subscribe, () => (
    JSON.stringify([...new Set(loader.allShown().map(({ info }) => info?.warning).filter(Boolean))].sort(byCharacterCode))));
  return JSON.parse(text);
}

/** Longest side of the pictures that are fetched only for their facts. */
const TINY = 16;

/** The answer to one request, without its neighbours; undefined while it loads. Null asks for nothing. */
export function useOnePicture(loader, name, request) {
  useWanted(loader, name, request && [request]);
  return useSyncExternalStore(loader.subscribe, () => (request ? loader.get(name, request) : undefined));
}

/**
 * What the pictures of the first and last slice say about a series: the size,
 * the millimetres per voxel, the positions of both ends, the stored window and
 * the axes of the patient.
 */
export function volumeOf(series, first, last) {
  const { rows, columns, positionMm: firstMm, center, width } = first.info;
  const lastMm = last.info?.positionMm ?? null;
  const slices = series.sliceCount;
  const [rowMm, columnMm] = series.pixelSpacing ?? [];
  const sliceMm = firstMm !== null && lastMm !== null && slices > 1 ? Math.abs(lastMm - firstMm) / (slices - 1) : series.sliceThickness;
  return { size: { slice: slices, row: rows, column: columns }, spacing: { slice: sliceMm, row: rowMm, column: columnMm }, firstMm, lastMm, window: { center, width }, axes: patientAxes(series.orientation) };
}

/** The request for the facts of one slice, see volumeOf. */
export const factsRequest = (collection, series, index) => ({ collection, key: series.key, plane: 'axial', index, maxSize: TINY });

/** `{ volume, error }` of a series, see volumeOf; both undefined while they load. */
export function useVolume(loader, collection, series) {
  const request = (index) => (series ? factsRequest(collection, series, index) : null);
  const first = useOnePicture(loader, `first ${series?.key}`, request(0));
  const last = useOnePicture(loader, `last ${series?.key}`, request(series?.sliceCount - 1));
  const volume = useMemo(() => (first?.info && last ? volumeOf(series, first, last) : undefined), [first, last, series]);
  return { volume, error: first?.error };
}
