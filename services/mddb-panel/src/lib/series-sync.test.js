// series-sync: when positions are matched in millimetres and when by share.
import { describe, test, expect } from 'vitest';
import { patientAxes } from './reading-layout';
import { matchedVoxel, sliceMm, syncRule } from './series-sync';
import { seriesOf } from '../../test/imaging-fixtures.js';

const volume = (slice, firstMm, lastMm, grid = {}) => ({ size: { slice, row: 100, column: 200, ...grid }, firstMm, lastMm });
const a = volume(101, 0, 100);
const b = volume(51, 50, 150);

describe('the rule', () => {
  const rule = (patchA = {}, patchB = {}, volumeB = b) => syncRule(seriesOf(1, patchA), a, seriesOf(2, patchB), volumeB);

  test('millimetres for one frame of reference and one grid', () => {
    expect(rule()).toBe('millimetres');
  });

  test.each([
    ['another frame of reference', { frameOfReferenceUid: 'f2' }],
    ['no frame of reference', { frameOfReferenceUid: undefined }, { frameOfReferenceUid: undefined }],
    ['another orientation', { orientation: [-1, 0, 0, 0, -1, 0] }],
    ['no pixel spacing', { pixelSpacing: undefined }],
    ['missing slices', { geometryIssues: ['sliceGap'] }],
    ['another matrix', {}, {}, volume(51, 50, 150, { row: 90 })],
    ['ranges that do not meet', {}, {}, volume(51, 200, 300)],
    ['unknown positions', {}, {}, volume(51, null, null)],
    ['one image', {}, {}, volume(1, 50, 50)],
  ])('otherwise the share of the range: %s', (_name, patchA, patchB, volumeB) => {
    expect(rule(patchA, patchB, volumeB)).toBe('relative');
  });
});

test('positions along the scan', () => {
  expect([sliceMm(b, 0), sliceMm(b, 25), sliceMm(volume(1, 7, 7), 0), sliceMm(volume(5, 1, null), 0), sliceMm(volume(5, null, 1), 0)]).toEqual([50, 100, 7, null, null]);
});

test('millimetres find the same position and stop at the end of the scan', () => {
  const voxel = { slice: 60, row: 5, column: 6 };
  expect(matchedVoxel('millimetres', voxel, a, b)).toEqual({ slice: 5, row: 5, column: 6 });
  expect(matchedVoxel('millimetres', { ...voxel, slice: 0 }, a, b).slice).toBe(0);
  expect(matchedVoxel('millimetres', { ...voxel, slice: 50 }, b, a).slice).toBe(100);
  const down = volume(101, 100, 0); // stored from the head down
  expect(matchedVoxel('millimetres', voxel, a, down).slice).toBe(40);
});

test('shares keep the ends at the ends', () => {
  const small = { size: { slice: 11, row: 50, column: 100 } };
  expect(matchedVoxel('relative', { slice: 100, row: 0, column: 199 }, a, small)).toEqual({ slice: 10, row: 0, column: 99 });
  expect(matchedVoxel('relative', { slice: 0, row: 0, column: 0 }, volume(1, 0, 0), small).slice).toBe(5);
});

describe('shares of studies scanned in different positions', () => {
  const lying = (orientation, size) => ({ size, axes: patientAxes(orientation) });
  const supine = lying([1, 0, 0, 0, 1, 0], { slice: 11, row: 21, column: 41 });

  test.each([
    ['prone', [-1, 0, 0, 0, -1, 0], { slice: 2, row: 15, column: 36 }],
    ['feet first', [-1, 0, 0, 0, 1, 0], { slice: 8, row: 5, column: 36 }],
    ['on one side, stored turned', [0, 1, 0, -1, 0, 0], { slice: 2, row: 18, column: 10 }],
  ])('%s: the same part of the body, and back', (_name, orientation, expected) => {
    const other = lying(orientation, supine.size);
    const voxel = { slice: 2, row: 5, column: 4 };
    expect(matchedVoxel('relative', voxel, supine, other)).toEqual(expected);
    expect(matchedVoxel('relative', expected, other, supine)).toEqual(voxel);
  });
});
