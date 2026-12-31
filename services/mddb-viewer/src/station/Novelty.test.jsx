// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, render, screen, within } from '@testing-library/react';
import { apiFailure, key, openStation, press, settle, stubClient, stubStation, type, withFeatures } from '../../test/station-env';
import { areaCandidate, noveltyOf, reviewOf, unusualRegion } from '../../test/review-env';
import { resetFeatures } from '@panel/lib/features';
import SignedIn from '../screens/SignedIn';
import { paintScores, scoreMapOf, scoresOnImage, setText } from '../lib/novelty';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const FEATURES = withFeatures({ dicomReview: true, dicomNovelty: true });
const side = () => within(screen.getByRole('complementary'));
const list = (name) => within(side().getByRole('region', { name }));
const prior = { set: 'prior', collection: 'scans', seriesKey: 'dicom/s1/a', maskKey: 'dicom/s1/a/masks/Liver', studyDate: '2025-01-10', centre: { slice: 12, row: 20, column: 30 }, centreMm: [1, 2, 3], distance: 4.26 };
const self = { ...prior, set: 'self', seriesKey: 'dicom/s2/a', maskKey: 'dicom/s2/a/masks/Liver', studyDate: '2025-07-09', centreMm: [60, 0, 0], distance: 3 };
const other = { ...prior, set: 'reference', seriesKey: 'dicom/x/a', maskKey: 'dicom/x/a/masks/Liver', distance: 5 };

/** Answers for the liver of the newest date with `novelty`, and with nothing for the other organs. */
const reviewer = (novelty, candidates = []) => vi.fn(async ({ mask: name, novelty: asked }) => {
  const isLiver = name.endsWith('Liver');
  return reviewOf({ key: name, label: isLiver ? 'Liver' : 'other' }, isLiver ? candidates : [], { novelty: { ...(isLiver ? novelty : noveltyOf([])), ...(asked.similarTo && { similar: [{ ...self, centreMm: [12, -18, -38], distance: 0 }, self, prior, other] }) } });
});
const analyse = async () => {
  await press('Analyse this date');
  await settle(10);
};

