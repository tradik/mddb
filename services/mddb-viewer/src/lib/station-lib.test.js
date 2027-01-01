// The small pure parts of the station, at the edges its screens do not reach.
import { describe, expect, test, vi } from 'vitest';
import { alignVolumes, NO_NUDGE } from './alignment';
import { decisionText, rankedAreas } from './areas';
import { levelsOfValues } from './registered-region';
import { registrationText } from './registration';
import { organHistories, sortedHistories } from './changes';
import { focusFacts, focusRows, followedFocus } from './dense-foci';
import { batchesOf } from './dicom-files';
import { languageName } from './explanations';
import { paintDifference } from './difference';
import { boxAround } from './grow-organ';
import { mergedAnswer, summaryOf } from './import-summary';
import { STORED, gridFor } from './region';
import { paintLevels } from './region-planes';
import { lengthText, scaleBar } from './scale-bar';
import { pause, whenFree } from './when-free';
import { presetsFor } from './window-presets';

test('volumes without a known spacing are laid over each other voxel by voxel', () => {
  const volume = { spacing: {}, size: { slice: 4, row: 4, column: 4 } };
  const middle = { slice: 2, row: 2, column: 2 };
  const { toSecond, toFirst } = alignVolumes(volume, volume, { from: middle, to: middle }, { ...NO_NUDGE, left: 1 });
  expect(toSecond(middle)).toEqual({ slice: 2, row: 2, column: 1 });
  expect(toFirst({ slice: 2, row: 2, column: 1 })).toEqual(middle);
});

test('areas and foci in the order to look at them', () => {
  const [far, near] = [{ z: -9 }, { z: 2 }];
  const focus = (volumeMm3, suggestion) => ({ kind: 'focus', volumeMm3, suggestion });
  const [large, small, stone] = [focus(20, 'undetermined'), focus(10, 'vesselCalcification'), focus(5, 'possibleStone')];
  expect(rankedAreas([near, small, far, stone, large])).toEqual([stone, large, small, far, near]);
});

test('a decision this app does not know keeps its stored word', () => {
  expect(decisionText({ kind: 'focus' }, 'reviewed')).toBe('reviewed');
});

test('how well a date fits is said in one line', () => {
  const fit = { meanMm: 1.04, p95Mm: 2.5, rotationDegrees: 3 };
  expect(registrationText({ status: 'identity' })).toBe('the frame of the others');
  expect(registrationText({ status: 'registered', ...fit })).toBe('outlines 1 mm apart on average, 95 % within 2.5 mm, turned by 3°');
  expect(registrationText({ status: 'unreliable', ...fit })).toMatch(/^the fit is not reliable: outlines/);
  expect(registrationText({ status: 'unreliable' })).toBe('the fit is not reliable');
});

test('organs without volumes stay in the list of changes', () => {
  const series = (studyDate) => ({ studyDate, masks: ['a', 'b'].map((label) => ({ label })) });
  expect(sortedHistories(organHistories([series('2025-01-01'), series('2025-02-01')]), 10).map(({ volume }) => volume)).toEqual([null, null]);
});

describe('dense foci', () => {
  test('facts the server did not give are left open', () => {
    expect(focusFacts({ volumeMm3: 20 })).toEqual(['–, highest –', 'mean –, 20 mm³']);
    expect(focusFacts({ position: { region: 'hilum', third: 'lower' }, maxDiameterMm: 5, maxHu: 900 })[0]).toBe('at the hilum, lower third, 5 mm, highest 900 HU');
    expect(followedFocus({ centreMm: [0, 0, 0] }, [{ centreMm: [5, 0, 0], dates: [1] }])).toEqual({ dates: [], stoneHistory: undefined });
    expect(focusRows({ dates: [{ studyDate: '2025-01-01', state: 'moved', displacementMm: 2.44 }] })).toEqual([{ date: '2025-01-01', state: 'moved', size: '–', density: '–', shift: '2.4 mm' }]);
  });
});

test('large imports go in several requests', () => {
  const files = [500, 200, 200].map((mib) => ({ size: mib * 1024 * 1024 }));
  expect(batchesOf(files).map((batch) => batch.length)).toEqual([2, 1]);
});

