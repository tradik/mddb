// Made-up answers of /v1/dicom/appendix and /entheses and of what compares two
// dates, for the series of station-env: 80 slices 1 mm apart, pixels of 0.8 mm.
import { amount, placeAt } from './systems-env';

const LONG = 5;
/** A tube that runs to the left of the picture; its third station has no diameter. */
const station = (at, patch = {}) => ({ place: placeAt(40, 40, 120 - at * 5), alongMm: at * 4, diameterMm: amount(6 + at / 2, 0.8), wallMm: null, contentHu: 20, content: 'gas', edgeShare: 0.9, ...patch });
const centreline = [station(0), station(1, { wallMm: 2.4, content: 'dense' }), station(2, { diameterMm: null, content: 'softTissueOrCollapsed' }), station(3), station(4, { content: 'newContent' })];

export const appendixOf = (patch = {}) => ({
  status: 'uncertain', statement: 'A thin tube near the caecum may be the appendix.', reasons: [{ code: 'noContrastAgent', text: 'The scan has no contrast agent.' }],
  confidence: 0.6, checks: [{ name: 'endsBlind', passed: true }, { name: 'leavesCaecum', passed: true }, { name: 'noVessel', passed: false }], otherCandidates: 1,
  placesToReview: [
    { kind: 'possibleAppendicolith', centre: placeAt(40, 40, 115), measurements: { longestMm: amount(4, 0.8), volumeMm3: amount(30, 9), meanHu: amount(400, 40) }, reasons: ['It is dense and lies inside the tube.'], confidence: 0.5 },
    { kind: 'newKind', centre: placeAt(38, 40, 110), measurements: {}, reasons: [], confidence: 0.3 },
  ],
  caecum: { lowest: placeAt(44, 40, 122), basis: 'largeBowelLike', contentMl: 20, fatShare: 0.4 }, base: placeAt(40, 40, 120), tip: placeAt(40, 40, 100), lengthMm: amount(60, 5), largestDiameterMm: amount(8, 0.8), largestAt: placeAt(40, 40, 100),
  wall: { thicknessMm: null, reason: 'thinnerThanTheScanResolves', measuredShare: 0.1 }, content: { gasShare: 0.5, fluidShare: 0, denseShare: 0.1, softTissueOrCollapsedShare: 0.4 },
  denseContent: [{ centre: placeAt(40, 40, 115), diametersMm: [amount(4, 0.8), amount(3, 0.8), amount(3, 0.8)], volumeMm3: amount(30, 9), meanHu: amount(400, 40), maxHu: amount(520, 40), edgeHu: 210, kind: 'possibleAppendicolith', alongMm: 4, confidence: 0.5, reasons: [] }],
  fat: { aroundHu: amount(-80, 5), referenceHu: amount(-100, 5), differenceHu: amount(20, 7), raised: true },
  freeFluid: { assessed: true, pockets: [{ centre: placeAt(36, 40, 105), volumeMl: amount(2, 0.5), meanHu: amount(8, 5), distanceMm: 9 }], fluidInAWall: 1, statement: 'One place holds fluid without a wall around it.' },
  position: { name: 'pelvic' }, centreline, assessed: ['the course of the tube'], notAssessed: ['inflammation', 'tumours'], warnings: ['The scan has no contrast agent.', 'The slices are thick.'], limits: ['The appendix moves.'],
  sliceMm: 1, inPlaneMm: 0.8, contrastAgent: false, options: {}, ...patch,
});
/** Nothing was found, and the scan does not allow an answer. */
export const noAppendix = () => appendixOf({
  status: 'notAssessable', statement: 'The appendix cannot be judged in this scan.', reasons: [{ code: 'scanTooCoarse', text: 'The slices are 5 mm apart.' }], confidence: 0, checks: [], otherCandidates: 0, placesToReview: [], caecum: null, base: null, tip: null,
  lengthMm: null, largestDiameterMm: null, largestAt: null, denseContent: [], freeFluid: { assessed: false, pockets: [], fluidInAWall: 0, statement: 'Not looked for.' }, position: { name: null, reason: 'no structure was found' }, centreline: [], assessed: [], warnings: [],
});

const focus = (kind, site, side, at, patch = {}) => ({
  centre: at, diametersMm: [amount(LONG, 0.8), amount(3, 0.8), amount(3, 0.8)], volumeMm3: amount(40, 9), meanHu: amount(500, 40), maxHu: amount(700, 40), edgeHu: 280, kind, site, side, siteDistanceMm: 8, distanceToBoneMm: amount(3, 0.8), gapHu: 60, separateFromBoneConfidence: 0.8, confidence: 0.7, reasons: [], fromFemoralHeadMm: [0, 0, 0], ...patch,
});
const muscle = (area, patch = {}) => ({ centre: placeAt(30, 40, 90), areaCm2: amount(area, 0.5), meanHu: amount(55, 3), ...patch });
const difference = (value, patch = {}) => ({ ...amount(value, 0.7), percent: 12.5, beyondMeasurementError: true, ...patch });

