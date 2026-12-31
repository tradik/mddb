// The parts of the view over time that need no screen.
import { describe, expect, test } from 'vitest';
import { valuesNear, nearText } from './near-values';
import { fitText, placementText } from './registration';
import { distanceMm, mmOf, voxelOf } from './series-place';
import { beforeNewest, findingTitle, historyText } from './time-target';

test('voxels and millimetres of a series lead to each other', () => {
  const axes = { slice: { patient: 2, sign: 1 }, row: { patient: 1, sign: 1 }, column: { patient: 0, sign: -1 } };
  const box = { centre: { slice: 10, row: 20, column: 30 }, centreMm: [5, -5, 100], volume: { axes, spacing: { slice: 2, row: 0.5, column: 0.5 } } };
  const voxel = { slice: 12, row: 24, column: 28 };
  expect(mmOf(box, voxel)).toEqual([6, -3, 104]);
  expect(voxelOf(box, [6, -3, 104])).toEqual(voxel);
});

test('a place inside a surface has no distance to it', () => {
  // A tetrahedron with corners at 0 and at 100 mm along each axis.
  const mesh = { positions: new Float32Array([0, 0, 0, 0.1, 0, 0, 0, 0.1, 0, 0, 0, 0.1]), indices: new Uint32Array([0, 2, 1, 0, 1, 3, 0, 3, 2, 1, 2, 3]) };
  expect(distanceMm(mesh, [20, 20, 20])).toBe(0);
  expect(distanceMm(mesh, [-30, 0, 0])).toBeCloseTo(30, 1);
  expect(distanceMm(mesh, [90, 90, 90])).toBeGreaterThan(100);
});

describe('values around a point', () => {
  const grid = { step: 1, size: [21, 21, 21], origin: [-10, -10, -10] };
  const stored = { center: 50, width: 510 };
  const at = (x, y, z) => x + 21 * (y + 21 * z);

  test('come from the values of the server where there are any', () => {
    const values = new Int16Array(21 ** 3).fill(30);
    values[at(12, 10, 10)] = 900;
    values[at(17, 10, 10)] = 2000; // 7 mm away
    const { mean, highest, isCut } = valuesNear({ values, stored }, grid, [0, 0, 0]);
    expect([Math.round(mean), highest, isCut]).toEqual([32, 900, false]);
    expect(nearText({ values, stored }, grid, [-10, -10, -10])).toBe('Within 5 mm: mean 30, highest 30 HU');
  });

  test('and else from the grey levels, which end at the window', () => {
    const cube = new Uint8Array(21 ** 3).fill(120);
    expect(nearText({ cube, stored }, grid, [0, 0, 0])).toBe('Within 5 mm: mean 35, highest 35 HU');
    cube[at(10, 10, 10)] = 255;
    expect(nearText({ cube, stored }, grid, [0, 0, 0])).toMatch(/highest over 305 HU$/);
  });
});

test('how long before the newest date a study was', () => {
  expect(['2025-07-09', '2025-07-01', '2025-07-08', '2024-07-09', '2021-08-20', '2025-06-09'].map((date) => beforeNewest(date, '2025-07-09')))
    .toEqual(['the newest', '8 days earlier', '1 day earlier', '1 year earlier', '3 years 11 months earlier', '1 month earlier']);
});

test('how a date was placed', () => {
  const fit = { status: 'registered', meanMm: 1.24, p95Mm: 3, rotationDegrees: 4 };
  expect(placementText({ by: 'itself' }, 'Liver')).toBeNull();
  expect(placementText({ by: 'outline', registration: { status: 'identity' } }, 'Liver')).toBeNull();
  expect(placementText({ by: 'outline', registration: fit }, 'Liver')).toBe('Registered: outlines 1.2 mm apart on average, 95 % within 3 mm, turned by 4°.');
  expect(placementText({ by: 'organ', guide: 'Spleen', registration: { status: 'registered' } }, 'Liver')).toBe('Placed by the spleen, not turned.');
  expect(placementText({ by: 'middle', guide: 'Spleen', why: 'cut' }, 'Liver')).toBe('The scans hold different parts of the liver. Placed by the middle of the spleen, not turned.');
  expect(fitText({ by: 'outline', registration: { status: 'registered' } })).toBe('registered');
  expect(fitText({ by: 'organ', guide: 'Spleen', registration: fit })).toBe('by the spleen, fit 1.2 mm');
});

describe('a finding', () => {
  const area = { kind: 'focus', suggestion: 'possibleStone', label: 'Left kidney', date: '2025-07-09' };
  const say = (entry, date = { key: 'b', date: '2025-07-09' }) => historyText({ ...area, dates: [entry] }, date);

  test('has a title', () => {
    expect(findingTitle(area)).toBe('Possible stone, Left kidney, 2025-07-09');
    expect(findingTitle({ ...area, kind: 'area' })).toBe('Suspicious area, Left kidney, 2025-07-09');
  });

  test('has a state on every date the server knows', () => {
    expect(historyText(undefined, {})).toBeNull();
    expect(historyText({ kind: 'area' }, {})).toBeNull();
    expect(say({ seriesKey: 'a', state: 'present' })).toBeNull();
    expect(say({ seriesKey: 'b', state: 'notAssessed', reason: 'contrast medium' })).toBe('Possible stone: not assessed, contrast medium');
    expect(say({ seriesKey: 'b', state: 'absent', classification: 'notRaised' })).toBe('Possible stone: not seen, not raised');
    expect(say({ studyDate: '2025-07-09', state: 'present' })).toBe('Possible stone: seen');
    expect(say({ seriesKey: 'b', state: 'present', focus: { maxDiameterMm: 3.24, maxHu: 700, suggestion: 'undetermined' } })).toBe('Dense focus: seen, 3.2 mm, highest 700 HU');
  });
});
