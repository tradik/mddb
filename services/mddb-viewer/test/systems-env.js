// Made-up answers of /v1/dicom/spine, /aorta and /body and of what compares
// two dates, for the series of station-env: 80 slices 1 mm apart, pixels of
// 0.8 mm.
import { maskOf } from './station-env';
import { errorOf } from './report-env';

export const DISCLAIMER = 'Measurements and marks for a clinician to assess.';
/** A place by its voxel, with the millimetres it has in the scanner. */
export const placeAt = (slice, row, column) => ({ voxel: { slice, row, column }, mm: [(column - 100) * 0.8, (row - 50) * 0.8, slice - 80] });
const boxAt = (slice, row, column, half = 5) => ({
  slices: { start: slice - half, end: slice + half }, rows: { start: row - half, end: row + half }, columns: { start: column - half, end: column + half },
});

const plate = (slice) => ({ front: placeAt(slice, 55, 100), back: placeAt(slice, 65, 100), left: placeAt(slice, 60, 110), right: placeAt(slice, 60, 90) });
const heights = { anteriorMm: 28, middleMm: 27.5, posteriorMm: 28.2 };
const vertebra = (level, label, slice, patch = {}) => ({
  level, label, centre: placeAt(slice, 60, 100), box: boxAt(slice, 60, 100, 8), heights, wedgeRatio: 0.99, biconcavityRatio: 0.98, heightRatio: 1.01, trabecularHu: 170, canalMm: 16, metal: false,
  upperEndplate: plate(slice + 7), lowerEndplate: plate(slice - 7), ...patch,
});
const disc = (upperLevel, label, slice, patch = {}) => ({ upperLevel, label, centre: placeAt(slice, 60, 100), heights: { anteriorMm: 9, middleMm: 8, posteriorMm: 7 }, heightRatio: 0.9, wedgeDegrees: 4, gasMl: 0.2, calciumMl: null, ...patch });

export const spineOf = (patch = {}) => ({
  labelsCertain: true, labelBasis: 'ribsAndSacrum', confidence: 0.71, warnings: ['The slices are thick.'],
  centreline: [placeAt(70, 60, 100), placeAt(10, 60, 100)],
  vertebrae: [vertebra(1, 'L1', 65), vertebra(2, 'L2', 40, { heightRatio: null, trabecularHu: null, metal: true }), vertebra(3, 'L3', 15)],
  discs: [disc(1, 'L1/L2', 53), disc(2, 'L2/L3', 28, { heightRatio: null })],
  alignments: [{ upperLevel: 1, label: 'L1/L2', sagittalMm: 4.2, coronalMm: -0.4 }],
  curvatures: [
    { kind: 'lumbar', from: 'L1', to: 'L3', sagittalDegrees: -31.26, coronalDegrees: 2 },
    { kind: 'other', from: 'L1', to: 'L2', sagittalDegrees: 3, coronalDegrees: 0 },
  ],
  levelsToReview: [
    { kind: 'vertebra', level: 1, label: 'L1', measurement: 'bodyHeight', value: 22.6, unit: 'mm', comparison: 28.6, threshold: 0.8, reason: 'The vertebral body is low.', centre: placeAt(64.6, 60.2, 100), box: boxAt(65, 60, 100) },
    { kind: 'vertebra', level: 1, label: 'L1', measurement: 'wedgeRatio', value: 0.72, unit: 'ratio', comparison: null, threshold: 0.8, reason: 'Lower in front.', centre: placeAt(65, 60, 100), box: boxAt(65, 60, 100) },
    { kind: 'alignment', level: 1, label: 'L1/L2', measurement: 'sagittalOffsetMm', value: 4.2, unit: 'mm', comparison: null, threshold: 3, reason: 'The body above lies in front.', centre: placeAt(53, 60, 100), box: boxAt(53, 60, 100) },
  ],
  ...patch,
});

