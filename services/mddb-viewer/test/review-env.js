// Answers of /v1/dicom/review for made-up organs.
const place = {
  centre: { slice: 40, row: 25, column: 50 }, centreMm: [12, -18, -38],
  bounds: { slices: { start: 38, end: 43 }, rows: { start: 22, end: 29 }, columns: { start: 45, end: 56 } },
};

export const areaCandidate = (patch = {}) => ({ ...place, direction: 'lower', volumeMl: 1.2, meanHu: 8, differenceHu: -24, z: -3.1, ...patch });

export const denseFocus = (patch = {}) => ({
  ...place, centre: { slice: 41, row: 26, column: 51 }, sizeMm: [5, 4, 4], maxDiameterMm: 5.2, volumeMm3: 50, voxels: 40, maxHu: 900, meanHu: 480, coreHu: 800, densityBand: 'highDensity',
  position: { region: 'collectingSystem', third: 'middle' }, suggestion: 'possibleStone', confidence: 0.82, reasons: ['Lies in the collecting system.'], ...patch,
});

/** The history of a denseFocus on the two dates of the patient. */
export const focusHistory = [{
  centreMm: [12, -18, -38],
  dates: [
    { studyDate: '2025-01-10', state: 'absent' },
    { studyDate: '2025-07-09', state: 'present', focus: { maxDiameterMm: 5.2, maxHu: 900 }, displacementMm: 0 },
  ],
}];

export const reviewOf = (mask, candidates, patch = {}) => ({
  mask, candidates, candidatesTotal: candidates.length, changes: [], caveats: [], disclaimer: 'For the assessment of a clinician.', ...patch,
});

/** A region of the comparison by vectors. */
export const unusualRegion = (patch = {}) => ({ ...place, volumeMl: 1.54, score: 7, flaggedBy: ['self'], evidence: [], ...patch });

/** The comparison by vectors of an organ around `place`, with an even score of 5. */
export const noveltyOf = (regions, patch = {}) => ({
  descriptorVersion: 1, cubeMm: 16, stepMm: 8, minZ: 5, cubes: 27, sets: [], regions, regionsTotal: regions.length,
  grid: { originMm: [4, -26, -46], stepMm: 8, dimensions: [3, 3, 3], scoreSteps: 20, scores: { self: btoa(String.fromCodePoint(101).repeat(27)) } }, ...patch,
});

const liverValues = (meanHu, spleenHu, patch) => ({
  meanHu, medianHu: meanHu, volumeMl: 700, spleen: { maskKey: 'm', meanHu: spleenHu, medianHu: spleenHu, volumeMl: 90 },
  liverMinusSpleenHu: Math.round((meanHu - spleenHu) * 10) / 10, liverToSpleenRatio: 0.735, contrast: 'no', contrastLimitsDensity: false, ...patch,
});

/** The density of a liver on two dates, low beside the spleen. */
export const liverDensity = (patch = {}) => ({
  ...liverValues(38.2, 52), parts: [{ name: 'upperRight', meanHu: 38, medianHu: 38, volumeMl: 300 }, { name: 'upperLeft', meanHu: 37, medianHu: 37, volumeMl: 200 }], partSpreadHu: 1,
  suggestions: [{ suggestion: 'lowLiverDensity', reasons: ['the mean of the liver is low'] }],
  dates: [
    { studyDate: '2025-01-10', ...liverValues(55, 50, { kvp: 100 }) },
    { studyDate: '2025-07-09', current: true, ...liverValues(38.2, 52, { kvp: 120 }) },
  ],
  changes: [{ fromDate: '2025-01-10', toDate: '2025-07-09', meanDifferenceHu: -16.8, liverMinusSpleenDifferenceHu: -18.8, kvpDiffers: true, limits: ['The tube voltage differs.'] }],
  rules: { liverMinMeanHu: 40, liverMaxBelowSpleenHu: 10, liverMinPartDifferenceHu: 10 }, ...patch,
});
