// @vitest-environment jsdom
// use-latest and lazy-part: stale answers never reach the screen, and a part
// that cannot load says so.
import { Suspense } from 'react';
import { describe, test, expect, afterEach } from 'vitest';
import { act, cleanup, render, renderHook, screen } from '@testing-library/react';
import { lazyPart } from './lazy-part';
import { useLatest } from './use-latest';

const deferred = () => {
  let settle;
  const promise = new Promise((resolve, reject) => { settle = { resolve, reject }; });
  return { promise, ...settle };
};

afterEach(cleanup);

describe('useLatest', () => {
  test('an older answer, or an older failure, is dropped', async () => {
    const { result } = renderHook(() => useLatest());
    const [first, second, third] = [deferred(), deferred(), deferred()];
    const signals = [];
    const start = (d) => act(() => { void result.current.run((signal) => { signals.push(signal); return d.promise; }); });
    start(first);
    start(second);
    start(third);
    expect(signals.map((s) => s.aborted)).toEqual([true, true, false]);
    await act(async () => { first.resolve('old'); second.reject(new Error('old')); });
    expect(result.current).toMatchObject({ data: null, busy: true, error: null });
    await act(async () => third.resolve('new'));
    expect(result.current).toMatchObject({ data: 'new', busy: false });
  });

  test('data stays while the next request runs and goes when it fails', async () => {
    const { result } = renderHook(() => useLatest());
    await act(() => result.current.run(async () => 'one'));
    const next = deferred();
    act(() => { void result.current.run(() => next.promise); });
    expect(result.current).toMatchObject({ data: 'one', busy: true });
    const failure = new Error('no');
    await act(async () => next.reject(failure));
    expect(result.current).toMatchObject({ data: null, busy: false, error: failure });
  });

  test('unmounting aborts', () => {
    const { result, unmount } = renderHook(() => useLatest());
    let signal;
    act(() => { void result.current.run((s) => { signal = s; return new Promise(() => {}); }); });
    unmount();
    expect(signal.aborted).toBe(true);
  });
});

describe('lazyPart', () => {
  test('a failed import shows a notice in place of the part', async () => {
    const Part = lazyPart(() => Promise.reject(new Error('chunk is gone')));
    render(<Suspense fallback="wait"><Part /></Suspense>);
    expect((await screen.findByRole('alert')).textContent).toContain('could not be loaded');
  });
});