const ring = ({ mm: [x, y, z] }, half) => Array.from({ length: 24 }, (_, i) => [x + half * Math.cos((i * Math.PI) / 12), y + half * Math.sin((i * Math.PI) / 12), z]);
function zoneAt(index) {
  if (index < 3) return 'thoracic';
  return index < 6 ? 'abdominal' : '';
}
/** A vessel in front of the spine that runs down and widens at one place. */
const station = (index) => {
  const [slice, maxMm] = [70 - index * 6, index === 5 ? 34 : 22];
  const centre = placeAt(slice, 45, 100);
  return {
    index, distanceMm: index * 6, centre, direction: [0, 0, -1], zone: zoneAt(index), level: index === 5 ? 'L2' : '', maxMm, minMm: maxMm - 1, equivalentMm: maxMm - 0.5, areaMm2: 380,
    diameterUncertainty: errorOf(2.1), areaUncertainty: errorOf(70), boundaryClear: index !== 7, clearShare: index === 7 ? 0.3 : 1, upperLimitMm: index === 7 ? 26 : null, outline: ring(centre, maxMm / 2),
    calciumMm3: 24, calciumUncertainty: errorOf(12), calciumHidden: index === 0 ? 0.31 : 0, metal: index === 0,
  };
};
export const aortaOf = (patch = {}) => ({
  contrast: true, confidence: 0.91, warnings: ['Small calcium may not show.'], zonesCertain: true, stations: Array.from({ length: 10 }, (_, index) => station(index)),
  bifurcation: { distanceMm: 54, certain: true },
  summary: {
    lengthMm: 54, lengthUncertainty: errorOf(4), clearMm: 48, maxMm: 34, maxUncertainty: errorOf(2.1), maxStation: 5, maxWideningRatio: 1.58, maxWideningUncertainty: errorOf(0.18), tortuosity: 1.02, tortuosityUncertainty: errorOf(0.02),
    zones: [{ zone: 'thoracic', maxMm: 22, uncertainty: errorOf(2.1) }, { zone: '', maxMm: 22, uncertainty: errorOf(2.1) }],
  },
  calcium: { thresholdHu: 423, volumeMm3: 240, volumeUncertainty: errorOf(120), score: null, scoreUncertainty: null, noScoreReason: 'the scan holds contrast agent' },
  placesToReview: [
    { kind: 'diameter', station: 5, zone: 'abdominal', level: 'L2', measurement: 'maxMm', value: 34, unit: 'mm', comparison: null, threshold: 30, lengthMm: 30, uncertainty: errorOf(2.1), beyondMeasurementError: true, reason: 'The outer diameter reaches the limit.', centre: placeAt(40, 45, 100), box: boxAt(40, 45, 100) },
    { kind: 'widening', station: 5, zone: 'abdominal', level: '', measurement: 'wideningRatio', value: 1.58, unit: 'ratio', comparison: 21.8, threshold: 1.5, lengthMm: 0, uncertainty: errorOf(0.18), beyondMeasurementError: false, reason: 'Wide against the vessel beside it.', centre: placeAt(40, 45, 100), box: boxAt(40, 45, 100) },
    { kind: 'calcium', station: -1, zone: '', level: '', measurement: 'calciumShare', value: 0.6, unit: 'ratio', comparison: null, threshold: 0.5, lengthMm: 0, uncertainty: errorOf(0.12), beyondMeasurementError: false, reason: 'Calcium goes around the wall.', centre: placeAt(12, 45, 110), box: boxAt(12, 45, 110) },
  ],
  options: { maxAbdominalMm: 30, maxThoracicMm: 40 }, ...patch,
});

export const amount = (value, plusMinus, patch = {}) => ({ value, uncertainty: { low: value - plusMinus, high: value + plusMinus, sources: [{ basis: 'the size of a cell', minus: plusMinus, plus: plusMinus }] }, ...patch });
const profileStep = (index) => ({ zMm: -index * 10, subcutaneousFatCm2: 130, visceralFatCm2: 90 + index, muscleCm2: 75, outlineCut: index === 7, counted: index > 1 && index < 6 });
export const bodyOf = (patch = {}) => ({
  reference: {
    level: 'L3', levelCertain: true, basis: 'vertebra', zMm: -40, slice: 40, slabMm: 10,
    slab: {
      subcutaneousFatCm2: amount(130.9, 11), visceralFatCm2: amount(96.8, 6.7), visceralToSubcutaneous: { value: 0.74, uncertainty: { low: 0.7, high: 0.9, sources: [] } }, intermuscularFatCm2: amount(3.4, 2.6),
      muscleCm2: amount(74.9, 12), muscleHu: null, circumferenceMm: amount(679, 3, { lowerBound: true }), anteroposteriorMm: amount(190, 2), transverseMm: amount(240, 2), bodyAreaCm2: amount(358, 3),
    },
  },
  profile: Array.from({ length: 8 }, (_, index) => profileStep(index)), stepMm: 10,
  totals: { bodyMl: amount(8773, 83), subcutaneousFatMl: amount(3218, 260), visceralFatMl: amount(2440, 170) }, position: 'supine', armsBeside: false, outlineCut: false, warnings: [], ...patch,
});

const levelChange = (measurement, change, marked, patch = {}) => ({ measurement, unit: 'mm', before: 28, after: 28 + change, change, changePercent: 5, threshold: 2, marked, ...patch });
export const spineComparison = (patch = {}) => ({
  matchedBy: 'labels', warnings: ['The scans differ.'], levels: [
    { kind: 'vertebra', label: 'L1', centreBefore: placeAt(60, 60, 100), centreAfter: placeAt(65, 60, 100), changes: [levelChange('canalMm', 0, false, { changePercent: null }), levelChange('bodyHeight', -6, true)] },
    { kind: 'vertebra', label: 'L3', centreBefore: placeAt(15, 60, 100), centreAfter: placeAt(15, 60, 100), changes: [levelChange('bodyHeight', 0.1, false)] },
    { kind: 'alignment', label: 'L1/L2', centreBefore: placeAt(50, 60, 100), centreAfter: placeAt(53, 60, 100), changes: [levelChange('sagittalMm', 1, false)] },
    { kind: 'curve', label: 'L1 to L3', changes: [levelChange('sagittalDegrees', 6, true, { unit: 'degrees' })] },
    { kind: 'disc', label: 'L2/L3', centreBefore: placeAt(28, 60, 100), centreAfter: placeAt(28, 60, 100), changes: [] },
  ],
  ...patch,
});

