// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { apiFailure, boxMesh, key, maskOf, openStation, patient, press, renderer, settle, stubStation, type, withFeatures } from '../../test/station-env';
import { denseFocus, reviewOf } from '../../test/review-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const SERIES = 'dicom/s2/a';
const earlier = denseFocus({ centre: { slice: 30.4, row: 20, column: 40 }, maxHu: 800, coreHu: 700 });
const found = denseFocus({ centre: { slice: 41.2, row: 26, column: 51 } });
const history = [{ centreMm: [12, -18, -38], dates: [
  { studyDate: '2025-01-10', seriesKey: 'dicom/s1/a', state: 'present', focus: earlier, displacementMm: 1 },
  { studyDate: '2025-07-09', seriesKey: SERIES, state: 'present', focus: denseFocus(), displacementMm: 0 },
] }];
const reviewDicom = async ({ key: series, mask }) => reviewOf({ key: mask, label: mask.endsWith('Right kidney') ? 'Right kidney' : 'other' }, [],
  series === SERIES && mask.endsWith('Right kidney') ? { denseFoci: [found], focusHistory: history } : {});
const store = async ({ key: series, name, focus, label = 'Right kidney focus 1' }) => maskOf(1, label, {
  key: `${series}/masks/${name ?? 'right-kidney-focus-1'}`, volumeMm3: 52.4, ...(focus && { sizeMm: [5, 4, 4.04], focus: { parentMask: focus.mask, centreMm: [12, -18, -38], maxDiameterMm: 5.2 } }),
});
const organs = () => within(screen.getByRole('region', { name: 'Organs' }));
const review = () => within(screen.getByRole('complementary'));
const openFocus = async (options) => {
  const opened = await openStation({ ...options, answers: { ...withFeatures({ dicomReview: true }), reviewDicom, segmentDicom: vi.fn(store), ...options?.answers } });
  await press('Analyse this date');
  await settle(10);
  await key('n');
  return opened;
};
const models = () => renderer.setModels.mock.calls.at(-1)[0];

