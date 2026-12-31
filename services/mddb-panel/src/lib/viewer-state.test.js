// viewer-state: which series are open and how they move together.
import { test, expect } from 'vitest';
import { isUnset, moveSide, openMain, openedViewer, setLocked, toggleBeside } from './viewer-state';

const place = (slice) => ({ slice, row: 1, column: 1 });
const start = openedViewer({ key: 'a', index: 3 });
const two = toggleBeside(start, 'b');

test('a series opens at a slice or at a place still to be found', () => {
  expect(start).toEqual({ sides: [{ key: 'a', voxel: { slice: 3 } }], locked: true, only: null });
  expect(isUnset(openedViewer({ key: 'a' }).sides[0])).toBe(true);
});

test('a second series stands beside the first, is replaced and goes', () => {
  expect(two.sides.map(({ key }) => key)).toEqual(['a', 'b']);
  expect(toggleBeside(two, 'c').sides.map(({ key }) => key)).toEqual(['a', 'c']);
  expect(toggleBeside({ ...two, only: 'coronal' }, 'b')).toEqual({ ...start, only: null });
  expect([toggleBeside({ ...start, only: 'surface' }, 'b').only, toggleBeside({ ...start, only: 'sagittal' }, 'b').only]).toEqual([null, 'sagittal']);
});

test('another first series keeps the second, unless it is the same one', () => {
  const moved = moveSide(two, 1, place(9));
  expect(openMain(moved, 'c').sides).toEqual([{ key: 'c', voxel: {} }, { key: 'b', voxel: {} }]);
  expect(openMain({ ...moved, locked: false }, 'c').sides[1].voxel).toEqual(place(9));
  expect(openMain(moved, 'b').sides).toEqual([{ key: 'b', voxel: {} }]);
});

test('locked sides move together, free ones apart', () => {
  const match = ({ slice }) => place(slice * 2);
  expect(moveSide(two, 0, place(4), match).sides.map(({ voxel }) => voxel.slice)).toEqual([4, 8]);
  expect(moveSide({ ...two, locked: false }, 0, place(4), match).sides[1].voxel).toEqual({});
  expect(moveSide(two, 0, place(4), null).sides[1].voxel).toEqual({}); // the sizes are not known yet
});

test('unlocking leaves the second where it is, locking brings it back', () => {
  const free = setLocked(two, false, place(8));
  expect([free.locked, free.sides[1].voxel]).toEqual([false, place(8)]);
  expect(isUnset(setLocked(free, true, place(8)).sides[1])).toBe(true);
});
