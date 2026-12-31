// Made-up answers of /v1/dicom/wall and /bowel and of what compares two dates,
// for the series of station-env: 80 slices 1 mm apart, pixels of 0.8 mm.
import { errorOf } from './report-env';
import { maskOf } from './station-env';
import { amount, placeAt } from './systems-env';

const boxAt = (slice, row, column) => ({ slices: { start: slice - 5, end: slice + 5 }, rows: { start: row - 5, end: row + 5 }, columns: { start: column - 5, end: column + 5 } });
const wallValue = (value, unit = 'mm', error = 3) => ({ value, unit, uncertainty: error && errorOf(error) });

/** A round layer; its front does not show at slice 40. */
const ringAt = (slice) => {
  const angles = Array.from({ length: 24 }, (_, i) => (i * Math.PI) / 12);
  return { zMm: slice - 80, slice, points: angles.map((angle) => ({ slice, row: 50 - 30 * Math.cos(angle), column: 100 + 60 * Math.sin(angle) })), seen: angles.map((_, i) => slice !== 40 || (i > 1 && i < 22)) };
};
const groinSide = (calibre) => ({ areaCm2: 2, calibreMm: wallValue(calibre), volumeMl: wallValue(9, 'ml', 1), gasMl: 0 });

export const wallOf = (patch = {}) => ({
  placesToReview: [
    {
      kind: 'possibleWallDefect', location: 'midlineAtUmbilicus', level: 'L3', clock: 12, centre: placeAt(40.2, 20, 100), box: boxAt(40, 20, 100), measurements: { openingWidthMm: wallValue(18), openingAreaCm2: wallValue(2.5, 'cm2', 0), neckToSacRatio: wallValue(0.6, 'ratio', 0.1) },
      contents: { fat: 0.8, softTissue: 0.2, fluid: 0, gas: 0 }, reasons: ['The layer of muscle and fascia is open.'], confidence: 0.86, checks: [{ name: 'layerSeenAround', passed: true }, { name: 'gasBeyondLayer', passed: false }],
    },
    { kind: 'possibleGroinProtrusion', location: 'groin', side: 'left', centre: placeAt(5, 30, 130), box: boxAt(5, 30, 130), measurements: { calibreMm: wallValue(30) }, reasons: ['Larger than on the other side.'], confidence: 1, checks: [{ name: 'landmarksFound', passed: true }] },
  ],
  unclearPlaces: [{ centre: placeAt(60, 20, 90), level: 'L1', clock: 11.5, widthMm: 12.4, lengthMm: 20, reason: 'the layer cannot be followed.' }, { centre: placeAt(20, 20, 90), clock: 1, widthMm: 8, lengthMm: 9, reason: 'thin' }],
  stomaLike: [placeAt(30, 20, 80)], umbilicus: null,
  midline: {
    assessable: true, widest: wallValue(24), widestAt: placeAt(40, 20, 100), medianWidthMm: 15,
    profile: [{ zMm: -10, level: 'L1', widthMm: 14 }, { zMm: -20, widthMm: 16 }, { zMm: -30, widthMm: null }, { zMm: -40, level: 'L3', widthMm: 24 }],
  },
  groin: { assessable: true, left: groinSide(30), right: groinSide(14), asymmetryMl: wallValue(12, 'ml', 4) },
  hiatus: { assessable: false, reason: 'the lower chest is not in the scan.', level: null, aboveMm: null, widthMm: null },
  assessedShare: 0.82, fromZMm: -70, toZMm: -5, notAssessed: [{ fromClock: 2, toClock: 3.25, fromZMm: -40, toZMm: -10, reason: 'the arm lies beside it' }], subcutaneousMm: 22,
  contour: [70, 60, 50, 40, 30].map(ringAt), levels: [], warnings: ['The slices are thick.'], limits: ['A place that closes when lying down does not show.'], options: {}, ...patch,
});

