// The numbers and places of the measured spine, aorta and trunk, without a screen.
import { describe, expect, test, vi } from 'vitest';
import mddbClient from '@panel/lib/mddb-client';
import { aortaComparison, aortaOf, bodyOf, placeAt, spineComparison, spineOf } from '../../test/systems-env';
import { errorOf } from '../../test/report-env';
import { aortaChanges, aortaMatchText, aortaSummary, diameterChart, nearestStation, stationFacts } from './aorta';
import { bodyNotes, profileChart } from './body';
import { amountText } from './measured-value';
import { crossSection, outlineIn, sidesOf } from './cross-section';
import { fetchVolume } from './organ-box';
import { fillCube } from './region';
import { placementText, fitText } from './registration';
import { systemLines } from './results-systems';
import { labelNote, levelChanges, spineMatchText } from './spine';
import { carriedAlong, mmBeside, nearestLevel, placeBySpine, vertebraAt } from './spine-guide';
import { spineMarks } from './spine-marks';
import { mergedMesh, systemOfMask, withSystemMasks } from './system-masks';
import { reviewsOf } from './system-reviews';
import { measurementText } from './systems';
import { fillTissue } from './tissue';
import { vesselMarks } from './vessel-marks';

vi.mock('./organ-box', async (original) => ({ ...(await original()), fetchVolume: vi.fn() }));
vi.mock('./region', async (original) => ({ ...(await original()), fillCube: vi.fn() }));

const axes = { slice: { patient: 2, sign: 1 }, row: { patient: 1, sign: 1 }, column: { patient: 0, sign: 1 } };
const volume = { axes, spacing: { slice: 1, row: 0.8, column: 0.8 } };
const near = (...values) => values.map((value) => expect.closeTo(value, 9));
const at = (slice, row = 60, column = 100) => placeAt(slice, row, column).mm;

describe('the spine on an image', () => {
  test('has plates and a line where the image runs along it, else a label', () => {
    const sagittal = spineMarks(spineOf(), 'sagittal', 100);
    expect(sagittal.plates).toHaveLength(6);
    expect(sagittal.plates[0]).toMatchObject({ from: { row: 55 }, to: { row: 65 } });
    expect(sagittal.labels.map(({ label, isMarked }) => [label, isMarked])).toEqual([['L1', true], ['L2', false], ['L3', false]]);
    expect(spineMarks(spineOf(), 'coronal', 60).plates[0]).toMatchObject({ from: { column: 110 }, to: { column: 90 } });
    expect(spineMarks(spineOf(), 'axial', 40)).toMatchObject({ centreline: [], plates: [], labels: [{ label: 'L2' }] });
    expect(spineMarks(spineOf(), 'sagittal', 5)).toEqual({ centreline: [], plates: [], labels: [] });
  });

  test('names what it does not know as the server does', () => {
    expect(labelNote({ labelsCertain: true, labelBasis: 'ribs' })).toMatch(/^The levels are counted from the lowest ribs\./);
    expect(spineMatchText({ matchedBy: 'other' })).toBe('The levels of both dates were matched by other.');
    expect(measurementText('somethingNew')).toBe('somethingNew');
    expect(levelChanges({ levels: [{ kind: 'vertebra', label: 'L1', changes: [] }] })).toEqual([]);
    expect(systemLines({ id: 'spine', data: spineOf() })).toContain('L1: front (mm) 28, middle (mm) 27.5, back (mm) 28.2, front/back 0.99, middle/edges 0.98, against others 1.01, density (HU) 170, canal (mm) 16.');
  });
});

