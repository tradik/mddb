/**
 * Loads the surface files of the dates on screen. A file that is no longer
 * wanted is aborted and its answer ignored; the last few are kept, because
 * the server builds a surface anew for every request.
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { parseGlb } from './glb';

/** Surfaces kept in memory, those on screen included. */
export const KEPT_RESULTS = 8;

/** `results` with one more, without the oldest ones that are not `wanted`. */
function keep(results, url, result, wanted) {
  const entries = Object.entries({ ...results, [url]: result });
  let surplus = entries.length - KEPT_RESULTS;
  return Object.fromEntries(entries.filter(([key]) => wanted.includes(key) || surplus-- <= 0));
}

/**
 * @param {{ url: string, label: string }[]} wanted the models on screen
 * @param {(url: string, options: { signal: AbortSignal }) => Promise<ArrayBuffer>} fetchModel
 * @param {(message: string) => void} [onError] told about every failed load
 * @returns {{ results: Object<string, { mesh?: object, error?: string }>, retry: (url: string) => void }}
 *   by URL; a missing entry is still loading.
 */
export function useMeshModels(wanted, fetchModel, onError) {
  const [results, setResults] = useState({});
  const loads = useRef(new Map());
  const latest = useRef({});

  useEffect(() => {
    latest.current = { fetchModel, onError, wanted: wanted.map(({ url }) => url) };
  });

  useEffect(() => {
    const running = loads.current;
    const urls = new Set(wanted.map(({ url }) => url));
    for (const [url, controller] of running) {
      if (urls.has(url)) continue;
      controller.abort();
      running.delete(url);
    }
    const load = async ({ url, label }, controller) => {
      let result;
      try {
        result = { mesh: parseGlb(await latest.current.fetchModel(url, { signal: controller.signal })) };
      } catch (err) {
        result = { error: err?.message || 'The surface could not be loaded.' };
      }
      if (controller.signal.aborted) return;
      running.delete(url);
      setResults((all) => keep(all, url, result, latest.current.wanted));
      if (result.error) latest.current.onError?.(`${label}: ${result.error}`);
    };
    for (const model of wanted) {
      if (results[model.url] || running.has(model.url)) continue;
      const controller = new AbortController();
      running.set(model.url, controller);
      void load(model, controller);
    }
  }, [wanted, results]);

  useEffect(() => {
    const running = loads.current;
    return () => {
      running.forEach((controller) => controller.abort());
      running.clear();
    };
  }, []);

  const retry = useCallback((url) => {
    setResults(({ [url]: _failed, ...others }) => others);
  }, []);

  return { results, retry };
}
