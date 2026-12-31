// Made-up measurements of a focus as a possible stone, as /v1/dicom/review
// gives them, for the series and the focus of review-env.
import { withFeatures } from './station-env';
import { denseFocus, reviewOf } from './review-env';
import { amount } from './systems-env';

const NO_INTERVAL = { lowPercent: null, highPercent: null, intervalBasis: 'the checked source gives no interval' };
const citation = (name, year) => ({ authors: `${name} A, Other B`, title: 'Rates of a made-up group', journal: 'Made-up J', year, volume: '1(2)', pages: '3-4', doi: `10.0000/made-up.${year}` });
const SHOCK_WAVES = { treatment: 'shock wave lithotripsy', outcome: 'stone free after a single session' };

/** The focus lies at slice 41, row 26, column 51 of the series; the ways go over 40 mm. */
const ray = (angleDegrees, patch = {}) => ({
  angleDegrees, distanceMm: amount(40, 2), fromMm: [-39.2, -19.2, -39], skinMm: [0.8, -19.2, -39], focusMm: 2, fatMm: 20, softTissueMm: 18, boneMm: 0, gasMm: 0, crossesBone: false, ...patch,
});

export const stoneFactsOf = (patch = {}) => ({
  side: 'left', centre: { voxel: { slice: 41, row: 26, column: 51 }, mm: [-39.2, -19.2, -39] },
  size: {
    largestDiameterMm: amount(5.2, 1.4), patientAxes: { leftRightMm: amount(4, 1), frontBackMm: amount(4, 1), headFeetMm: amount(5, 1) }, volumeMm3: amount(50, 12), ellipsoidVolumeMm3: amount(42, 15), sphericity: 0.9,
  },
  density: { meanHu: amount(480, 20), medianHu: amount(470, 20), maxHu: amount(900, 30), coreHu: null, coreReason: 'the focus has no core at this size', bias: 'low', minReliableDiameterMm: 8, saturated: false, contrastLimits: false },
  skinDistance: { rays: [ray(0), ray(45, { distanceMm: amount(38, 2), skinMm: [-19.2, 0.8, -39], boneMm: 7, crossesBone: true, bone: 'ribOrOtherBone' }), ray(90, { distanceMm: amount(30, 2), skinMm: [-39.2, 10.8, -39] })], meanMm: amount(36, 1), spreadMm: 10 },
  position: { third: 'lower', thirdsPossible: ['lower', 'middle'], region: 'collectingSystem' },
  collectingSystem: { reason: 'the collecting system is not outlined', toOutletMm: null, neckWidthMm: null, neckLengthMm: null, angleDegrees: null },
  planningFactors: [
    { name: 'largestDiameter', value: amount(5.2, 1.4), unit: 'mm', references: [10, 20], relation: 'below', withinError: false },
    { name: 'meanDensity', value: amount(480, 20), unit: 'HU', references: [1000], relation: 'below', withinError: false, reason: 'the focus is small for the voxels' },
    { name: 'position', value: null, text: 'lower', reference: 'lower', relation: 'same', withinError: true },
  ],
  outcomeEstimates: [
    {
      model: 'made2020', name: 'Made-up score', ...SHOCK_WAVES, applicable: true, notes: ['the source states no limits of stone size.'], population: { patients: 116, description: 'Patients of one centre.', minDiameterMm: 5, maxDiameterMm: 20, minAgeYears: 18, solitary: true }, citation: citation('First', 2020), checkedAgainst: 'abstract',
      inputs: [{ measure: 'ellipsoidVolumeMm3', value: amount(42, 15), below: 150, met: true, withinError: false }, { measure: 'skinToStoneMm', value: null }, { measure: 'lowerThird', value: amount(1, 1), below: 0.5, met: false, withinError: true }],
      estimate: { score: 1, percent: 63.5, lowPercent: 52.9, highPercent: 73, successes: 61, patients: 96, intervalBasis: '95 % interval of a share' }, possible: [{ score: 1, percent: 63.5, lowPercent: 52.9, highPercent: 73 }, { score: 2, percent: 80, lowPercent: null, highPercent: null }],
    },
    { model: 'plain2015', name: 'Plain score', ...SHOCK_WAVES, applicable: true, inputs: [], estimate: { score: 3, percent: 41.3, ...NO_INTERVAL }, population: { patients: 133, description: 'Patients treated at one centre.' }, citation: citation('Second', 2015) },
    { model: 'other2019', name: 'Score for larger stones', ...SHOCK_WAVES, applicable: false, reasons: ['largestDiameterMm lies below 10 mm'], inputs: [], estimate: null, population: { patients: 226, description: 'Stones of 10 to 20 mm.', maxAgeYears: 80 }, citation: citation('Third', 2019), checkedAgainst: 'fullText' },
    { model: 'unmeasured2018', name: 'Score without a value', ...SHOCK_WAVES, applicable: true, inputs: [{ measure: 'newMeasure', value: amount(2, 1), below: 1, met: false }], estimate: null, population: { patients: 90, description: 'A group.' }, citation: citation('Fourth', 2018), checkedAgainst: 'table 2' },
  ],
  statement: 'The rates are those of the study groups. They are no forecast for this patient.', ...patch,
});

const change = (measure, unit, before, after, plusMinus, patch = {}) => ({ measure, unit, before: amount(before, 1), after: amount(after, 1), change: after - before, uncertainty: amount(after - before, plusMinus).uncertainty, percent: 30, beyondMeasurementError: Math.abs(after - before) > plusMinus, perYear: { perYear: (after - before) * 2, low: 0, high: 4 }, ...patch });
const interval = (from, to) => ({ from, to, days: 180, changes: [change('largestDiameterMm', 'mm', 4, 5.2, 2), change('volumeMm3', 'mm3', 20, 50, 15), change('meanHu', 'HU', 400, 480, 30, { notJudged: 'the tube voltage differs', percent: undefined, perYear: null })] });
export const stoneHistory = {
  dates: [
    { date: '2024-01-10', state: 'present', largestDiameterMm: amount(4, 1), volumeMm3: amount(20, 5), meanHu: amount(400, 20), third: 'lower' }, { date: '2024-07-10', state: 'somethingNew' }, { date: '2025-01-10', state: 'absent' },
    { date: '2025-07-09', state: 'present', largestDiameterMm: amount(5.2, 1.4), volumeMm3: amount(50, 12), meanHu: amount(480, 20), third: 'lower' },
  ],
  intervals: [interval('2024-01-10', '2024-07-10'), interval('2024-07-10', '2025-07-09')], overall: interval('2024-01-10', '2025-07-09'),
};

/** A left kidney with a measured focus and one that could not be measured. */
export const stoneAnswers = (facts = stoneFactsOf(), answers = {}) => {
  const focus = denseFocus({ stoneFacts: facts });
  const other = denseFocus({ centre: { slice: 60, row: 20, column: 40 }, centreMm: [50, 0, 0], stoneFactsReason: 'it lies at the edge of the scan' });
  const history = [{ centreMm: focus.centreMm, history: stoneHistory, dates: [{ studyDate: '2025-01-10', seriesKey: 'dicom/s1/a', state: 'absent' }, { studyDate: '2025-07-09', seriesKey: 'dicom/s2/a', state: 'present', focus }] }];
  return {
    ...withFeatures({ dicomReview: true, dicomStoneFacts: true }),
    reviewDicom: async ({ mask: name }) => reviewOf({ key: name, label: name.split('/').at(-1) }, [], name === 'dicom/s2/a/masks/Left kidney' ? { denseFoci: [focus, other], focusHistory: history } : {}), ...answers,
  };
};