describe('the aorta on an image', () => {
  test('is an outline where it runs through the image and two walls where it runs along', () => {
    const axial = vesselMarks(aortaOf(), volume, 'axial', 40);
    expect(axial.outlines.map(({ id, isClear }) => [id, isClear])).toEqual([[5, true]]);
    expect(axial.walls).toEqual([]);
    const sagittal = vesselMarks(aortaOf(), volume, 'sagittal', 100.1);
    expect(sagittal.outlines).toEqual([]);
    expect(sagittal.walls).toHaveLength(18);
    expect(sagittal.walls.filter(({ isClear }) => !isClear)).toHaveLength(4);
    expect(sagittal.walls[0].points[0].row).toBeLessThan(sagittal.walls[1].points[0].row);
    expect(vesselMarks(aortaOf(), volume, 'coronal', 45.1).centreline).toHaveLength(9);
    expect(vesselMarks(aortaOf(), volume, 'coronal', 5)).toEqual({ centreline: [], walls: [], outlines: [] });
  });

  test('keeps each wall on its side where the vessel turns, and nothing where a series lies at an angle', () => {
    const [first, second] = aortaOf().stations;
    const turned = { ...second, outline: second.outline.map(([x, y, z]) => [x, y + 100, z]) };
    expect(vesselMarks({ stations: [first, turned] }, volume, 'sagittal', 100.1).walls).toHaveLength(2);
    expect(vesselMarks(aortaOf(), { ...volume, axes: null }, 'axial', 40)).toEqual({ centreline: [], walls: [], outlines: [] });
  });

  test('pairs the walls that lie closer together', () => {
    const outline = (a, b) => [[a, 99], [a, 101], [b, 101], [b, 99]].map(([[slice, row], column]) => placeAt(slice, row, column).mm);
    const [first] = aortaOf().stations;
    const stations = [{ ...first, direction: [0, 1, 0], outline: outline([60, 10], [50, 11]) }, { ...first, index: 1, direction: [0, 1, 0], outline: outline([50, 12], [60, 13]) }];
    const { walls } = vesselMarks({ stations }, volume, 'sagittal', 100);
    expect(walls.map(({ points }) => points.map(({ slice }) => Math.round(slice)))).toEqual([[60, 60], [50, 50]]);
  });

  test('says what is only estimated', () => {
    const [, , , , , , , hidden] = aortaOf().stations;
    expect(stationFacts({ ...hidden, upperLimitMm: null })[2]).toMatch(/so the outline is an estimate$/);
    expect(aortaSummary(aortaOf({ bifurcation: { certain: false, distanceMm: 54 } })).find(([name]) => name.startsWith('Division'))[1]).toBe('estimated from the diameter, 54 mm along the vessel');
  });

  test('the chart has the limit of each part, and the nearest cross-section follows the crosshair', () => {
    const { bands, limits } = diameterChart(aortaOf());
    expect(bands).toEqual([{ zone: 'thoracic', name: 'thoracic part', start: 0, end: 18 }, { zone: 'abdominal', name: 'abdominal part', start: 18, end: 36 }, { zone: '', name: 'part not known', start: 36, end: 54 }]);
    expect(limits.map(({ y }) => y)).toEqual([40, 30, 30]);
    expect(nearestStation(aortaOf().stations, { slice: 41, row: 45, column: 100 }).index).toBe(5);
  });

  test('changes without calcium or a known way of matching', () => {
    expect(aortaChanges(aortaComparison({ calcium: null })).whole).toHaveLength(1);
    expect(aortaMatchText({ matchedBy: 'other', shiftUncertainty: errorOf(3) })).toBe('Places along the vessel were matched by other, to about 3 mm.');
  });

  test('a cross-section lies as an axial image where the vessel runs down', () => {
    expect(sidesOf([0, 0, -1])).toEqual({ right: near(1, 0, 0), down: near(0, 1, 0) });
    expect(sidesOf([0, 0, 1]).down[1]).toBeCloseTo(1);
    expect(sidesOf([0, 1, 0]).down[2]).toBeCloseTo(-1);
    expect(sidesOf([0, -1, 0]).down[2]).toBeCloseTo(-1);
    expect(sidesOf([1, 0, 0]).right).toEqual(near(0, 1, 0));
    const [{ x, y }] = outlineIn(aortaOf().stations[0]);
    expect([x, y]).toEqual([expect.closeTo(34.5), expect.closeTo(23.5)]);
  });

  test('and is cut from the slices around it', async () => {
    fillCube.mockImplementation(async (cube, { grid }) => { for (let i = 0; i < cube.length; i += 1) cube[i] = 2 * (i % grid.size[0]); });
    const { levels, side } = await crossSection({ collection: 'c', series: {}, volume, station: aortaOf().stations[0] });
    expect(side).toBe(47);
    expect([levels[0], levels[1], levels[side]]).toEqual([2, 4, 2]);
  });
});

test('a place to review keeps an unknown part of the vessel out of its name', () => {
  const [, , calcium] = reviewsOf('aorta', { key: 's', studyDate: '2025-01-01' }, aortaOf());
  expect(calcium).toMatchObject({ label: 'common iliac artery', isWithinError: true, centre: { slice: 12 } });
  expect(reviewsOf('spine', { key: 's' }, { levelsToReview: undefined })).toEqual([]);
});