const vesselChange = (measurement, before, after, marked, patch = {}) => ({
  measurement, unit: measurement === 'calciumMm3' ? 'mm³' : 'mm', before, after, change: after - before, uncertainty: errorOf(3), beyondMeasurementError: Math.abs(after - before) > 3, changePercent: null, perYear: { value: after - before, plusMinus: 3, low: after - before - 3, high: after - before + 3 }, marked, ...patch,
});
export const aortaComparison = (patch = {}) => ({
  matchedBy: 'bifurcation', shiftUncertainty: errorOf(9.1), warnings: [], maximum: [vesselChange('maxMm', 22, 34, true)], calcium: vesselChange('calciumMm3', 0, 240, true),
  segments: [
    { zone: 'thoracic', level: '', stationsAfter: [0, 2], centreAfter: placeAt(65, 45, 100), changes: [vesselChange('maxMm', 22, 23, false, { perYear: null })] },
    { zone: 'abdominal', level: 'L2', stationsAfter: [5, 7], centreAfter: placeAt(40, 45, 100), changes: [vesselChange('calciumMm3', 0, 120, true), vesselChange('maxMm', 22, 34, true)] },
  ],
  ...patch,
});

const bodyChange = (measure, before, after, plusMinus, patch = {}) => ({ measure, unit: 'cm²', before: amount(before, 5), after: amount(after, 5), change: after - before, uncertainty: amount(after - before, plusMinus).uncertainty, percent: 10, beyondMeasurementError: Math.abs(after - before) > plusMinus, ...patch });
export const bodyComparison = (patch = {}) => ({
  matchedBy: 'vertebrae', notes: [{ kind: 'fieldOfView', text: 'The scanned fields have different sizes.' }],
  atLevel: [bodyChange('subcutaneousFatCm2', 68, 131, 15), bodyChange('muscleCm2', 75, 74, 17, { percent: null }), bodyChange('visceralFatCm2', 100, 97, 9, { notJudged: 'the scan does not show all of it' })],
  overRange: [bodyChange('bodyMl', 7188, 8773, 110, { unit: 'ml' })], ...patch,
});
export const sideBySide = {
  notes: ['Weight and height are written down with the scan.'],
  rows: [
    { name: 'weight', unit: 'kg', source: 'stated', before: 80, after: 92.5, change: 12.5 }, { name: 'height', unit: 'm', source: 'stated', before: null, after: 1.8, change: null },
    { name: 'bodyMassIndex', unit: 'kg/m²', source: 'calculatedFromStated', before: null, after: null, change: null }, { name: 'muscleCm2', unit: 'cm²', source: 'measured', before: 75, after: 74, change: -1 },
  ],
};

const stored = (n, name, label, method) => maskOf(n, label, { key: `dicom/s${n}/a/masks/analysis-${name}`, method });
/** The outlines the server stores with an analysis. */
export const systemMasks = (n) => [
  stored(n, 'spine-l1', 'Vertebra L1', 'spineAnalysis'), stored(n, 'spine-l2', 'Vertebra L2', 'spineAnalysis'),
  stored(n, 'aorta-vessel', 'Aorta', 'aortaAnalysis'), stored(n, 'aorta-calcium', 'Aortic calcium', 'aortaAnalysis'),
  stored(n, 'body-subcutaneous-fat', 'Subcutaneous fat', 'bodyAnalysis'), stored(n, 'body-visceral-fat', 'Visceral fat', 'bodyAnalysis'), stored(n, 'body-muscle', 'Muscle', 'bodyAnalysis'),
];

const both = ({ collection, beforeKey, afterKey }) => ({ collection, beforeKey, afterKey, beforeDate: '2025-01-10', afterDate: '2025-07-09', disclaimer: DISCLAIMER });
/** A server that measures all three; the spine goes into the other two once it is known. */
export function systemAnswers(patch = {}) {
  const known = new Set();
  return {
    listFeatures: async () => ({ features: [{ name: 'dicom', enabled: true }], dicomSpine: true, dicomAorta: true, dicomBody: true }),
    getDicomSpine: async ({ key }) => { known.add(key); return { spine: spineOf(), disclaimer: DISCLAIMER }; },
    getDicomAorta: async ({ key }) => ({ aorta: aortaOf(), spineUsed: known.has(key), disclaimer: DISCLAIMER }),
    getDicomBody: async ({ key }) => ({ body: bodyOf(), spineUsed: known.has(key), stated: { weightKg: 92.5, heightM: 1.8 }, disclaimer: DISCLAIMER }),
    compareDicomSpine: async (request) => ({ ...both(request), comparison: spineComparison() }),
    compareDicomAorta: async (request) => ({ ...both(request), comparison: aortaComparison() }),
    compareDicomBody: async (request) => ({ ...both(request), comparison: bodyComparison(), sideBySide }),
    ...patch,
  };
}
