import { describe, expect, test } from 'vitest';
import { errorOf } from '../../test/report-env';
import { bowelOf, wallOf } from '../../test/wall-bowel-env';
import { bowelClass, bowelFacts, bowelReview, coverageTexts, gravityOf, segmentRows, stationText } from './bowel';
import { bowelLook } from './system-masks';
import { heightAt, midlineChart, midlineNotes, voxelAtHeight, wallFacts, wallNotes, wallReview, wallTables } from './wall';
import { wallMarks } from './wall-marks';

const AXES = { slice: { patient: 2, sign: 1 }, row: { patient: 1, sign: 1 }, column: { patient: 0, sign: 1 } };
const VOLUME = { axes: AXES, spacing: { slice: 1, row: 0.8, column: 0.8 } };

test('names the server adds later show as they are', () => {
  const place = { kind: 'newKind', location: 'elsewhere', reasons: [], measurements: {}, confidence: 0.5, checks: [] };
  expect(wallReview(place)).toMatchObject({ name: 'newKind', label: 'elsewhere', slug: 'newKind elsewhere' });
  expect(bowelReview({ ...place, quadrant: 'middle', comparedWith: { measurement: 'x', value: 1, unit: '', basis: '' } })).toMatchObject({ name: 'newKind', label: 'middle, elsewhere' });
  expect(bowelClass('new').name).toBe('Class not clear');
  expect(gravityOf({ gravity: [0, 1, 0], gravityBasis: 'other' }).text).toContain('other');
  expect(bowelLook({ key: 'a/masks/analysis-bowel-segment-4' })).toMatchObject({ label: 'Class not clear', box: undefined });
});

test('what could not be assessed is said with its reason, and a missing value is a dash', () => {
  const off = { assessable: false };
  expect(wallNotes(wallOf({ notAssessed: [{ fromClock: 0, toClock: 1, fromZMm: 0, toZMm: 5 }] }))[1]).toMatch(/^Not looked at from 12:00 to 1:00/);
  expect(wallReview({ ...wallOf().placesToReview[1], measurements: { calibreMm: null } }).facts).toContain('Calibre –');
  expect(coverageTexts(bowelOf())).toHaveLength(2);
  expect(wallNotes(wallOf({ stomaLike: [{}, {}] })).join(' ')).toMatch(/through the wall at 2 places/);
  const section = { alongMm: 12, calibreMm: { value: 20, uncertainty: { low: 18, high: 23 } }, wholeLumen: true, wallMm: null };
  expect(stationText(section)).toBe('12 mm along the part: 20 mm (18 to 23)');
  expect(stationText({ ...section, wholeLumen: false, wallMm: 3 })).toBe('12 mm along the part: 20 mm (18 to 23), not the whole lumen, wall 3 mm');
  const wall = wallOf({ midline: { ...off, reason: 'no muscle shows', profile: [] }, groin: off, hiatus: { assessable: true, aboveMm: { value: 12, unit: 'mm', uncertainty: errorOf(4) }, widthMm: null }, stomaLike: [{}, {}] });
  const [midline, , hiatus] = wallTables(wall);
  expect(midline).toMatchObject({ rows: [], reason: 'Distance between the rectus muscles could not be assessed: no muscle shows.' });
  expect(hiatus.rows.map(({ value }) => value)).toEqual(['12 ± 4 mm', '–']);
  expect(wallFacts(wall)).toContain('Opening of the diaphragm for the oesophagus, gas or fat above it: 12 ± 4 mm.');
  expect(wallFacts(wall).join(' ')).toContain('at 2 places');
  expect(wallTables(wallOf({ midline: { ...wallOf().midline, medianWidthMm: null } }))[0].rows[1].value).toBe('–');
  expect(midlineChart(wall)).toBeNull();
  expect(segmentRows(bowelOf()).map(({ cells }) => cells.at(-1))).toEqual(['2.4 ± 0.5 mm', 'not wide enough', '–']);
  expect(bowelFacts(bowelOf())).toContain('Gas: 120 ± 4 ml.');
});

test('a series at an angle has no heights, and no line where the layer is not near', () => {
  const [wall, tilted] = [wallOf(), { ...VOLUME, axes: null }];
  expect(voxelAtHeight(wall, tilted, -20)).toEqual({});
  expect(heightAt(wall, tilted, { slice: 3 })).toBe(-10);
  expect(voxelAtHeight(wall, VOLUME, -21)).toEqual({ slice: 60 });
  expect(heightAt(wall, VOLUME, { slice: 52 })).toBe(-30);
  expect(wallMarks(wall, tilted, 'axial', 40)).toEqual([]);
  expect(wallMarks(wallOf({ contour: [] }), VOLUME, 'axial', 40)).toEqual([]);
  expect(wallMarks(wall, VOLUME, 'axial', 5)).toEqual([]);
  expect(wallMarks(wall, VOLUME, 'axial', 41).map(({ isClear }) => isClear)).toEqual([false, true, false]);
  expect(wallMarks(wall, VOLUME, 'sagittal', 100.3).map(({ isClear }) => isClear)).toContain(false);
  expect(wallMarks(wall, VOLUME, 'sagittal', 3)).toEqual([]);
});