describe('the trunk', () => {
  test('values without a number, and where they come from', () => {
    expect(amountText(null, 'HU')).toBe('–');
    expect(amountText({ value: 0.7, lowerBound: true }, '')).toBe('at least 0.7');
    expect(bodyNotes(bodyOf({ reference: { ...bodyOf().reference, levelCertain: false, basis: 'iliacCrest' } }))[0]).toMatch(/estimated from the top of the pelvis/);
    expect(profileChart(bodyOf()).bands).toEqual([{ name: 'counted for the volumes', start: 20, end: 50 }]);
    expect(systemLines({ id: 'body', data: bodyOf({ stated: { weightKg: 80 } }) }).at(-1)).toBe('Weight, stated with the scan and not measured: 80 kg.');
  });

  test('a patch takes the tissue whose edge is around it', () => {
    const [width, height] = [9, 9];
    const square = (low, high) => Uint8Array.from({ length: width * height }, (_, i) => {
      const [x, y] = [i % width, Math.floor(i / width)];
      const isIn = x >= low && x <= high && y >= low && y <= high;
      return Number(isIn && (x === low || x === high || y === low || y === high));
    });
    const tissue = fillTissue([square(1, 7), square(3, 5)], width, height);
    const row = (y) => [...tissue.slice(y * width, (y + 1) * width)].join('');
    expect([row(0), row(1), row(2), row(4)]).toEqual(['000000000', '011111110', '011111110', '011222110']);
  });
});

test('stored outlines of a system are kept apart from the organs, and drawn as one', () => {
  const series = withSystemMasks({ masks: [{ key: 'a', method: 'regionGrow' }, { key: 'b', method: 'spineAnalysis' }, { key: 'c', method: 'aortaAnalysis', stale: true }] });
  expect([series.masks.length, series.systemMasks.map(systemOfMask)]).toEqual([1, ['spine']]);
  const mesh = (x) => ({ positions: new Float32Array([x, 0, 0, x, 1, 0]), normals: new Float32Array(6), indices: new Uint32Array([0, 1, 1]), bounds: { min: [x, 0, 0], max: [x, 1, 0] } });
  expect(mergedMesh([mesh(1), mesh(3)])).toMatchObject({ indices: new Uint32Array([0, 1, 1, 2, 3, 3]), bounds: { min: [1, 0, 0], max: [3, 1, 0] } });
});

describe('a place carried by the spine', () => {
  const series = { key: 'a', studyDate: '2025-01-10' };
  const later = { key: 'b', studyDate: '2025-07-09' };
  const pairs = [{ from: placeAt(20, 60, 100), to: placeAt(24, 60, 100) }, { from: placeAt(60, 60, 100), to: placeAt(60, 60, 100) }];

  test('moves with the vertebrae above and below it', () => {
    expect(carriedAlong(pairs, at(40))[2]).toBeCloseTo(at(42)[2]);
    expect(carriedAlong(pairs, at(75))[2]).toBeCloseTo(at(75)[2]);
    expect(carriedAlong(pairs, at(5))[2]).toBeCloseTo(at(9)[2]);
  });

  test('is named by the nearest vertebra, unless the spine is far away', async () => {
    expect(nearestLevel(spineOf(), at(66))).toEqual({ label: 'L1', distanceMm: 0 });
    expect(nearestLevel(spineOf(), at(40, 60, 160))).toEqual({ label: 'L2', distanceMm: 28 });
    expect(nearestLevel(spineOf(), at(40, 60, 400))).toBeNull();
    fetchVolume.mockResolvedValue(volume);
    const request = { collection: 'c', series, spine: spineOf(), voxel: { slice: 40, row: 60, column: 100 } };
    expect(await vertebraAt(request)).toEqual({ label: 'L2', distanceMm: 0, mm: at(40) });
    expect(await vertebraAt({ ...request, spine: undefined })).toBeNull();
    fetchVolume.mockResolvedValue({ axes: null });
    expect(await vertebraAt(request)).toBeNull();
    expect(mmBeside(placeAt(1, 1, 1), { axes: null }, {})).toBeNull();
  });

  test('goes either way in time, and nowhere without common vertebrae', async () => {
    const compare = vi.spyOn(mddbClient, 'compareDicomSpine').mockResolvedValue({ comparison: spineComparison() });
    const signal = new AbortController().signal;
    const there = await placeBySpine({ collection: 'c', from: series, to: later, mm: at(60), volume }, signal);
    expect([there.matchedBy, there.centre.slice]).toEqual(['labels', expect.closeTo(65)]);
    const back = await placeBySpine({ collection: 'c', from: later, to: series, mm: at(65), volume }, signal);
    expect(back.centre.slice).toBeCloseTo(60);
    expect(compare.mock.calls.map(([{ beforeKey }]) => beforeKey)).toEqual(['a', 'a']);
    compare.mockResolvedValue({ comparison: spineComparison({ levels: [] }) });
    expect(await placeBySpine({ collection: 'c', from: series, to: later, mm: at(60), volume }, signal)).toBeNull();
  });

  test('says so', () => {
    expect(fitText({ by: 'spine', matchedBy: 'labels' })).toBe('by the spine');
    expect(placementText({ by: 'spine', matchedBy: 'shape' }, 'Whole scan')).toBe('Placed by the spine, whose levels were matched by their shape, not turned.');
  });
});
