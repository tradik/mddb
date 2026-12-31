// Made-up `overTime` blocks of the report for the spine, the aorta and the trunk.
import { errorOf } from './report-env';

const measure = (name, value, unit, patch = {}) => ({ name, value, unit, ...patch });
const difference = (name, value, unit, patch = {}) => ({ name, unit, difference: { value, uncertainty: errorOf(2) }, ...patch });
const change = (fromDate, toDate, differences, patch = {}) => ({ from: `scan of ${fromDate}`, to: `scan of ${toDate}`, fromDate, toDate, differences, flagged: [], limits: [], ...patch });
const notMeasured = (studyDate, seriesKey) => ({ studyDate, when: 'about 12 months before this scan', measures: [], notMeasured: 'not measured', seriesKey });
const NO_TREND = { trends: [], trendNote: 'A trend needs values from at least 3 dates; there are 2.' };

const aortaAt = (max) => [measure('aortaMaxMm', max, 'mm', { at: max > 32 ? 'abdominal aorta, L3' : 'thoracic aorta', uncertainty: errorOf(1.5) }), measure('aortaPartMaxMm', max - 4, 'mm', { at: 'thoracic aorta', uncertainty: errorOf(1.5) })];
export const aortaOverTime = {
  dates: [
    { studyDate: '2023-01-10', when: 'about 2 years before this scan', measures: aortaAt(31), seriesKey: 'dicom/s0/a' }, notMeasured('2025-01-10', 'dicom/s1/a'), notMeasured('2025-02-10'),
    { studyDate: '2025-07-09', when: 'this scan', measures: aortaAt(34), seriesKey: 'dicom/s2/a' },
  ],
  changes: [change('2023-01-10', '2025-07-09', [difference('aortaMaxMm', 1.2, 'mm', { beyondMeasurementError: false, perYear: { value: 0.5, uncertainty: errorOf(0.8) } }), difference('aortaPartMaxMm', 1, 'mm', { at: 'thoracic aorta' })])],
  ...NO_TREND,
};

const levels = (l1, l12) => [measure('vertebraHeightFrontMm', l1, 'mm', { at: 'L1' }), measure('vertebraHeightFrontMm', l12, 'mm', { at: 'T12' }), measure('discHeightMiddleMm', 8, 'mm', { at: 'L1/L2' })];
const [FIRST, SECOND, THIRD] = ['2023-01-10', '2025-01-10', '2025-07-09'];
const heights = [difference('vertebraHeightFrontMm', -6, 'mm', { at: 'L1', flagged: true }), difference('vertebraHeightFrontMm', 0, 'mm', { at: 'T12' })];
export const spineOverTime = {
  dates: [
    { studyDate: FIRST, when: 'about 2 years before this scan', measures: levels(27, 25) }, { studyDate: SECOND, when: 'about 6 months before this scan', measures: levels(26, 25), limits: ['The slices are thick.'] },
    { studyDate: THIRD, when: 'this scan', measures: [...levels(21, 25), measure('canalDepthMm', 15, 'mm', { at: 'L3' })], toReview: ['L1: The body is low. Height of the vertebral body: 21 mm, limit 22.'] },
  ],
  changes: [change(FIRST, SECOND, heights), change(SECOND, THIRD, [], { limits: ['The two dates are not compared.'] }), change(FIRST, THIRD, heights, { overall: true })],
  trends: [{ name: 'vertebraHeightFrontMm', at: 'L1', unit: 'mm/year', points: 3, slopePerYear: -2, standardError: 0.4, ci95: { low: -3, high: -1 } }, { name: 'vertebraHeightFrontMm', at: 'T12', unit: 'mm/year', points: 3, slopePerYear: 0, standardError: 0.1, ci95: { low: -1, high: 1 } }],
};

const area = (name, value) => measure(name, value, 'cm2', { uncertainty: { plusMinus: 5, interval: { low: value - 3, high: value + 5 }, basis: [] } });
const trunk = (value) => [area('subcutaneousFatCm2', value), area('visceralFatCm2', value / 2), area('muscleCm2', 120), measure('circumferenceMm', 900, 'mm')];
/** Dates that were left out carry words alone. */
export const bodyOverTime = {
  dates: [{ studyDate: FIRST, when: 'x', measures: trunk(130) }, { when: 'at an unknown date', measures: trunk(140) }, { studyDate: THIRD, when: 'this scan', measures: trunk(180) }],
  changes: [change(FIRST, THIRD, [difference('subcutaneousFatCm2', 50, 'cm2')]), change(FIRST, THIRD, [], { from: 'other' })], ...NO_TREND,
};
