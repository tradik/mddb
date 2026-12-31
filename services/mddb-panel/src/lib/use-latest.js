import { useCallback, useEffect, useRef, useState } from 'react';

const idle = { data: null, busy: false, error: null };

/**
 * Keeps the answer of the latest request only. `run(fn)` aborts the request
 * before it and calls `fn(signal)`; an aborted request never changes the
 * state, whenever it settles. `data` stays while the next one loads and is
 * dropped when that fails. `cancel()` aborts without starting another.
 */
export function useLatest() {
  const [state, setState] = useState(idle);
  const controllerRef = useRef(null);

  const cancel = useCallback(() => controllerRef.current?.abort(), []);
  useEffect(() => cancel, [cancel]);

  const run = useCallback(async (fn) => {
    cancel();
    const controller = new AbortController();
    controllerRef.current = controller;
    const { signal } = controller;
    setState((s) => ({ ...s, busy: true, error: null }));
    try {
      const data = await fn(signal);
      if (!signal.aborted) setState({ ...idle, data });
    } catch (error) {
      if (!signal.aborted) setState({ ...idle, error });
    }
  }, [cancel]);

  return { ...state, run, cancel };
}
