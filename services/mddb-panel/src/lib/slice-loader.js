/**
 * Loads the pictures of the imaging viewer. Each pane says which pictures it
 * wants, the one for its position first and its neighbours after it. The
 * loader keeps few requests open at once, fetches the pictures of the
 * positions before the neighbours, drops requests nobody wants any more,
 * waits when the server is busy, and keeps the last pictures of each pane.
 */

/** Requests open at the same time, over all panes. */
export const PARALLEL = 4;
/** Pictures kept per pane. */
export const KEPT = 32;
/** Neighbours are fetched when no pane has asked for anything new this long. */
export const REST_MS = 80;
/**
 * The picture of a position asked for this recently may still arrive after
 * the position moved on: during a drag it is newer than the one on screen.
 */
export const PATIENCE_MS = 300;
const MAX_PAUSE_S = 30;

const BUSY = new Set([429, 503]);

/** The identity of a request; undefined fields do not count. */
export function sliceId(request) {
  return JSON.stringify(request);
}

/**
 * @param {(request: object, options: { signal: AbortSignal }) => Promise<{ bitmap?: ImageBitmap, info: object }>} fetchSlice
 */
export function createSliceLoader(fetchSlice) {
  const panes = new Map();
  const listeners = new Set();
  let running = [];
  let sequence = 0;
  let resting = true;
  let restTimer;
  let busyAnswers = 0;
  let paused = false;

  const notify = () => listeners.forEach((listener) => listener());

  const paneOf = (name) => {
    if (!panes.has(name)) panes.set(name, { wanted: [], kept: new Map(), shown: null });
    return panes.get(name);
  };

  /** The most urgent picture that is neither kept nor on its way. */
  const nextJob = () => [...panes]
    .flatMap(([name, pane]) => pane.wanted.map((want, rank) => ({ ...want, name, rank })))
    .filter(({ name, id, rank }) => (resting || rank === 0) && !panes.get(name).kept.has(id)
      && !running.some((job) => job.name === name && job.id === id))
    .sort((a, b) => a.rank - b.rank)[0];

  /** Keeps an answer, and drops the oldest ones that nobody wants. */
  const keep = (pane, entry) => {
    pane.kept.set(entry.id, entry);
    for (const [id, old] of pane.kept) {
      if (pane.kept.size <= KEPT) break;
      if (old === entry || old === pane.shown || pane.wanted.some((want) => want.id === id)) continue;
      pane.kept.delete(id);
      old.bitmap?.close();
    }
  };

  /** Shows the picture of the position, or a newer one than that on screen. */
  const show = (pane, entry) => {
    const isWanted = pane.wanted[0].id === entry.id;
    const isNewer = entry.lead && !entry.error && entry.sequence > (pane.shown?.sequence ?? 0) && !pane.kept.has(pane.wanted[0].id);
    if (isWanted || isNewer) pane.shown = entry;
  };

  const pause = (error) => {
    busyAnswers += 1;
    paused = true;
    const seconds = Math.min(MAX_PAUSE_S, Math.max(error.retryAfter ?? 0, 2 ** (busyAnswers - 1)));
    setTimeout(() => {
      paused = false;
      notify();
      pump();
    }, seconds * 1000);
  };

  const start = async ({ name, id, request, rank }) => {
    const pane = panes.get(name);
    const controller = new AbortController();
    sequence += 1;
    const job = { name, id, controller, lead: rank === 0, startedAt: Date.now(), sequence };
    running.push(job);
    const answer = await fetchSlice(request, { signal: controller.signal }).catch((error) => ({ error }));
    running = running.filter((other) => other !== job);
    if (controller.signal.aborted) {
      answer.bitmap?.close();
      return;
    }
    if (BUSY.has(answer.error?.status)) {
      if (!paused) pause(answer.error);
    } else {
      busyAnswers = 0;
      const entry = { ...answer, id, lead: job.lead, sequence: job.sequence };
      show(pane, entry);
      keep(pane, entry);
    }
    notify();
    pump();
  };

  function pump() {
    while (!paused && running.length < PARALLEL) {
      const job = nextJob();
      if (!job) return;
      void start(job);
    }
  }

  /** Aborts the requests of a pane that `isNeeded` does not keep. */
  const abort = (name, isNeeded) => {
    running = running.filter((job) => {
      if (job.name !== name || isNeeded(job)) return true;
      job.controller.abort();
      return false;
    });
  };

  return {
    /** Sets what a pane wants, the picture of its position first. */
    want(name, requests) {
      const pane = paneOf(name);
      pane.wanted = requests.map((request) => ({ id: sliceId(request), request }));
      abort(name, (job) => pane.wanted.some(({ id }) => id === job.id) || (job.lead && Date.now() - job.startedAt < PATIENCE_MS));
      const first = pane.kept.get(pane.wanted[0].id);
      if (first) {
        // Used again, so it is the last to be dropped.
        pane.kept.delete(first.id);
        pane.kept.set(first.id, first);
        pane.shown = first;
      }
      resting = false;
      clearTimeout(restTimer);
      restTimer = setTimeout(() => {
        resting = true;
        pump();
      }, REST_MS);
      notify();
      pump();
    },

    /**
     * Forgets a pane with its requests and pictures. The pictures are closed
     * a moment later: a pane mounted again under the same name has them in
     * its render and still draws them once.
     */
    drop(name) {
      abort(name, () => false);
      const kept = [...(panes.get(name)?.kept.values() ?? [])];
      setTimeout(() => kept.forEach((entry) => entry.bitmap?.close()));
      panes.delete(name);
      notify();
      pump();
    },

    /** Asks again for what failed in a pane. */
    retry(name) {
      const pane = panes.get(name);
      for (const [id, entry] of pane.kept) if (entry.error) pane.kept.delete(id);
      pane.shown = null;
      notify();
      pump();
    },

    /** The answer to a request of a pane, if it is there. */
    get: (name, request) => panes.get(name)?.kept.get(sliceId(request)),

    /** What a pane has on screen: the picture of its position, or the last one before it. */
    shown: (name) => panes.get(name)?.shown ?? null,

    /** The answers on screen in all panes. */
    allShown: () => [...panes.values()].flatMap(({ shown }) => shown ?? []),

    /** Whether the loader waits because the server is busy. */
    isPaused: () => paused,

    /** Tells `listener` about every change of the above; returns the way to leave. */
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
}