test('the parts of a series are counted once, and answers may leave lists out', () => {
  const part = (sliceCount) => ({ studies: [{ key: 's', series: [{ key: 'a', sliceCount, hasPixels: true, importState: 'complete' }] }], skipped: 1 });
  const merged = mergedAnswer([part(10), part(20), {}]);
  expect(merged).toMatchObject({ skipped: 2, problems: [] });
  expect(summaryOf(merged).best.sliceCount).toBe(20);
  expect(summaryOf({ series: [{ key: 'x' }], problems: [] }).others[0].why).toBe('the server gave no reason');
});

test('the map of differences: denser, less dense, and what the other image does not cover', () => {
  const first = Uint8ClampedArray.from([100, 0, 0, 255, 100, 0, 0, 255, 100, 0, 0, 255, 100, 0, 0, 255]);
  const second = Uint8ClampedArray.from([200, 0, 0, 255, 20, 0, 0, 255, 105, 0, 0, 255, 200, 0, 0, 0]);
  expect(paintDifference(first, second, { width: 255, threshold: 20 })).toBeCloseTo(2 / 3);
  expect([...second.slice(0, 3), ...second.slice(4, 7)]).toEqual([255, 145, 0, 41, 182, 246]);
  expect([second[11], second[15]]).toEqual([0, 0]);
  expect(paintDifference(first, second.map(() => 0), { width: 255, threshold: 20 })).toBe(0);
});

test('a box around points stays inside the volume, with or without a spacing', () => {
  expect(boxAround([{ slice: 1, row: 5, column: 9 }], 2, { size: { slice: 10, row: 10, column: 10 }, spacing: { slice: 1, row: 1 } })).toEqual({ slice: { start: 0, end: 4 }, row: { start: 3, end: 8 }, column: { start: 7, end: 10 } });
});

test('a long organ is kept in steps of 2 mm', () => {
  expect(gridFor([{ sizeMm: [40, 40, 50] }]).step).toBe(1);
  expect(gridFor([{ sizeMm: [200, 100, 150] }])).toMatchObject({ step: 2, origin: [-116, -66, -90] });
});

test('values in HU become the levels of the window', () => {
  expect([...levelsOfValues(Int16Array.from([-1024, 50, 3000]), STORED)]).toEqual([0, 128, 255]);
});

test('grey levels keep their value in another window', () => {
  const pixels = new Uint8ClampedArray(8);
  paintLevels(pixels, Uint8Array.from([0, 255]), STORED, { center: 50, width: 512 });
  expect([...pixels]).toEqual([0, 0, 0, 255, 255, 255, 255, 255]);
});

test('the scale bar takes the longest round length that fits', () => {
  expect(scaleBar(2, 100)).toEqual({ mm: 50, pixels: 100 });
  expect(scaleBar(200, 100)).toBeNull();
  expect([5, 20].map(lengthText)).toEqual(['5 mm', '2 cm']);
});

test('the presets of an X-ray change its contrast', () => {
  expect(presetsFor({ modality: 'DX' }, { center: 100, width: 200 }).map(({ width }) => width)).toEqual([undefined, 120, 320]);
  expect(presetsFor({ modality: 'DX' }, undefined)).toHaveLength(1);
});

describe('a busy server', () => {
  const busy = (patch) => Object.assign(new Error('busy'), { status: 503, ...patch });

  test('is asked again after the time it names, a few times', async () => {
    vi.useFakeTimers();
    const ask = vi.fn().mockRejectedValueOnce(busy({ retryAfter: 3 })).mockRejectedValueOnce(Object.assign(new Error('x'), { cause: busy() })).mockResolvedValue('done');
    const answer = whenFree(ask);
    await vi.advanceTimersByTimeAsync(5000);
    expect(await answer).toBe('done');
    const never = expect(whenFree(() => Promise.reject(busy()))).rejects.toThrow('busy');
    await vi.advanceTimersByTimeAsync(60_000);
    await never;
    vi.useRealTimers();
  });

  test('is not waited for once the work is stopped', async () => {
    const controller = new AbortController();
    const waiting = expect(pause(60, controller.signal)).rejects.toThrow('stop');
    controller.abort(new Error('stop'));
    await waiting;
  });
});

test('a language the browser has no name for keeps its code', () => {
  expect(languageName('de')).toBe('Deutsch');
  vi.spyOn(Intl.DisplayNames.prototype, 'of').mockReturnValue(undefined);
  expect(languageName('de')).toBe('de');
});