const change = (measurement, before, after, patch = {}) => ({ measurement, unit: 'mm', before, after, change: after - before, changePercent: before ? ((after - before) / before) * 100 : null, uncertainty: errorOf(3), beyondMeasurementError: Math.abs(after - before) > 3, ...patch });
export const wallComparison = (patch = {}) => ({
  alignedBy: 'vertebrae', shiftMm: 2, midline: change('widestMm', 22, 24), warnings: ['The scans differ.'],
  places: [
    { status: 'both', kind: 'possibleWallDefect', location: 'midlineAtUmbilicus', level: 'L3', before: 0, after: 0, changes: [change('openingWidthMm', 10, 18), change('neckToSacRatio', 0, 0.6, { unit: 'ratio', uncertainty: null, beyondMeasurementError: null })] },
    { status: 'onlyAfter', kind: 'possibleGroinProtrusion', location: 'groin', side: 'left', before: null, after: 1, changes: [] },
  ],
  ...patch,
});

const section = (index) => ({ place: placeAt(60 - index * 5, 40, 80), alongMm: index * 5, calibreMm: amount(20 + index, 2), widestMm: 22, narrowestMm: 18, wholeLumen: index > 0, wallMm: index === 2 ? 2.4 : null });
const segment = (id, type, patch = {}) => ({
  id, lumen: 1, class: type, classBasis: ['folds'], caecumRegion: false, quadrant: 'lowerLeft', centre: placeAt(50, 40, 80), box: { slices: { start: 35, end: 62 }, rows: { start: 30, end: 50 }, columns: { start: 70, end: 90 } },
  lengthMm: amount(25, 3), volumeMl: amount(12, 1), medianCalibreMm: amount(22, 2), maxCalibreMm: amount(24, 2), wall: { thicknessMm: amount(2.4, 0.5), measuredShare: 0.5 }, outpouchings: 0, centreline: Array.from({ length: 5 }, (_, index) => section(index)), ...patch,
});
const contents = (gas) => ({ gasMl: amount(gas, 4), fluidMl: amount(12, 2), denseMl: amount(40, 9), stoolMl: amount(40, 9), contrastMl: amount(0, 0) });

export const bowelOf = (patch = {}) => ({
  placesToReview: [
    {
      kind: 'wideCalibre', segment: 1, class: 'smallBowelLike', quadrant: 'lowerLeft', centre: placeAt(50, 40, 80), box: boxAt(50, 40, 80), measurements: { calibreMm: amount(34, 2), count: amount(3, 1) },
      comparedWith: { measurement: 'calibreMm', value: 30, unit: 'mm', basis: 'commonly used starting point, not validated as a cut-off' }, reasons: ['The lumen is wide here.'], confidence: 0.5, checks: [{ name: 'classKnown', passed: false }],
    },
    { kind: 'outpouchings', segment: 0, quadrant: 'left', centre: placeAt(30, 40, 80), box: boxAt(30, 40, 80), measurements: { count: amount(3, 1) }, comparedWith: { measurement: 'count', value: 2, unit: '', basis: 'least number that is listed' }, reasons: ['Small bulges.'], confidence: 0.8, checks: [{ name: 'thinSlices', passed: true }] },
    { kind: 'gasOutsideBowel', segment: 0, quadrant: 'upperRight', location: 'underDiaphragm', centre: placeAt(70, 40, 80), box: boxAt(70, 40, 80), measurements: {}, comparedWith: { measurement: 'volumeMl', value: 0.2, unit: 'ml', basis: 'least volume' }, reasons: ['No wall around it.'], confidence: 0.4, checks: [] },
  ],
  contents: contents(120), regions: [{ region: 'upper', ...contents(50) }],
  segments: [segment(1, 'smallBowelLike'), segment(2, 'undetermined', { quadrant: 'upperRight', centre: placeAt(20, 40, 120), maxCalibreMm: null, medianCalibreMm: null, wall: { thicknessMm: null, reason: 'notDistended', measuredShare: 0 }, centreline: [section(0)] }), segment(3, 'somethingNew', { wall: { thicknessMm: null, reason: 'other', measuredShare: 0 } })],
  widest: [], levels: [{ centre: placeAt(45, 40, 80), widthMm: amount(20, 1), areaCm2: amount(3, 1), fluidMl: amount(4, 1), quadrant: 'lowerLeft', segment: 1, class: 'smallBowelLike' }],
  gasOutsideBowel: [], gasOutsideBowelMl: amount(0, 0), gasUnclear: [{ quadrant: 'upperLeft', volumeMl: amount(3, 1), longMm: 9, thickMm: 6, centre: placeAt(66, 40, 80), box: boxAt(66, 40, 80), reason: 'no wall shows' }],
  outpouchings: [], outpouchingsByQuadrant: [], outpouchingsAssessed: 0.4, coverage: { tracedMl: 100, bowelLikeMl: 400, tracedShare: amount(0.25, 0.1), statement: 'Nothing is said about the rest.' }, stomaLike: [placeAt(30, 20, 80)],
  gravity: [0, 1, 0], gravityBasis: 'assumedSupine', warnings: ['Contrast agent is in the bowel.'], limits: ['Loops without gas are not followed.'], options: {}, ...patch,
});

