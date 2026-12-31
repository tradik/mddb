// slice-loader: order, limits, cancelling, waiting for a busy server, memory.
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { KEPT, PARALLEL, PATIENCE_MS, REST_MS, createSliceLoader } from './slice-loader';

let open;
let loader;

/** A fetch whose answers are given by hand, in the order they were asked for. */
const fetchSlice = (request, { signal }) => new Promise((resolve, reject) => {
  open.push({ i: request.i, signal, answer: () => resolve({ bitmap: { i: request.i, close: vi.fn() }, info: {} }), fail: reject });
});
const at = (...indexes) => indexes.map((i) => ({ i }));
const flush = (ms = 0) => vi.advanceTimersByTimeAsync(ms);
const asked = () => open.map(({ i }) => i);
const call = (i) => open.findLast((c) => c.i === i);
const answer = (...indexes) => {
  indexes.forEach((i) => call(i).answer());
  return flush();
};
const busy = (retryAfter) => Object.assign(new Error('busy'), { status: 503, retryAfter });

beforeEach(() => {
  vi.useFakeTimers();
  open = [];
  loader = createSliceLoader(fetchSlice);
});
afterEach(() => vi.useRealTimers());

describe('order', () => {
  test('the pictures of the positions go first, neighbours after a rest, few at a time', async () => {
    loader.want('a', at(1, 2, 3, 4));
    loader.want('b', at(11, 12, 13));
    expect(asked()).toEqual([1, 11]);
    await flush(REST_MS);
    expect(asked()).toEqual([1, 11, 2, 12]);
    expect(open).toHaveLength(PARALLEL);
    await answer(1, 11);
    expect(asked()).toEqual([1, 11, 2, 12, 3, 13]);
    expect(loader.shown('a').bitmap.i).toBe(1);
    expect(loader.get('a', { i: 1 })).toBe(loader.shown('a'));
    expect(loader.get('a', { i: 2 })).toBeUndefined();
    expect(loader.allShown().map(({ bitmap }) => bitmap.i)).toEqual([1, 11]);
  });

  test('a neighbour on its way is kept when the position reaches it, and shown at once when it is there', async () => {
    loader.want('a', at(1, 2, 3));
    await flush(REST_MS);
    await answer(1, 3);
    loader.want('a', at(2, 3, 4));
    expect(call(2).signal.aborted).toBe(false);
    expect(loader.shown('a').bitmap.i).toBe(1); // the picture before, until the next one is there
    await answer(2);
    expect(loader.shown('a').bitmap.i).toBe(2);
    loader.want('a', at(3, 4));
    expect(loader.shown('a').bitmap.i).toBe(3);
    expect(asked().filter((i) => i === 3)).toHaveLength(1);
  });
});

describe('moving on', () => {
  test('requests nobody wants are cancelled, and their late answers dropped', async () => {
    loader.want('a', at(1, 2));
    await flush(REST_MS);
    await flush(PATIENCE_MS);
    loader.want('a', at(50));
    expect([call(1), call(2)].map(({ signal }) => signal.aborted)).toEqual([true, true]);
    await answer(1);
    expect(loader.shown('a')).toBeNull();
    await answer(50);
    expect(loader.shown('a').bitmap.i).toBe(50);
  });

  test('during a drag a recent picture may still arrive, but never replaces a newer one', async () => {
    loader.want('a', at(1));
    loader.want('a', at(2));
    loader.want('a', at(3));
    expect(open.some(({ signal }) => signal.aborted)).toBe(false);
    await answer(2);
    expect(loader.shown('a').bitmap.i).toBe(2);
    await answer(1);
    expect(loader.shown('a').bitmap.i).toBe(2);
    await answer(3);
    expect(loader.shown('a').bitmap.i).toBe(3);
    loader.want('a', at(4));
    loader.want('a', at(3));
    await answer(4);
    expect(loader.shown('a').bitmap.i).toBe(3); // back at a picture that is kept
  });

  test('a pane that goes frees its pictures and requests', async () => {
    loader.want('a', at(1, 2));
    await flush(REST_MS);
    await answer(1);
    const { bitmap } = loader.shown('a');
    loader.drop('a');
    expect(bitmap.close).not.toHaveBeenCalled(); // a pane of the same name may still draw it once
    expect(call(2).signal.aborted).toBe(true);
    call(2).fail(new Error('aborted'));
    await flush(1);
    expect(bitmap.close).toHaveBeenCalled();
    expect([loader.shown('a'), loader.allShown()]).toEqual([null, []]);
    loader.drop('never wanted');
  });
});

describe('failures', () => {
  test('a busy server gets a pause of the length it asks for, and longer ones when it stays busy', async () => {
    loader.want('a', at(1));
    loader.want('b', at(2));
    call(1).fail(busy(3));
    call(2).fail(busy());
    await flush();
    expect(loader.isPaused()).toBe(true);
    loader.want('c', at(3));
    await flush(2900);
    expect(asked()).toEqual([1, 2]);
    await flush(200);
    expect(loader.isPaused()).toBe(false);
    expect(asked()).toEqual([1, 2, 1, 2, 3]);
    call(1).fail(Object.assign(busy(), { status: 429 }));
    await flush(1900);
    expect(loader.isPaused()).toBe(true);
    await flush(200);
    await answer(1, 2, 3);
    expect(loader.shown('a').bitmap.i).toBe(1);
    loader.want('a', at(9));
    call(9).fail(busy());
    await flush(1001); // the count starts again after an answer
    expect(loader.isPaused()).toBe(false);
  });

  test('another refusal takes the place of the picture until it is asked for again', async () => {
    loader.want('a', at(1));
    await answer(1);
    loader.want('a', at(2));
    call(2).fail(Object.assign(new Error('no'), { status: 409 }));
    await flush();
    expect(loader.shown('a').error.status).toBe(409);
    loader.retry('a');
    expect(loader.shown('a')).toBeNull();
    expect(asked()).toEqual([1, 2, 2]);
    await answer(2);
    expect(loader.shown('a').bitmap.i).toBe(2);
  });

  test('a neighbour that failed is not shown', async () => {
    loader.want('a', at(1, 2));
    await answer(1);
    await flush(REST_MS);
    call(2).fail(new Error('no'));
    await flush();
    expect(loader.shown('a').bitmap.i).toBe(1);
  });
});

test('a pane keeps its last pictures only, never dropping what is wanted or on screen', async () => {
  loader.want('a', at(0));
  await answer(0);
  const first = loader.shown('a').bitmap;
  for (let i = 1; i <= KEPT; i++) {
    loader.want('a', at(i, 0));
    await answer(i);
  }
  expect(first.close).not.toHaveBeenCalled(); // still wanted as a neighbour
  expect(loader.get('a', { i: 1 })).toBeUndefined();
  loader.want('a', at(99));
  await answer(99);
  expect(first.close).toHaveBeenCalled();
});

test('listeners hear of changes until they leave', async () => {
  const listener = vi.fn();
  const leave = loader.subscribe(listener);
  loader.want('a', at(1));
  expect(listener).toHaveBeenCalledTimes(1);
  leave();
  await answer(1);
  expect(listener).toHaveBeenCalledTimes(1);
});