describe('unusual regions', () => {
  test('come after the other areas, those unlike most sets first, and say what was not compared', async () => {
    const both = unusualRegion({ centre: { slice: 50, row: 30, column: 60 }, flaggedBy: ['self', 'prior'], score: 5.1 });
    const novelty = noveltyOf([unusualRegion({ score: 7 }), unusualRegion({ centre: { slice: 20, row: 30, column: 60 }, score: 9.04 }), both], {
      sets: [{ name: 'self', insufficientReference: false }, { name: 'reference', insufficientReference: true, reason: 'there are too few cubes' }],
    });
    const reviewDicom = reviewer(novelty, [areaCandidate()]);
    await openStation({ answers: { ...FEATURES, reviewDicom } });
    await analyse();
    expect(reviewDicom.mock.calls[0][0].novelty).toEqual({});
    expect(side().getByText(/^Organs are not compared with other patients\. An administrator can set/)).toBeTruthy();
    expect(list('Other areas').getAllByRole('listitem')).toHaveLength(1);
    expect(list('Unusual regions').getAllByRole('button').map((item) => item.textContent)).toEqual([
      expect.stringMatching(/^1\. Unusual region, Liver.*Unlike the rest of the organ, its earlier datesscore 5\.1, 1\.5 ml/), expect.stringMatching(/^2\..*score 9,/), expect.stringMatching(/^3\..*score 7,/),
    ]);
    expect(side().getByText('3 of 3 unusual regions listed.')).toBeTruthy();
    expect(side().getAllByText('No unusual region was found.')).toHaveLength(2);
    expect(side().getByText('Not compared with other patients: there are too few cubes.')).toBeTruthy();
  });

  test('the closest match opens beside the region, or in the same images', async () => {
    const { client } = await openStation({ answers: { ...FEATURES, reviewDicom: reviewer(noveltyOf([unusualRegion({ flaggedBy: ['self', 'prior'], evidence: [self, prior] })])) } });
    await analyse();
    await key('n');
    await press('Relevant');
    await settle();
    expect(client.addDocument.mock.calls[0][0]).toMatchObject({ key: 'dicom/s2/a/findings/unusual-liver-40-25-50', contentMd: 'Unusual region in: Liver. Relevant, by a clinician.' });
    const evidence = list('Closest matches, still unlike it');
    expect(evidence.getByText('2025-01-10, its earlier dates, distance 4.26')).toBeTruthy();
    const positions = () => ['2025-07-09', '2025-01-10'].map((date) => screen.queryByRole('slider', { name: `${date}, axial, position` })?.value);
    await press('Side by side', evidence);
    expect(positions()).toEqual(['41', '13']);
    await press('Side by side', evidence); // stays open
    expect(positions()).toEqual(['41', '13']);
    expect(screen.getByText('Each series moves on its own.')).toBeTruthy();
    await press('Close the second date');
    await press('Go there', evidence);
    expect(positions()).toEqual(['13', undefined]);
  });

  test('from another series the region is opened first', async () => {
    await openStation({ answers: { ...FEATURES, reviewDicom: reviewer(noveltyOf([unusualRegion({ evidence: [prior] })])) } });
    await analyse();
    await key('n');
    await press(/2025-01-10/, within(screen.getByRole('navigation')));
    await press('Side by side', list('Closest matches, still unlike it'));
    expect(screen.getByRole('slider', { name: '2025-07-09, axial, position' }).value).toBe('41');
    expect(screen.getByRole('slider', { name: '2025-01-10, axial, position' }).value).toBe('13');
  });

  test('similar places are searched for any area; those of other patients are only named', async () => {
    const reviewDicom = reviewer(noveltyOf([]), [areaCandidate()]);
    await openStation({ answers: { ...FEATURES, reviewDicom } });
    await analyse();
    await key('n');
    let answer;
    const usual = reviewDicom.getMockImplementation();
    reviewDicom.mockImplementationOnce((request) => new Promise((resolve) => { answer = () => resolve(usual(request)); }));
    await press('Find similar places');
    expect(side().getByRole('button', { name: 'Find similar places' }).disabled).toBe(true);
    expect(reviewDicom.mock.calls.at(-1)[0]).toMatchObject({ key: 'dicom/s2/a', novelty: { similarTo: { slice: 40, row: 25, column: 50 } } });
    await act(async () => answer());
    await settle();
    const places = list('Similar places');
    expect(places.getAllByRole('listitem').map((item) => item.textContent)).toEqual(['2025-07-09, the rest of the organ, distance 3Go there', '2025-01-10, its earlier dates, distance 4.26Side by side', 'Another patient, distance 5']);
    reviewDicom.mockImplementationOnce(async () => ({ novelty: noveltyOf([]) }));
    await press('Find similar places');
    await settle();
    expect(side().getByText('No other place was found.')).toBeTruthy();
    reviewDicom.mockImplementationOnce(async () => { throw apiFailure(409, 'outside the organ'); });
    await press('Find similar places');
    await settle();
    expect(side().getByText(/outside the organ/)).toBeTruthy();
  });

  test('the other findings stay when the comparison by vectors is refused', async () => {
    const reviewDicom = async ({ mask: name, novelty }) => {
      if (novelty) throw apiFailure(409, 'too large for vectors');
      return reviewOf({ key: name, label: 'Liver' }, name.endsWith('Liver') ? [areaCandidate()] : []);
    };
    await openStation({ answers: { ...FEATURES, reviewDicom } });
    await analyse();
    expect(list('Other areas').getAllByRole('listitem')).toHaveLength(1);
    expect(side().getAllByText('The organ was not compared by vectors.')).toHaveLength(3);
    expect(side().getAllByText(/too large for vectors/)).toHaveLength(3);
    expect(side().queryByLabelText('Score map')).toBeNull();
  });

  test('the score map is drawn on the images that reach the organ', async () => {
    await openStation({ answers: { ...FEATURES, reviewDicom: reviewer(noveltyOf([unusualRegion()])) } });
    await analyse();
    await key('n');
    const maps = () => document.querySelectorAll('[data-scores="Liver"]').length;
    expect(maps()).toBe(0);
    await type('Score map', 'all');
    expect(maps()).toBe(3);
    expect(side().getByText('more unusual')).toBeTruthy();
    await type('Score map', 'self');
    expect(maps()).toBe(3);
    await type('2025-07-09, axial, position', '1');
    expect(maps()).toBe(2);
    await type('Score map', '');
    expect(maps()).toBe(0);
  });
});

