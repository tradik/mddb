// Made-up answers of /v1/dicom/vessels and of what compares two dates, for the
// series of station-env: 80 slices 1 mm apart, pixels of 0.8 mm.
import { amount, aortaOf, placeAt } from './systems-env';

const station = (distanceMm, centre, radiusMm, patch = {}) => ({ distanceMm, centre, radiusMm, equivalentMm: amount(radiusMm * 2, 0.8), ...patch });
/** Down in front of the spine, and to the left from it. */
const trunk = Array.from({ length: 6 }, (_, at) => station(at * 10, placeAt(70 - at * 10, 45, 100), 9, at === 5 ? { disturbed: 'branch' } : {}));
const branch = Array.from({ length: 5 }, (_, at) => station(at * 6.4, placeAt(50, 45, 125 + at * 8), 3, at === 4 ? { belowResolution: true, disturbed: 'newReason' } : {}));
const segment = (id, name, stations, patch = {}) => ({ id, parent: 0, name, basis: `It is taken for the ${name}.`, stations, ...patch });
const vessel = (name, segments, patch = {}) => ({ name, segments, basis: `Taken for ${name}.`, lengthMm: amount(32, 2), originMm: amount(6, 0.8), typicalMm: amount(5.6, 0.8), narrowest: { diameterMm: amount(4, 0.8), diameterPercent: amount(30, 12) }, widest: { diameterMm: amount(7, 0.8), ratio: amount(1.2, 0.2) }, calciumMm3: amount(3, 1), ...patch });
const coverage = (patch = {}) => ({ statement: 'Two segments were followed.', unresolved: [], ...patch });
const place = (kind, name, at, patch) => ({ kind, name, system: 'arterial', distanceMm: 12.4, centre: at, box: { slices: { start: 45, end: 55 }, rows: { start: 40, end: 50 }, columns: { start: 130, end: 140 } }, comparison: null, beyondMeasurementError: true, reasons: ['The vessel changes here.'], confidence: 0.5, checks: [{ name: 'edgeClear', passed: true }], ...patch });

export const vesselsOf = (patch = {}) => ({
  contrast: { state: 'arterial', statement: 'The arteries are filled.', aortaHu: amount(333, 5), venaCavaHu: amount(60, 5), portalHu: null, softTissueHu: 54 }, treeAvailable: true, treeStatement: 'The branches were followed. The arteries are filled.', smallestCalibreMm: 4,
  systems: [
    {
      system: 'arterial', segments: [segment(0, 'aorta', trunk, { parent: -1 }), segment(1, 'renalArteryLeft', branch, { gapMm: 12, end: 'tapered' }), segment(2, 'unnamed', [branch[0]])],
      vessels: [vessel('aorta', [0], { originMm: null, typicalMm: null, narrowest: null, widest: null }), vessel('renalArteryLeft', [1]), vessel('renalArteryRight', [7])], coverage: coverage({ unresolved: [{ name: 'renalArteryRight', centre: placeAt(48, 45, 80), lengthMm: 11.6, statement: 'it touches a vein.' }] }),
    },
    { system: 'portal', segments: [], vessels: [], coverage: coverage({ statement: 'Not filled.' }) },
  ],
  venaCava: { approximate: true, stations: [{ equivalentMm: amount(19, 2) }, { equivalentMm: amount(17, 2) }] },
  calcium: { thresholdHu: 433.4, volumeMm3: amount(12, 5), spots: [{ region: 'aorticBranchOrigins', expectedCourse: true, centre: placeAt(52, 45, 110), volumeMm3: 12.34, maxHu: 700 }, { region: 'elsewhere', expectedCourse: false, centre: placeAt(30, 45, 60), volumeMm3: 4, maxHu: 500 }, { region: 'splenicArtery', expectedCourse: true, centre: placeAt(60, 45, 140), volumeMm3: 4, maxHu: 500 }] },
  variants: ['Two arteries reach the left kidney.'], pairs: [{ name: 'renalArtery', leftMm: amount(6, 1), rightMm: amount(9, 1), difference: { change: -3, uncertainty: amount(-3, 1).uncertainty, percent: -33, beyondMeasurementError: true } }, { name: 'gonadalVein', leftMm: amount(3, 1), rightMm: amount(3, 1), difference: { change: 0, uncertainty: amount(0, 1).uncertainty, percent: 0, beyondMeasurementError: false } }],
  placesToReview: [
    place('narrowing', 'renalArteryLeft', placeAt(50, 45, 135), { measurement: 'diameterPercent', value: amount(55, 8), unit: '%', threshold: 50, comparison: amount(6, 0.8) }),
    place('heavyCalcium', 'aorta', placeAt(40, 45, 100), { measurement: 'calciumShare', value: amount(0.6, 0.12), unit: '', threshold: 0.5, beyondMeasurementError: false }),
    place('newKind', 'unnamed', placeAt(30, 45, 100), { measurement: 'newMeasure', value: amount(2, 1), unit: 'ratio', threshold: 1 }),
  ],
  warnings: ['The slices are thick.'], limits: ['Small vessels are not followed.'], ...patch,
});

