// Made-up answers of /v1/dicom/events, /history and /hypotheses for the
// patient of station-env.
import { errorOf } from './report-env';

export const SHOCK_WAVE = {
  key: 'dicom/events/1', revision: 'r1', date: '2025-01-20', kind: 'shockWave', organ: 'leftKidney', side: 'left', clearedConfirmedByImaging: 'unknown', note: 'Session 1', createdBy: 'ann', createdAt: 1700000000,
};
export const SYMPTOM = {
  key: 'dicom/events/2', revision: 'r5', date: '2025-03', kind: 'symptom', organ: 'kidney', side: 'both', finding: 'dicom/s2/a/findings/old', createdBy: 'ann', createdAt: 1700000000, changedBy: 'bob', changedAt: 1700100000,
  versions: [
    { date: '2025-03', kind: 'symptom', side: 'right', createdBy: 'ann', createdAt: 1700000000, changedBy: 'bob', changedAt: 1700050000 },
    { date: '2025', kind: 'laboratory', test: 'uricAcid', value: 6.1, unit: 'mg/dL', createdBy: 'ann', createdAt: 1700000000 },
  ],
};
export const EVENTS = [SHOCK_WAVE, SYMPTOM];

const [FIRST, LAST] = [{ studyRef: 'study1', studyDate: '2025-01-10', seriesKey: 'dicom/s1/a' }, { studyRef: 'study2', studyDate: '2025-07-09', seriesKey: 'dicom/s2/a' }];
const centre = { slice: 40, row: 25, column: 50 };
const analysesOf = (state) => ['spine', 'aorta'].map((analysis) => ({ analysis, state }));
const seriesOf = (key, patch) => ({ key, modality: 'CT', sliceCount: 80, hasPixels: true, analyses: analysesOf('notAnalysed'), ...patch });
const explanations = [{ id: 'residualFragment', name: 'A fragment left by the treatment', value: 0.675, low: 0.37, high: 0.805 }, { id: 'newStone', name: 'A new stone', value: null, low: 0.1, high: 0.4 }];

export const historyOf = (patch = {}) => ({
  studiesTotal: 2, truncated: false,
  entries: [
    { type: 'event', ref: 'event0', date: '2024', datePrecision: 'year', daysFromFirst: 0, event: { key: 'gone', kind: 'laboratory', test: 'urinePh', value: 6, unit: '1' } },
    { type: 'study', ref: 'study1', date: '2025-01-10', daysFromFirst: 375, study: { key: 'dicom/s1', modality: 'CT', bodyPart: 'ABDOMEN', series: [seriesOf('dicom/s1/a', { analyses: analysesOf('measured') }), seriesOf('dicom/s1/thin', { sliceCount: 20 })] } },
    { type: 'event', ref: 'event1', date: '2025-01-20', datePrecision: 'day', daysFromFirst: 385, event: { ...SHOCK_WAVE, findingRef: 'finding1' } },
    { type: 'event', ref: 'event2', date: '2025-03', datePrecision: 'month', daysFromFirst: 425, event: { ...SYMPTOM, findingRef: 'unknown' } },
    { type: 'study', ref: 'study2', date: '2025-07-09', daysFromFirst: 1225, study: { key: 'dicom/s2', series: [seriesOf('dicom/s2/a')] } },
    { type: 'decision', ref: 'decision1', date: '2025-07-09', daysFromFirst: 1225, decision: { key: 'dicom/s2/a/findings/x', status: 'confirmed', decidedBy: 'ann', findingRef: 'finding2', studyRef: 'study2' } },
    { type: 'conclusion', ref: 'conclusion1', date: '2025-07-10', daysFromFirst: 1226, conclusion: { studyRef: 'study2' } },
    { type: 'explanation', ref: 'explanation1', date: '2025-07-11', daysFromFirst: 1227, explanation: { approvedBy: 'ann', studyRef: 'study2' } },
    { type: 'explanation', ref: 'explanation2', explanation: { studyRef: 'study2' } },
    { type: 'calculation', ref: 'calculation1', date: '2025-07-12', daysFromFirst: 1327, calculation: { key: 'dicom/s2/hypotheses/1', studyRef: 'study2', findingRef: 'finding1', organ: 'leftKidney', explanations, outdated: ['events'], statement: 'A calculation.' } },
  ],
  organs: [
    { organ: 'leftKidney', dates: [
      { ...FIRST, state: 'measured', maskKey: 'dicom/s1/a/masks/Left kidney', volumeMl: 159.2, meanHu: 31.5, uncertainty: { volumeMl: errorOf(10), meanHu: errorOf(1) } },
      { ...LAST, state: 'measured', maskKey: 'dicom/s2/a/masks/Left kidney', volumeMl: 90, incomplete: true },
    ] },
    { organ: 'liver', dates: [{ ...LAST, state: 'stale' }] },
  ],
  findings: [
    { ref: 'finding1', kind: 'denseFocus', organ: 'leftKidney', position: { region: 'collectingSystem', third: 'middle' }, maskKeys: ['m1', 'm2'], decisionRefs: [], dates: [
      { ...FIRST, state: 'detected', centre, maxDiameterMm: 3.7, peakHu: 420, uncertainty: { maxDiameterMm: errorOf(1.4), peakHu: errorOf(12) } }, { ...LAST, state: 'raisedDensity', centre, peakHu: 80 },
    ] },
    { ref: 'finding2', kind: 'unusualRegion', organ: 'rightKidney', decisionRefs: ['decision1'], dates: [{ ...LAST, state: 'notAnalysed' }] },
    { ref: 'finding3', kind: 'densityArea', organ: 'liver', dates: [{ ...FIRST, state: 'notAssessable', reason: 'contrast medium', centre, seriesKey: 'dicom/elsewhere' }] },
  ],
  ...patch,
});

