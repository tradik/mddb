// Made-up answers with measurement errors, and a report of /v1/dicom/report.
import { denseFocus, focusHistory, liverDensity, unusualRegion } from './review-env';

export const errorOf = (plusMinus, ...basis) => ({ plusMinus, basis: basis.length > 0 ? basis : [{ source: 'voxelSize', plusMinus }] });
const falseMarks = { rate: 0.02, upper95: 0.05, trials: 140, basis: 'places' };

export const measuredFocus = denseFocus({
  uncertainty: { sizeMm: [errorOf(1), errorOf(1), errorOf(1)], maxDiameterMm: errorOf(1.4, { source: 'voxelSize', plusMinus: 1.2 }, { source: 'other', plusMinus: 0.72 }), volumeMm3: errorOf(12), coreHu: { ...errorOf(20), interval: { low: 780, high: 1100 }, bias: 'valueTooLow' } },
  deviation: { zRobust: 21.04, surroundMeanHu: 31, cnr: 40 },
});

const placeOf = (patch) => ({ fromDate: '2025-07-09', centre: { slice: 40, row: 25, column: 50 }, centreMm: [12, -18, -38], radiusMm: 6, peakHu: 78, differenceHu: 45, uncertainty: { peakHu: errorOf(9) }, deviationFromTissue: { zRobust: 4.2 }, expectedFalseMarkRate: falseMarks, ...patch });

/** A focus that shows on the newest date, with a raised density where it would lie before. */
export const raisedHistory = [{
  ...focusHistory[0],
  dates: [
    { studyDate: '2022-01-10', seriesKey: 'dicom/s8/a', state: 'absent', classification: 'notAssessable', reason: 'contrast medium', place: placeOf({ differenceHu: -3, uncertainty: undefined, deviationFromTissue: {}, expectedFalseMarkRate: undefined }) },
    { studyDate: '2023-01-10', seriesKey: 'dicom/s9/a', state: 'present', classification: 'detected', focus: { ...measuredFocus, maxDiameterMm: 4 }, place: placeOf() },
    { studyDate: '2025-01-10', seriesKey: 'dicom/s1/a', state: 'absent', classification: 'raisedDensity', place: placeOf() },
    {
      studyDate: '2025-07-09', seriesKey: 'dicom/s2/a', state: 'present', classification: 'detected', focus: measuredFocus, displacementMm: 1, uncertainty: { displacementMm: errorOf(2) }, place: placeOf(),
      change: { fromDate: '2023-01-10', maxDiameterDifferenceMm: 1.2, volumeDifferenceMm3: 30, coreDifferenceHu: 5, uncertainty: { maxDiameterDifferenceMm: errorOf(2), volumeDifferenceMm3: errorOf(17), coreDifferenceHu: errorOf(29) }, beyondMeasurementError: { maxDiameterDifferenceMm: false, volumeDifferenceMm3: true } },
    },
  ],
}];

export const measuredRegion = unusualRegion({ percentiles: [{ set: 'prior', percentile: 99.2, of: 1340 }], deviation: { zRobust: 3 } });
export const measuredSets = [
  { name: 'prior', referenceSize: 1340, insufficientReference: false, masks: [], expectedFalseMarkRate: falseMarks },
  { name: 'reference', referenceSize: 300, insufficientReference: false, masks: [], demographics: { filter: 'sexAndAgeBand', leftOut: 2, unknown: 1 } },
];

export const measuredLiver = liverDensity({ uncertainty: { meanHu: errorOf(1.5), liverMinusSpleenHu: errorOf(2.5), liverToSpleenRatio: errorOf(0.05) } });

const volume = { name: 'volumeMl', value: 160.2, unit: 'ml', uncertainty: errorOf(5.9, { source: 'voxelSize', plusMinus: 5.2 }, { source: 'threshold', plusMinus: 2.8 }) };
const none = { dates: [], changes: [], trends: [], trendNote: 'There are too few dates.' };
const value = (number, plusMinus) => ({ value: number, uncertainty: errorOf(plusMinus) });
const finding = (id, patch = {}) => ({ id, organ: 'left kidney', kind: 'denseFocus', meaning: 'possible stone', measures: [volume], ...patch });

export const reportOf = (patch = {}) => ({
  schemaVersion: 1, software: 'mddbd', deidentified: false, study: { key: 'dicom/s2' },
  series: [{ ref: 'series1', contrastStated: 'no', contrastSeen: false, measures: [{ name: 'tubeVoltageKv', value: 120, unit: 'kV' }] }],
  organs: [
    {
      organ: 'left kidney', seriesRef: 'series1', notes: ['Outlined by the server.'], measures: [volume, { name: 'meanHu', value: 32, unit: 'HU', ci95: { low: 31, high: 33 }, comparedWith: { name: 'minMeanHu', value: 40 } }, { name: 'surfaceMm2', value: 9000, unit: 'mm2' }, { name: 'volumeMm3', value: 50, unit: 'mm3' }],
      overTime: {
        dates: [{ studyDate: '2025-01-10', when: 'about 6 months before this scan', measures: [volume] }],
        changes: [
          { from: 'a', to: 'b', fromDate: '2025-01-10', toDate: '2025-07-09', limits: ['The tube voltage differs.'], flagged: [], differences: [
            { name: 'volumeMl', unit: 'ml', difference: value(-3, 8), beyondMeasurementError: false, percent: value(-1.8, 5), perYear: value(-6, 16) }, { name: 'meanHu', unit: 'HU', difference: value(20, 5), beyondMeasurementError: true },
          ] },
          { from: 'earlier', to: 'this scan', limits: [], flagged: [], differences: [] },
        ],
        trends: [{ name: 'volumeMl', unit: 'ml/year', points: 3, slopePerYear: -2, standardError: 1.1, ci95: { low: -16, high: 12 } }],
      },
    },
  ],
  notReviewed: [{ organ: 'spleen', reason: 'the outline is out of date' }],
  kidneyAsymmetry: [{ name: 'volumeRatio', value: 1.02 }, { name: 'p95Hu', value: 60, unit: 'HU' }],
  findings: {
    confirmed: [finding('F1', { place: { words: 'middle third' }, reasons: ['Lies in the collecting system.'], overTime: { ...none, dates: [{ when: 'about 6 months before this scan', classification: 'raisedDensity', reason: 'Seen later.', measures: [], expectedFalseMarkRate: falseMarks }] } })],
    unconfirmed: [finding('F2', { kind: 'unusualRegion', percentiles: [{ set: 'self', percentile: 99, of: 300 }] })], rejected: [], seenBeforeOnly: [finding('F3', { organ: undefined })],
  },
  referenceSets: [
    { organ: 'left kidney', set: 'self', referenceSize: 300, insufficientReference: false, expectedFalseMarkRate: falseMarks }, { organ: 'left kidney', set: 'prior', referenceSize: 300, insufficientReference: false },
    { organ: 'left kidney', set: 'reference', referenceSize: 0, insufficientReference: true, reason: 'no collection' }, { organ: 'left kidney', set: 'contralateral', referenceSize: 0, insufficientReference: true },
  ],
  glossary: [{ term: 'volumeMl', meaning: 'Volume of the voxels inside the outline.' }, { term: 'meanHu', meaning: 'Mean density.' }, { term: 'cv', meaning: 'Spread.' }], limits: ['Only organs with a mask are measured.'], disclaimer: 'Decision support for a clinician.', ...patch,
});
