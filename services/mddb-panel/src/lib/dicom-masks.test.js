// dicom-masks: wording of masks and which belong together.
import { describe, test, expect } from 'vitest';
import { liveMasks, maskFacts, seriesWithLabels, sharedLabels } from './dicom-masks';
import { maskOf, seriesOf } from '../../test/imaging-fixtures.js';

describe('maskFacts', () => {
  test('a mask as the timeline lists it', () => {
    expect(maskFacts(maskOf(1, 'left'))).toEqual([
      'A region grown from your point', '151,000 voxels', 'Volume 96,640 mm³', 'Mean 32.5 HU', 'Review status: candidate',
    ]);
  });

  test('a mask just stored has more, one of unknown size less', () => {
    expect(maskFacts(maskOf(1, 'left', { method: 'imported', volumeMm3: undefined, meanHu: 0, sdHu: 12, minHu: -5, maxHu: 60 }))).toEqual([
      'An imported mask', '151,000 voxels', 'Mean 0 HU', 'Standard deviation 12 HU', 'Values -5 to 60 HU', 'Review status: candidate',
    ]);
    expect(['builtin', 'seeds'].map((source) => maskFacts(maskOf(1, 'left', { source }))[0])).toEqual(['Outlined by the server', 'A region grown from your point']);
    expect(maskFacts(maskOf(1, 'left', { method: 'other', meanHu: null, volumeMm3: null, minHu: 1 }))).toEqual(['other', '151,000 voxels', 'Review status: candidate']);
  });
});

describe('masks across series', () => {
  const list = [
    seriesOf(1, { masks: [maskOf(1, 'left'), maskOf(1, 'b'), maskOf(1, 'old')] }),
    seriesOf(2, { masks: [maskOf(2, 'left'), maskOf(2, 'b'), maskOf(2, 'old', { stale: true })] }),
    seriesOf(3),
  ];

  test('a mask that is out of date does not count', () => {
    expect(liveMasks(list[1]).map((m) => m.label)).toEqual(['left', 'b']);
    expect(liveMasks(list[1], 'left')).toEqual([list[1].masks[0]]);
    expect(seriesWithLabels(list, ['old', 'none'])).toEqual([list[0]]);
  });

  test('labels on at least two series, sorted', () => {
    expect(sharedLabels(list)).toEqual(['b', 'left']);
    expect(sharedLabels([list[0], list[0]])).toEqual(['b', 'left', 'old']);
    expect(sharedLabels([])).toEqual([]);
  });
});