/** A scan without contrast agent: only calcium, the aorta and the vena cava are left. */
export const plainVessels = () => vesselsOf({
  contrast: { state: 'none', statement: 'The blood is as dense as soft tissue.', aortaHu: amount(40, 5), venaCavaHu: null, portalHu: null, softTissueHu: 40 }, treeAvailable: false, treeStatement: 'No branch was followed.', systems: [], pairs: [], variants: [], placesToReview: [], venaCava: null,
});

const change = (vessel, measurement, before, after, patch = {}) => ({ vessel, measurement, unit: 'mm', marked: false, values: { before: amount(before, 1), after: amount(after, 1), change: after - before, uncertainty: amount(after - before, 1.4).uncertainty, percent: 20, beyondMeasurementError: Math.abs(after - before) > 1.4 }, perYear: null, ...patch });
export const vesselsComparison = (patch = {}) => ({
  phase: 'arterial', onlyBefore: ['renalArteryRight'], onlyAfter: ['splenicArtery'], warnings: ['The scans differ.'], calcium: change('aorta', 'calciumMm3', 10, 14, { unit: 'mm3', perYear: { perYear: 8, low: 5, high: 11 }, marked: true }),
  vessels: [{ name: 'renalArteryLeft', changes: [change('renalArteryLeft', 'typicalMm', 5, 6), change('renalArteryLeft', 'originMm', 6, 6, { values: { ...change('a', 'b', 6, 6).values, notJudged: 'the edge is unclear' } })] }, { name: 'aorta', changes: [] }], ...patch,
});

const both = ({ collection, beforeKey, afterKey }) => ({ collection, beforeKey, afterKey, beforeDate: '2025-01-10', afterDate: '2025-07-09', disclaimer: 'For a clinician to assess.' });
export const vesselsAnswers = (vessels = vesselsOf(), patch = {}) => ({
  listFeatures: async () => ({ features: [{ name: 'dicom', enabled: true }], dicomVessels: true, dicomAorta: true }),
  getDicomAorta: async () => ({ aorta: aortaOf({ bifurcation: { certain: true, distanceMm: 54, centre: placeAt(16, 45, 100), leftIliac: { centre: placeAt(6, 45, 115), equivalentMm: 10 }, rightIliac: { centre: placeAt(6, 45, 85), equivalentMm: 10 } } }), spineUsed: false, disclaimer: '' }),
  getDicomVessels: async () => ({ vessels, organsUsed: [], spineUsed: false, disclaimer: 'For a clinician to assess.' }), compareDicomVessels: async (request) => ({ ...both(request), comparison: vesselsComparison() }), ...patch,
});