describe('the collection of reference studies', () => {
  const collections = (...names) => ({ listImagingCollections: async () => names.map((name) => ({ name, canWrite: true })) });
  const configured = (referenceCollection) => globalThis.fetch.mockImplementation(async () => ({ ok: true, json: async () => ({ referenceCollection }) }));
  const open = async (answers) => {
    const reviewDicom = reviewer(noveltyOf([]), [areaCandidate()]);
    resetFeatures();
    stubClient(undefined, { ...FEATURES, reviewDicom, ...answers });
    render(<SignedIn title="Viewer" onEnd={vi.fn()} />);
    await settle();
    await type('Collection', 'scans');
    await type('Patient ID', 'subject-1');
    await press('Show studies');
    await press('Open the study of 2025-07-09');
    await settle();
    return reviewDicom;
  };

  test('is the one the operator named, and nobody else is compared with after choosing none', async () => {
    configured('normal');
    const reviewDicom = await open(collections('scans', 'normal', 'more'));
    const choice = screen.getByLabelText('Compare with reference collection');
    expect([choice.value, [...choice.options].map(({ textContent }) => textContent)]).toEqual(['normal', ['none', 'normal', 'more']]);
    await analyse();
    expect(reviewDicom.mock.calls[0][0].novelty).toEqual({ referenceCollection: 'normal' });
    await key('n');
    await press('Find similar places');
    expect(reviewDicom.mock.calls.at(-1)[0].novelty).toMatchObject({ referenceCollection: 'normal', similarTo: { slice: 40 } });
    await type('Compare with reference collection', '');
    await press('Find similar places');
    expect(reviewDicom.mock.calls.at(-1)[0].novelty).toEqual({ similarTo: { slice: 40, row: 25, column: 50 } });
    expect(side().getByText(/Choose a collection of reference studies/)).toBeTruthy();
  });

  test('is not used when the account cannot read it', async () => {
    configured('closed');
    const reviewDicom = await open(collections('scans', 'more'));
    expect(side().getByText(/^Your account cannot read the reference collection/)).toBeTruthy();
    await analyse();
    expect(reviewDicom.mock.calls[0][0].novelty).toEqual({});
  });
});

describe('scores on an image', () => {
  // Columns run to the left, rows to the back, slices to the head; 2 mm, 2 mm and 4 mm apart.
  const volume = { spacing: { column: 2, row: 2, slice: 4 }, axes: { column: { patient: 0, sign: 1 }, row: { patient: 1, sign: 1 }, slice: { patient: 2, sign: 1 } } };
  // Voxel (0, 0, 0) lies at the origin; the grid has one cube, scored 4, at x 24, y 16 and z 8.
  const bytes = new Uint8Array(4 * 3 * 2);
  bytes[(1 * 3 + 2) * 4 + 3] = 81;
  const novelty = { regions: [{ centre: { slice: 1, row: 3, column: 5 }, centreMm: [10, 6, 4] }], grid: { originMm: [0, 0, 0], stepMm: 8, dimensions: [4, 3, 2], scoreSteps: 20, scores: { self: btoa(String.fromCharCode(...bytes)) } } };
  const map = scoreMapOf({ novelty, candidates: [] });
  const side1 = (axis, step = 1) => ({ axis, start: step > 0 ? 0 : 99, step });
  const geometry = (across, down) => ({ width: 100, height: 100, across, down });

  test('lie where the cube is, also in a mirrored picture and in another plane', () => {
    const axial = scoresOnImage(map, 'self', { plane: 'axial', index: 2, volume, geometry: geometry(side1('column'), side1('row')) });
    expect([axial.width, axial.height, axial.values[2 * 4 + 3], axial.values.reduce((a, b) => a + b)]).toEqual([4, 3, 4, 4]);
    expect(axial.share.left).toBeCloseTo((-2 + 0.5) / 100);
    expect(axial.share.width).toBeCloseTo(0.16);
    const mirrored = scoresOnImage(map, 'all', { plane: 'axial', index: 2, volume, geometry: geometry(side1('column', -1), side1('row')) });
    expect(mirrored.values[2 * 4]).toBe(4);
    const coronal = scoresOnImage(map, 'self', { plane: 'coronal', index: 8, volume, geometry: geometry(side1('column'), side1('slice', -1)) });
    expect([coronal.width, coronal.height, coronal.values[3]]).toEqual([4, 2, 4]);
  });

  test('are left out where nothing places them', () => {
    const image = { plane: 'axial', index: 2, volume, geometry: geometry(side1('column'), side1('row')) };
    expect(scoresOnImage(map, 'prior', image)).toBeNull();
    expect(scoresOnImage(map, 'self', { ...image, index: 9 })).toBeNull();
    expect(scoresOnImage(map, 'self', { ...image, volume: { ...volume, axes: null } })).toBeNull();
    expect(scoresOnImage(map, 'self', { ...image, volume: { ...volume, spacing: { column: undefined } } })).toBeNull();
    expect(scoreMapOf({ novelty: { ...novelty, regions: [] }, candidates: [] })).toBeNull();
    expect(scoreMapOf({ candidates: [] })).toBeNull();
  });

  test('have a colour from 2 on, and a set of a newer server keeps its name', () => {
    const data = new Uint8ClampedArray(12);
    paintScores(data, [1, 2, 20]);
    expect([...data]).toEqual([255, 213, 79, 0, 255, 213, 79, 60, 255, 61, 0, 190]);
    expect(setText('atlas')).toBe('atlas');
  });
});