describe('where the distance of the rectus muscles is largest', () => {
  const amount = (value, error = 6) => ({ value, unit: 'mm', uncertainty: errorOf(error) });
  const location = (patch = {}) => ({ level: 'L2', fromUmbilicusMm: { ...amount(45), certain: true }, fromXiphoidMm: { ...amount(-80), certain: false }, nearCostalMargin: false, costalMarginMm: 42, ...patch });
  const wide = { topZMm: -10, bottomZMm: -35, topLevel: 'L1', bottomLevel: 'L2', lengthMm: amount(25), widestMm: 24, atLeast: false };
  const withMidline = (patch, options = { midlineReferenceMm: 20 }) => wallOf({ midline: { ...wallOf().midline, ...patch }, options });
  const rowsOf = (patch) => wallTables(withMidline(patch))[0].rows.slice(1, 5).map(({ value, from }) => [value, from]);

  test('has its level, its distance from the landmarks and from the ribs', () => {
    expect(rowsOf({ widestLocation: location() })).toEqual([['L2', ''], ['45 ± 6 mm above', ''], ['80 ± 6 mm below', 'the place of the lower end of the breastbone is doubtful'], ['42 mm away', 'cartilage without calcium does not show']]);
    const unknown = location({ level: '', levelUnknown: 'the spine is not in view.', fromUmbilicusMm: { value: null, reason: 'it does not show.' }, fromXiphoidMm: { value: null }, nearCostalMargin: true, costalMarginMm: 8 });
    expect(rowsOf({ widestLocation: unknown })).toEqual([['not known', 'the spine is not in view'], ['not known', 'it does not show'], ['not known', ''], ['near the ribs, 8 mm away', 'cartilage without calcium does not show']]);
    expect(rowsOf({ widestLocation: location({ level: '', costalMarginMm: null, fromUmbilicusMm: { value: 0, certain: true } }) })).toMatchObject([['not known', ''], ['0 mm above', ''], [expect.any(String), expect.any(String)], ['none seen close by', expect.any(String)]]);
  });

  test('the fixed places and the parts wider than the reference have tables of their own', () => {
    const standardPlaces = [{ fromUmbilicusMm: 30, level: 'L3', widthMm: amount(18, 3), certain: true }, { fromUmbilicusMm: 0, widthMm: amount(16, 3), certain: false }, { fromUmbilicusMm: -20, widthMm: null, reason: 'no edge shows.' }];
    const aboveReference = [wide, { ...wide, topLevel: '', bottomLevel: '', atLeast: true }, { ...wide, bottomLevel: 'L1' }];
    const [, places, parts] = wallTables(withMidline({ standardPlaces, aboveReference }));
    expect(places.rows).toEqual([{ name: '30 mm above the umbilicus, L3', value: '18 ± 3 mm', from: '' }, { name: 'At the umbilicus', value: '16 ± 3 mm', from: 'the place of the umbilicus is doubtful' }, { name: '20 mm below the umbilicus', value: 'not measured', from: 'no edge shows' }]);
    expect(parts.title).toBe('Parts wider than 20 mm');
    expect(parts.rows.map(({ name, value }) => [name, value])).toEqual([['L1 to L2', '25 ± 6 mm long, up to 24 mm wide'], ['Height -10 to -35 mm', 'at least 25 mm long, up to 24 mm wide'], ['L1', '25 ± 6 mm long, up to 24 mm wide']]);
    expect(parts.rows[1].from).toBe('it goes on where the distance does not show');
    expect(wallTables(withMidline({ aboveReference: [{ ...wide, atLeast: true, beyondMeasurementError: true }, { ...wide, beyondMeasurementError: false }] }))[1].rows.map(({ from }) => from)).toEqual(['it goes on where the distance does not show; listed for review', 'above the reference by no more than the measurement error']);
    expect(midlineNotes(withMidline({ aboveReference: [{ ...wide, beyondMeasurementError: true }] }))[0]).toMatch(/is listed for review\.$/);
    expect(midlineNotes(withMidline({ standardPlaces, aboveReference }))).toEqual([expect.stringMatching(/^20 mm is how the guideline .* lists nothing for review\.$/), expect.stringMatching(/a convention for measuring .* no norm\.$/)]);
    expect(midlineNotes(withMidline({}, { midlineReferenceMm: 25 }))).toEqual([expect.stringMatching(/^25 mm is the limit set for this analysis\./)]);
    expect(midlineNotes(withMidline({}, null))).toEqual([]);
    expect(midlineNotes({ midline: { assessable: false }, options: { midlineReferenceMm: 20 } })).toEqual([]);
  });

  test('the chart has the error, the reference and the parts above it', () => {
    const profile = [{ zMm: -10, widthMm: 14, plusMinusMm: 20 }, { zMm: -20, widthMm: 24, plusMinusMm: 3 }, { zMm: -30, widthMm: 22 }];
    const { lines: [{ points }], limits, bands } = midlineChart(withMidline({ profile, aboveReference: [{ ...wide, topZMm: -5, bottomZMm: -90 }] }));
    expect(points.map(({ low, high }) => [low, high])).toEqual([[0, 34], [21, 27], [undefined, undefined]]);
    expect(limits).toEqual([{ start: 0, end: 20, y: 20 }]);
    expect(bands).toEqual([{ name: 'over 20 mm', isMarked: false, start: 0, end: 20 }]);
    const [marked] = midlineChart(withMidline({ profile, aboveReference: [{ ...wide, beyondMeasurementError: true }] })).bands;
    expect(marked).toMatchObject({ name: 'over 20 mm, to review', isMarked: true });
  });
});

test('the chart on the page shows the reference as well', () => {
  expect(midlineChart(wallOf()).limits).toEqual([]);
  expect(midlineChart(wallOf({ options: undefined })).bands).toEqual([]);
});
