// Which dates are on screen, and in which colour slot.
import { describe, test, expect } from 'vitest';
import { SLOT_COLORS, selectOne, shownSlots, toggle, withIds } from './model-selection';
import { MAX_SURFACES } from './mesh-gpu';

const models = withIds([{ date: '2026-01-01' }, { date: '2026-03-01' }, { date: '2026-02-01' }]);
const [jan, mar, feb] = models.map(({ id }) => id);

test('every slot has its own colour, and the 3D view can draw them all', () => {
  expect(new Set(SLOT_COLORS).size).toBe(SLOT_COLORS.length);
  expect(SLOT_COLORS.length).toBeLessThanOrEqual(MAX_SURFACES);
});

test('ids do not depend on the URL and tell two studies of one day apart', () => {
  const ids = (url) => withIds([{ date: 'd', url }, { date: 'd', url: `${url}2` }]).map(({ id }) => id);
  expect(ids('a')).toEqual(['d#1', 'd#2']);
  expect(ids('b')).toEqual(ids('a'));
});

describe('shownSlots', () => {
  test('starts with the latest date', () => {
    expect(shownSlots(null, models, false)).toEqual([mar, null, null, null]);
    expect(shownSlots(null, models, true)).toEqual([mar, null, null, null]);
    expect(shownSlots(null, [], true)).toEqual([null, null, null, null]);
  });

  test('shows one date, in its colour, unless it is an overlay', () => {
    const chosen = [null, feb, jan, null];
    expect(shownSlots(chosen, models, true)).toEqual(chosen);
    expect(shownSlots(chosen, models, false)).toEqual([null, feb, null, null]);
  });

  test('drops dates that are gone, and falls back to the latest', () => {
    expect(shownSlots(['x#1', feb, null, null], models, true)).toEqual([null, feb, null, null]);
    expect(shownSlots(['x#1', null, null, null], models, true)).toEqual([mar, null, null, null]);
    expect(shownSlots(['x#1', null, null, null], models, false)).toEqual([mar, null, null, null]);
  });

  test('an overlay the user emptied stays empty', () => {
    expect(shownSlots([null, null, null, null], models, true)).toEqual([null, null, null, null]);
  });
});

test('toggle uses the first free slot and leaves the others alone', () => {
  const both = toggle(selectOne(jan), feb);
  expect(both).toEqual([jan, feb, null, null]);
  expect(toggle(both, jan)).toEqual([null, feb, null, null]);
  expect(toggle([null, feb, null, null], mar)).toEqual([mar, feb, null, null]);
  expect(toggle(['a', 'b', 'c', 'd'], 'e')).toEqual(['a', 'b', 'c', 'd']);
});
