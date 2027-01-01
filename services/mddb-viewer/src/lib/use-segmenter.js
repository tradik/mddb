import { useCallback, useEffect, useRef, useState } from 'react';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';
import { isRunning } from './segmenter-job';
import { pause, whenFree } from './when-free';

/** How often a running job is asked about, in seconds. */
export const POLL_S = 3;
const NOT_FOUND = 404;

/** The same reasons as for descriptions, which name another model. */
const REASONS = { notConfigured: 'noSegmenter', noAuth: 'segmenterNoAuth' };
function named(error) {
  if (REASONS[error.body?.reason]) error.body = { ...error.body, reason: REASONS[error.body.reason] };
  return error;
}

/**
 * The segmentation model the operator connected. `status` says which it is and
 * what it outlines. `start({ key })` or `start({ study })` sends a series or a
 * study to it, and `confirm()` does so again for one that was held back because
 * it can show who the person is. `job` is the job on the series in
 * `seriesKeys`, followed until it ends, also one that somebody started before;
 * then `onStored(keys)` reads the outlines of its series. Leaving the page does
 * not end a job, `cancel()` does.
 */
export function useSegmenter({ collection, isOn, seriesKeys, onStored }) {
  const { data: status, error: statusError, run: ask } = useLatest();
  const { busy: isStarting, error: startError, run: runStart } = useLatest();
  const [job, setJob] = useState(null);
  const [request, setRequest] = useState(null);
  const [cancelled, setCancelled] = useState(null);
  const [followError, setFollowError] = useState(null);
  const [attempt, setAttempt] = useState(0);
  const latest = useRef({});
  useEffect(() => {
    latest.current = { seriesKeys, onStored };
  });

  const load = useCallback(() => ask(async (signal) => {
    const answer = await whenFree(() => mddbClient.getDicomSegmenter({ collection }, { signal }), signal).catch((error) => { throw named(error); });
    const isOwn = ({ series }) => series.some(({ key }) => latest.current.seriesKeys.includes(key));
    setJob((now) => now ?? answer.jobs.find((item) => isRunning(item) && isOwn(item)) ?? null);
    return answer;
  }), [ask, collection]);
  useEffect(() => {
    if (isOn) void load();
  }, [isOn, load]);

  const id = job && isRunning(job) ? job.id : null;
  useEffect(() => {
    if (!id) return undefined;
    const controller = new AbortController();
    const { signal } = controller;
    /** The outlines first, so that they are there when the job is said to be done. */
    const end = async (last) => {
      await latest.current.onStored(last.series.map(({ key }) => key));
      setJob(last);
    };
    const follow = async () => {
      let known = null;
      for (;;) {
        await pause(POLL_S, signal);
        try {
          known = await whenFree(() => mddbClient.getDicomSegmenterJob({ collection, id }, { signal }), signal);
        } catch (error) {
          if (error.status !== NOT_FOUND) throw error;
          return end({ id, state: 'lost', series: known?.series ?? latest.current.seriesKeys.map((key) => ({ key, state: 'cancelled', masks: [], notStored: [] })) });
        }
        if (!isRunning(known)) return end(known);
        setJob(known);
      }
    };
    follow().catch((error) => {
      if (!signal.aborted) setFollowError(error);
    });
    return () => controller.abort();
  }, [collection, id, attempt]);

  const start = (what) => {
    setRequest(what);
    setFollowError(null);
    void runStart(async (signal) => {
      try {
        setJob(await mddbClient.runDicomSegmenter({ collection, ...what }, { signal }));
      } catch (error) {
        // Somebody else was faster: theirs is followed.
        if (error.body?.reason !== 'running') throw named(error);
        setJob(await mddbClient.getDicomSegmenterJob({ collection, id: error.body.job }, { signal }));
      }
    });
  };
  return {
    isOn, status, statusError, load, job, isStarting, startError, start, followError,
    /** Asks for the job again after the connection broke. */
    follow: () => {
      setFollowError(null);
      setAttempt((n) => n + 1);
    },
    isHeldBack: startError?.body?.reason === 'recognizable',
    confirm: () => start({ ...request, allowRecognizable: true }),
    isCancelling: Boolean(id) && cancelled === id,
    cancel: () => {
      setCancelled(id);
      void runStart(async (signal) => {
        await mddbClient.cancelDicomSegmenterJob({ collection, id }, { signal });
      });
    },
    dismiss: () => setJob(null),
  };
}