export const enthesesOf = (patch = {}) => ({
  status: 'partlyAssessed', statement: 'Only a part of the attachment sites was searched for calcium.', reasons: [],
  placesToReview: [{ kind: 'possibleTendonCalcification', site: 'greaterTrochanter', side: 'left', centre: placeAt(20, 40, 130), measurements: { longestMm: amount(LONG, 0.8), distanceToBoneMm: amount(3, 0.8) }, reasons: ['A dense focus lies in soft tissue beside the bone.'], confidence: 0.7 }],
  foci: [focus('possibleTendonCalcification', 'greaterTrochanter', 'left', placeAt(20, 40, 130)), focus('continuousWithBone', 'pubicSymphysis', 'middle', placeAt(24, 30, 100)), focus('newKind', 'newSite', 'right', placeAt(60, 40, 60))],
  sites: [{ name: 'greaterTrochanter', side: 'left', assessed: true, place: placeAt(20, 42, 132), foci: 1 }, { name: 'iliacCrest', side: 'right', assessed: false, reason: 'it lies outside the scan', place: null, foci: 0 }],
  iliopsoas: { level: 'at the height of the femoral heads', aboveFemoralHeadsMm: 20, right: muscle(8), left: muscle(9), areaDifferenceCm2: difference(1), densityDifferenceHu: difference(0.4, { beyondMeasurementError: false }) },
  denseObjectsBesideGas: 2, thresholdHu: 180.4, softTissueHu: 50, noiseHu: 12, femoralHeads: [], assessed: ['dense foci'], notAssessed: ['tears of tendons'], warnings: ['The slices are thick.'], limits: ['Tears do not show.'],
  sliceMm: 1, inPlaneMm: 0.8, contrastAgent: null, options: {}, ...patch,
});
/** The pelvis is not in the scan. */
export const noEntheses = () => enthesesOf({
  status: 'notAssessable', statement: 'The attachment sites cannot be judged in this scan.', reasons: [{ code: 'pelvisNotFound', text: 'The pelvis was not found.' }], placesToReview: [], foci: [], sites: [],
  iliopsoas: { level: '', aboveFemoralHeadsMm: 0, right: { centre: null, areaCm2: null, meanHu: null, reason: 'the scan does not show the level' }, left: { centre: null, areaCm2: null, meanHu: null, reason: 'the scan does not show the level' }, areaDifferenceCm2: null, densityDifferenceHu: null }, denseObjectsBesideGas: 0,
});

const moved = (before, after, patch = {}) => ({ before: amount(before, 1), after: amount(after, 1), change: after - before, uncertainty: amount(after - before, 1.4).uncertainty, percent: 10, beyondMeasurementError: false, factor: 1, ...patch });
export const appendixComparison = (patch = {}) => ({ status: 'both', statusBefore: 'found', statusAfter: 'uncertain', largestDiameterMm: moved(6, 8), lengthMm: moved(50, 60), wallMm: null, fatDifferenceHu: moved(4, 20), possibleAppendicoliths: { before: 0, after: 1 }, warnings: ['The scans differ.'], limits: ['The appendix moves.'], ...patch });
export const enthesesComparison = (patch = {}) => ({
  foci: [
    { status: 'both', site: 'greaterTrochanter', side: 'left', before: 0, after: 0, longestMm: moved(4, 5), volumeMm3: moved(30, 40) }, { status: 'onlyAfter', site: 'pubicSymphysis', side: 'middle', before: null, after: 1, longestMm: null, volumeMm3: null },
    { status: 'notComparable', site: 'iliacCrest', side: 'right', before: 0, after: null, longestMm: null, volumeMm3: null },
  ],
  iliopsoas: { rightAreaCm2: moved(8, 8), leftAreaCm2: moved(8, 9), rightMeanHu: null, leftMeanHu: moved(50, 55) }, warnings: [], limits: ['Foci are matched by their way from the femoral head.'], ...patch,
});

const both = ({ collection, beforeKey, afterKey }) => ({ collection, beforeKey, afterKey, beforeDate: '2025-01-10', afterDate: '2025-07-09', disclaimer: 'For a clinician to assess.' });
export const appendixTendonAnswers = (patch = {}) => ({
  listFeatures: async () => ({ features: [{ name: 'dicom', enabled: true }], dicomAppendix: true, dicomEntheses: true }),
  getDicomAppendix: async () => ({ appendix: appendixOf(), bowelUsed: true, spineUsed: true, disclaimer: 'For a clinician to assess.' }), getDicomEntheses: async () => ({ entheses: enthesesOf(), vesselsUsed: false, disclaimer: 'For a clinician to assess.' }),
  compareDicomAppendix: async (request) => ({ ...both(request), comparison: appendixComparison() }), compareDicomEntheses: async (request) => ({ ...both(request), comparison: enthesesComparison() }), ...patch,
});