const moved = (before, after, patch = {}) => ({ before: amount(before, 2), after: amount(after, 2), change: after - before, uncertainty: amount(after - before, 3).uncertainty, percent: null, beyondMeasurementError: false, factor: 1, ...patch });
const HOURLY = { notJudged: 'it differs from hour to hour' };
export const bowelComparison = (patch = {}) => ({
  alignedBy: 'umbilicus', shiftMm: [0, 0, 2], contents: { gasMl: moved(80, 120, HOURLY), fluidMl: moved(1, 2, HOURLY), denseMl: moved(9, 9, HOURLY) }, levels: moved(0, 3, HOURLY), gasOutsideBowelMl: moved(0, 0, HOURLY),
  widest: [{ class: 'smallBowelLike', status: 'both', calibreMm: moved(20, 34, HOURLY) }, { class: 'largeBowelLike', status: 'onlyBefore', calibreMm: null }],
  outpouchings: [{ quadrant: 'lowerLeft', status: 'both', count: moved(2, 5) }], calibreChanges: [{ status: 'both', before: 0, after: 0, apartMm: 3, calibreRatio: moved(2, 3) }, { status: 'onlyAfter', before: null, after: 1, apartMm: null, calibreRatio: null }],
  warnings: [], limits: ['Bowel moves.'], ...patch,
});

const stored = (n, name, label, method) => maskOf(n, label, { key: `dicom/s${n}/a/masks/${name}`, method });
/** The outlines the server stores with the two. */
export const wallBowelMasks = (n) => [
  stored(n, 'analysis-wall-place-1', 'Possible opening', 'wallAnalysis'), stored(n, 'analysis-bowel-gas', 'Gas in the bowel', 'bowelAnalysis'), stored(n, 'analysis-gas-outside-bowel', 'Gas outside bowel', 'bowelAnalysis'),
  stored(n, 'analysis-bowel-segment-1', 'Part like small bowel, bowel segment 1', 'bowelAnalysis'), stored(n, 'analysis-bowel-segment-9', 'Bowel segment 9', 'bowelAnalysis'),
];

const both = ({ collection, beforeKey, afterKey }) => ({ collection, beforeKey, afterKey, beforeDate: '2025-01-10', afterDate: '2025-07-09', disclaimer: 'For a clinician to assess.' });
export const wallBowelAnswers = (patch = {}) => ({
  listFeatures: async () => ({ features: [{ name: 'dicom', enabled: true }], dicomWall: true, dicomBowel: true }),
  getDicomWall: async () => ({ wall: wallOf(), spineUsed: true, disclaimer: 'For a clinician to assess.' }), getDicomBowel: async () => ({ bowel: bowelOf(), spineUsed: true, wallUsed: true, organsUsed: [], disclaimer: 'For a clinician to assess.' }),
  compareDicomWall: async (request) => ({ ...both(request), comparison: wallComparison() }), compareDicomBowel: async (request) => ({ ...both(request), comparison: bowelComparison() }), ...patch,
});
