// @vitest-environment jsdom
// The watch over an unattended workstation.
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { act, cleanup, renderHook } from '@testing-library/react';
import { IDLE_MS, WARNING_MS, startClock } from './session-clock';
import { useSessionTimeout } from './use-session-timeout';

const onOver = vi.fn();
const pass = (ms) => act(() => vi.advanceTimersByTime(ms));
const use = (type = 'pointermove') => act(() => window.dispatchEvent(new Event(type)));
const start = () => {
  startClock();
  return renderHook(() => useSessionTimeout(onOver)).result;
};

beforeEach(() => {
  vi.useFakeTimers();
  sessionStorage.clear();
  onOver.mockReset();
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

test('warns a minute before and then ends the session', () => {
  const result = start();
  pass(IDLE_MS - WARNING_MS - 1000);
  expect(result.current.secondsLeft).toBeNull();
  pass(1000);
  expect(result.current.secondsLeft).toBe(60);
  pass(WARNING_MS - 1000);
  expect(onOver).not.toHaveBeenCalled();
  pass(1000);
  expect(onOver).toHaveBeenCalledWith('idle');
});

test.each(['pointerdown', 'pointermove', 'keydown', 'wheel'])('%s counts as use', (type) => {
  const result = start();
  pass(IDLE_MS - WARNING_MS - 1000);
  use(type);
  use(type); // within the same second it is not written again
  pass(IDLE_MS - WARNING_MS - 1000);
  expect(result.current.secondsLeft).toBeNull();
});

test('during the notice only "stay" counts', () => {
  const result = start();
  pass(IDLE_MS - 30_000);
  use();
  expect(result.current.secondsLeft).toBe(30);
  act(() => result.current.stay());
  expect(result.current.secondsLeft).toBeNull();
  pass(IDLE_MS - WARNING_MS);
  expect(result.current.secondsLeft).toBe(60);
});

test('the first key after the computer slept does not prolong the session', () => {
  start();
  vi.setSystemTime(Date.now() + 2 * IDLE_MS); // no timer ran
  use('keydown');
  expect(onOver).toHaveBeenCalledWith('idle');
});

test('is checked when the tab comes back, and no more after it is gone', () => {
  start();
  vi.setSystemTime(Date.now() + IDLE_MS);
  act(() => document.dispatchEvent(new Event('visibilitychange')));
  expect(onOver).toHaveBeenCalledTimes(1);
  cleanup();
  use();
  pass(5000);
  expect(onOver).toHaveBeenCalledTimes(1);
});
