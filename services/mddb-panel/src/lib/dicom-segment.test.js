// dicom-segment: the wording of points and the request.
import { describe, test, expect } from 'vitest';
import { pointLabel, segmentRequest, slicesAround } from './dicom-segment';

test('texts count from 1', () => {
  expect(pointLabel({ slice: 0, row: 1, column: 2 })).toBe('slice 1, row 2, column 3');
  expect([slicesAround(30, 60), slicesAround(3, 60), slicesAround(58, 60)]).toEqual([{ from: '21', to: '41' }, { from: '1', to: '14' }, { from: '49', to: '60' }]);
});

describe('the request', () => {
  const seeds = [{ slice: 0, row: 1, column: 2 }];
  const form = { label: ' left ', byRange: false, range: { min: '-20', max: '100' }, tolerance: '30', openingRadius: '2', limit: null };

  test('a tolerance around the points', () => {
    expect(segmentRequest(form, seeds)).toEqual({ label: 'left', seeds, tolerance: 30, openingRadius: 2 });
  });

  test('a range in some slices, both ends counted', () => {
    expect(segmentRequest({ ...form, byRange: true, limit: { from: '3', to: '9' } }, seeds))
      .toEqual({ label: 'left', seeds, huMin: -20, huMax: 100, openingRadius: 2, slices: { start: 2, end: 9 } });
  });
});
