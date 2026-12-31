// @vitest-environment jsdom
// How long a session lasts, by the clock of this computer.
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { IDLE_MS, WARNING_MS, clearClock, recordUse, sessionState, startClock, tokenLifetime } from './session-clock';

const MINUTE = 60_000;
const tokenOf = (claims) => `h.${btoa(JSON.stringify(claims)).replaceAll('+', '-').replaceAll('/', '_').replace(/=+$/, '')}.s`;
const forADay = tokenOf({ iat: 1000, exp: 1000 + 24 * 3600 });
const pass = (ms) => vi.advanceTimersByTime(ms);

beforeEach(() => {
  vi.useFakeTimers();
  sessionStorage.clear();
});
afterEach(() => vi.useRealTimers());

describe('tokenLifetime', () => {
  test('is what the server gave, whatever the time on this computer', () => {
    expect(tokenLifetime(tokenOf({ username: 'ż>?~ü'.codePointAt(0), iat: 5_000_000_000, exp: 5_000_000_060 }))).toBe(MINUTE);
  });

  test.each([['no claims', tokenOf({})], ['not a token', 'abc'], ['no token', null], ['a wrong pair', tokenOf({ iat: 9, exp: 3 })]])('is left to the server: %s', (_label, token) => {
    expect(tokenLifetime(token)).toBe(Infinity);
  });
});

describe('sessionState', () => {
  test('counts down the last minute without use, then it is over', () => {
    startClock();
    pass(IDLE_MS - WARNING_MS - 1);
    expect(sessionState(forADay)).toEqual({ over: null, secondsLeft: null });
    pass(1);
    expect(sessionState(forADay)).toEqual({ over: null, secondsLeft: 60 });
    pass(WARNING_MS - 1);
    expect(sessionState(forADay)).toEqual({ over: null, secondsLeft: 1 });
    pass(1);
    expect(sessionState(forADay)).toEqual({ over: 'idle', secondsLeft: null });
  });

  test('a use starts the idle time again, not the lifetime of the token', () => {
    const forTwentyMinutes = tokenOf({ iat: 0, exp: 20 * 60 });
    startClock();
    pass(10 * MINUTE);
    recordUse();
    pass(9 * MINUTE);
    expect(sessionState(forTwentyMinutes)).toEqual({ over: null, secondsLeft: null });
    pass(MINUTE);
    expect(sessionState(forTwentyMinutes).over).toBe('expired');
  });

  test('starts now when nothing, or nothing readable, is stored', () => {
    for (const stored of [null, '{', '{}']) {
      if (stored) sessionStorage.setItem('mddbViewer.clock', stored);
      expect(sessionState(forADay)).toEqual({ over: null, secondsLeft: null });
      clearClock();
      expect(sessionStorage.length).toBe(0);
    }
  });
});