describe('a dense focus as a mask of its own', () => {
  test('is stored on every date it was seen, belongs to its organ, and is shown alone or over time', async () => {
    const { client } = await openFocus();
    await press('Extract', review().getByLabelText('Name of the focus').closest('form') && within(review().getByLabelText('Name of the focus').closest('form')));
    await settle();
    expect(client.segmentDicom.mock.calls.map(([request]) => request)).toEqual([
      expect.objectContaining({ key: SERIES, label: undefined, name: undefined, focus: { mask: expect.stringMatching(/s2.*Right kidney$/), centre: { slice: 41.2, row: 26, column: 51 } } }),
      expect.objectContaining({ key: 'dicom/s1/a', focus: { mask: expect.stringMatching(/s1.*Right kidney$/), centre: { slice: 30.4, row: 20, column: 40 } } }),
    ]);
    expect(organs().getByText('Focus 1').closest('ul').closest('li').textContent).toMatch(/^Right kidney/);
    expect(organs().getByText('52 mm³, 5.2 mm')).toBeTruthy();
    // The organ lets the focus show, which has its own shape in place of the ball.
    expect(models().map(({ opacity }) => opacity)).toEqual([0.35, 0.35, 0.35, 1, 0.25]);
    await press('More about the right kidney focus 1');
    expect(organs().getByText('Diameters: 5 mm left to right, 4 mm head to feet (slices 1 mm apart), 4 mm front to back')).toBeTruthy();
    await press('Alone in 3D');
    expect(models()).toHaveLength(1);
    await press('The focus over time');
    await settle(20);
    expect(screen.getByRole('region', { name: 'Right kidney focus 1 over time' })).toBeTruthy();
    expect(screen.getByRole('combobox', { name: 'Window' }).selectedOptions[0].textContent).toBe('Dense foci');
    expect(document.querySelectorAll('[data-outline]')).toHaveLength(2);
  });

  test('is renamed, but not to a name in use', async () => {
    const { client } = await openFocus();
    const form = () => within(review().getByLabelText('Name of the focus').closest('form'));
    await press('Extract', form());
    await settle();
    expect(form().getByRole('button', { name: 'Rename' }).disabled).toBe(true);
    await type('Name of the focus', 'liver');
    expect(review().getByText('Another outline already has this name.')).toBeTruthy();
    await type('Name of the focus', 'Lower focus');
    await press('Rename', form());
    await settle();
    expect(client.segmentDicom.mock.calls.at(-2)[0]).toMatchObject({ label: 'Lower focus', name: 'right-kidney-focus-1' });
    expect(organs().getByText('Lower focus')).toBeTruthy();
    expect(organs().queryByText('Focus 1')).toBeNull();
  });

  test('says why it was not stored, and a reader sees stored ones only', async () => {
    await openFocus({ answers: { segmentDicom: async () => { throw apiFailure(409, 'too small'); } } });
    await press('Extract', within(review().getByLabelText('Name of the focus').closest('form')));
    expect(review().getAllByText(/too small/).length).toBeGreaterThan(0);
    cleanup();
    await openFocus({ readOnly: true });
    expect(review().queryByLabelText('Name of the focus')).toBeNull();
    cleanup();
    const timeline = patient();
    timeline.studies[1].series[0].masks.push(maskOf(2, 'Right kidney focus 1', { key: `${SERIES}/masks/x`, focus: { parentMask: `${SERIES}/masks/right-kidney`, centreMm: [12, -18, -38.5] } }));
    await openFocus({ readOnly: true, timeline });
    expect(review().getByRole('button', { name: 'Alone in 3D' })).toBeTruthy();
    expect(review().queryByLabelText('Name of the focus')).toBeNull();
  });

  test('is taken from a click where the review lists none', async () => {
    const timeline = patient();
    timeline.studies[1].series[0].masks[1].meanHu = undefined;
    const { client } = await openStation({ timeline, answers: { segmentDicom: vi.fn(store) } });
    const arm = async () => {
      await press('Extract a dense focus in it');
      expect(screen.getByText(/^Click the middle of the dense focus in the right kidney/)).toBeTruthy();
      await key('Enter');
      await settle();
    };
    await press('More about the right kidney');
    client.measureDicom.mockImplementation(async () => ({ statistics: null }));
    await arm();
    expect(screen.getByText(/^There is nothing dense here/)).toBeTruthy();
    await press('Cancel');
    client.measureDicom.mockImplementation(async () => ({ statistics: { max: 835 } }));
    await arm();
    expect(client.segmentDicom.mock.calls[0][0]).toMatchObject({ label: 'Right kidney focus 1', huMin: 435 });
    const prompt = within(screen.getByRole('region', { name: 'Extract an organ' }));
    expect(prompt.getByText(/^Right kidney focus 1: 52 mm³\./)).toBeTruthy();
    expect(prompt.queryByRole('button', { name: 'Add a point' })).toBeNull();
    await press('Keep', prompt);
    await press('More about the right kidney focus 1');
    expect(organs().getByText('Diameters: 40 mm left to right, 24 mm front to back, 30 mm head to feet')).toBeTruthy();
    await press('The right kidney focus 1 over time');
    await settle(20);
    expect(screen.getByText(/The review of its organ on this date/)).toBeTruthy();
    expect(within(screen.getByRole('region', { name: '2025-01-10' })).queryByRole('button')).toBeNull();
    await press('Back to the images');
    await press('Extract a dense focus in it');
    expect(screen.getByText(/^Click the middle/)).toBeTruthy();
    await press('Cancel');
  });

  test('a surface that cannot be read is said beside its size', async () => {
    const timeline = patient();
    timeline.studies[1].series[0].masks.push(maskOf(2, 'Stone', { key: `${SERIES}/masks/focus-spleen-1-2-3` }));
    await openStation({ timeline, answers: { fetchDicomSurface: async (url) => { if (url.includes('focus-spleen')) throw apiFailure(500, 'disk full'); return boxMesh(); } } });
    await press('More about the stone');
    expect(organs().getByText(/disk full/)).toBeTruthy();
    await act(async () => fireEvent.click(organs().getByRole('button', { name: 'Hide the stone' })));
  });
});