const study = (patch = {}) => ({
  citation: { authors: 'Author A', title: 'A made-up study', journal: 'Journal', year: 2001, volume: '1(2)', pages: '3-4', doi: '10.1000/one' }, patients: 100, population: 'Adults.', outcome: 'A new stone.',
  rates: [{ years: 1, percent: 3.5 }, { years: 3, lowPercent: 10, highPercent: 20 }, { percent: 5 }], checkedAgainst: 'abstract', ...patch,
});
const factor = (id, name, patch = {}) => ({ id, name, class: 'assumed', used: true, value: null, low: 0, high: 1, basis: 'not entered', hint: `What to look for: ${name}.`, ...patch });
export const PRIORS = ['Prior: fragments were left', 'Prior: the stone was cleared'];
const FACTORS = [
  factor('priorResidual', PRIORS[0]), factor('priorCleared', PRIORS[1]), factor('stays', 'A fragment stays', { basis: 'the published rates do not cover this time' }),
  factor('recurrence', 'A new stone forms', { class: 'published', value: 0.1, low: 0.05, high: 0.2, basis: 'read at half a year', studies: [study(), study({ citation: { ...study().citation, title: 'Is it so?', doi: '10.1000/two' }, derivation: 'Read from a curve.' })] }),
  factor('position', 'It is found again', { class: 'measured', value: 1, low: 1, high: 1, basis: 'the distance' }), factor('seen', 'It is marked', { used: false }),
];
const EXPLANATIONS = [{ id: 'residualFragment', name: 'A fragment left by the treatment', prior: 'priorResidual' }, { id: 'newStone', name: 'A new stone', prior: 'priorCleared' }];
const withShares = (...shares) => EXPLANATIONS.map((item, i) => ({ ...item, ...shares[i] }));
/** The result over the input `id`, with the same value of each explanation at both ends. */
const curve = (id, values) => ({ factor: id, points: [0, 1].map((at) => ({ at, hypotheses: values.map((value) => ({ value, low: 0.2, high: 0.8 })) })) });

const evidence = {
  dates: [{ studyDate: '2025-01-10', state: 'detected' }, { studyDate: '2025-07-09', state: 'notAssessable', reason: 'contrast medium' }],
  events: [
    { key: 'e1', date: '2025-01-20', usedDate: '2025-01-20', datePrecision: 'day', kind: 'shockWave', used: true }, { key: 'e2', date: '2025-03', usedDate: '2025-03-15', datePrecision: 'month', kind: 'ureteroscopy', used: false, reason: 'otherSide' },
  ],
  displacementMm: { value: 0.5, uncertainty: { low: 0, high: 1.6 } }, matchMm: 8, notes: ['The slices are thick.'],
};
const answerOf = (result, patch) => ({
  focus: { organ: 'leftKidney', mask: 'dicom/s2/a/masks/Left kidney', centre, denseMinHu: 130, denseMinVoxels: 2 }, evidence, settings: { factors: {} },
  result: { name: 'A focus at the place of a treated stone', statement: 'This is a calculation. It is not a diagnosis.', yearsSinceTreatment: 0.47, reasons: [], notes: [], sensitivity: [], assumedShare: null, method: 'Bayes.', factors: FACTORS, missing: [], hypotheses: [], functions: [], ...result },
  ...patch,
});

/** Inputs are missing: only ranges. */
export const needsInput = answerOf({ status: 'needsInput', missing: ['priorResidual', 'priorCleared', 'stays'], hypotheses: withShares({ value: null, low: 0, high: 0.9 }, { value: null, low: 0.1, high: 1 }), functions: [curve('stays', [null, null])] });

/** Everything is known. */
export const calculated = (patch = {}) => answerOf({
  status: 'calculated', hypotheses: withShares({ value: 0.3, low: 0.2, high: 0.5 }, { value: 0.7, low: 0.5, high: 0.8 }), assumedShare: 0.6, notes: ['The range is wide.'],
  sensitivity: [
    { factor: 'recurrence', name: 'A new stone forms', class: 'published', low: 0.05, high: 0.2, atLow: [0.4, 0.6], atHigh: [0.2, 0.8] }, { factor: 'priorResidual', name: PRIORS[0], class: 'assumed', low: 0.2, high: 0.6, atLow: [0.1, 0.5], atHigh: [0.5, 0.9] },
    { factor: 'position', name: 'It is found again', class: 'measured', low: 1, high: 1, atLow: [0.3, 0.7], atHigh: [0.3, 0.7] },
  ],
  functions: [curve('stays', [0.5, 0.5]), curve('other', [0.5, 0.5])],
}, { settings: { factors: { priorResidual: { value: 0.4, low: 0.2, high: 0.6 }, priorCleared: { value: 0.6 }, stays: { value: 0.8 }, recurrence: { value: 0.1 } } }, ...patch });

export const notApplicable = answerOf({ status: 'notApplicable', reasons: ['No treatment lies between the scans.'] }, { evidence: { ...evidence, events: [], displacementMm: undefined, notes: [] } });

export const storedCalculation = calculated({ key: 'dicom/s2/hypotheses/1', createdAt: 1700000000, createdBy: 'ann', outdated: ['events', 'something'] });
