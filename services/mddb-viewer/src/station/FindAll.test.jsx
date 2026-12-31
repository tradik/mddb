// @vitest-environment jsdom
// Everything the server can find in a series, asked for at once and listed by group.
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { cleanup, screen, within } from '@testing-library/react';
import { apiFailure, mask, openStation, patient, press, seriesOf, settle, studyOf, stubStation, timelineOf, withFeatures } from '../../test/station-env';
import { denseFocus, reviewOf } from '../../test/review-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const SERIES = 'dicom/s2/a';
const FOUND = [mask(2, 'Liver', { organ: 'liver', volumeMm3: 900000 }), mask(2, 'Sacrum', { organ: 'sacrum' }), mask(2, 'Stomach', { organ: 'stomach' }), mask(2, 'Pancreas, body and tail', { organ: 'pancreas' })];
const withMasks = (masks) => timelineOf([studyOf(2, '2025-07-09', [seriesOf(2, { masks })])]);
const ANSWER = {
  organs: [
    { organ: 'liver', label: 'Liver', status: 'found', maskKey: 'm' }, { organ: 'pancreas', label: 'Pancreas, body and tail', status: 'found', maskKey: 'p', caveats: ['The head is left out.'] },
    { organ: 'urinaryBladder', label: 'Urinary bladder', status: 'notFound', reason: 'notFound', message: 'nothing looks like it' }, { organ: 'leftLung', label: 'Left lung', status: 'notAssessable', reason: 'tooLong' },
    { organ: 'spleen', label: 'Spleen', status: 'notFound', message: 'nothing in its place' }, { organ: 'newOne', label: 'New structure', status: 'odd' },
  ],
  notLocated: [{ structure: 'duodenum', reason: 'it cannot be told from the bowel' }], caveats: ['An organ that was not found can still be there.'],
};
const FLAGS = withFeatures({ dicomOrgans: true, dicomLocate: true, dicomReview: true });
const group = (title) => within(screen.getByRole('region', { name: title }));
const open = async ({ masks = [], after = FOUND, answers, ...rest } = {}) => {
  let stored = masks;
  const findDicomOrgans = vi.fn(async () => { stored = after; return ANSWER; });
  const opened = await openStation({ timeline: withMasks(masks), answers: { ...FLAGS, getDicomTimeline: async () => withMasks(stored), findDicomOrgans, ...answers }, ...rest });
  return { ...opened, findDicomOrgans };
};

test('one press looks for all; each is found, not found or cannot be assessed, in its group', async () => {
  const { findDicomOrgans } = await open();
  expect(screen.queryByRole('button', { name: /^Extract all/ })).toBeNull();
  await press('Find all');
  await settle();
  expect(findDicomOrgans.mock.calls[0][0]).toEqual({ collection: 'scans', key: SERIES, organs: undefined, replace: undefined });
  expect(group('Solid organs').getByRole('button', { name: 'More about the liver' })).toBeTruthy();
  expect(group('Solid organs').getByText('not found: nothing in its place')).toBeTruthy();
  expect(group('Hollow organs').getByText('not found: nothing looks like it')).toBeTruthy();
  expect(group('Lungs').getByText('the search took too long')).toBeTruthy();
  expect(group('Other structures').getByText('New structure')).toBeTruthy();
  // Bones would cover the organs.
  expect(group('Bones').getByRole('button', { name: 'Show the sacrum' })).toBeTruthy();
  expect(group('Solid organs').getByRole('button', { name: 'Hide the liver' })).toBeTruthy();
  expect(screen.getByText('An organ that was not found can still be there.')).toBeTruthy();
  expect(screen.getByText('Not looked for (1)')).toBeTruthy();
  await press('More about the pancreas, body and tail');
  expect(screen.getByText('The head is left out.')).toBeTruthy();
  await press('Extract again');
  await settle();
  expect(findDicomOrgans.mock.calls[1][0]).toMatchObject({ organs: ['pancreas'], replace: true });
  await press(/^Urinary bladder.*Search again/);
  await settle();
  expect(findDicomOrgans.mock.calls[2][0]).toMatchObject({ organs: ['urinaryBladder'], replace: false });
});

test('the search can be stopped, and a failure says what to do; what was found by then is there', async () => {
  let finish;
  const { client } = await open({ answers: { getDicomTimeline: async () => withMasks(finish ? FOUND : []), findDicomOrgans: (_request, { signal }) => new Promise((_resolve, reject) => {
    finish = reject;
    signal.addEventListener('abort', () => reject(signal.reason));
  }) } });
  await press('Find all');
  expect(screen.getByText(/^Looking for the organs/)).toBeTruthy();
  expect(screen.getAllByText('being looked for…').length).toBe(5);
  await press('Stop the search');
  await settle();
  expect(screen.queryByText(/^Looking for the organs/)).toBeNull();
  expect(screen.getByRole('button', { name: 'More about the liver' })).toBeTruthy();
  await press('Find all');
  finish(apiFailure(409, 'too long', { error: 'too long', reason: 'tooLong' }));
  await settle();
  expect(screen.getByText(/The search took too long/)).toBeTruthy();
  expect(client.getDicomTimeline.mock.calls.length).toBeGreaterThan(2);
});

test('a reader sees the groups without buttons, and a model outline without an organ waits for a click', async () => {
  await open({ masks: FOUND, readOnly: true });
  expect(group('Bones').getByText('Sacrum')).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Find all' })).toBeNull();
  cleanup();
  await open({ masks: [mask(2, 'duodenum')] });
  await press('More about the duodenum');
  await press('Extract again');
  expect(screen.getByText(/Click inside the duodenum/)).toBeTruthy();
});

test('the review leaves out what is uneven by nature and says so; stones of the bladder and the pancreas are listed', async () => {
  const pancreasDensity = { bodyThicknessMm: 18, tailThicknessMm: 15, meanHu: 38, spleenMeanHu: 50, pancreasMinusSpleenHu: -12, uncertainty: {}, beyondMeasurementError: {}, caveats: ['Small lesions cannot be seen.'] };
  const reviewDicom = vi.fn(async ({ mask: key }) => {
    const { label } = [...FOUND, BLADDER].find((item) => item.key === key);
    return reviewOf({ key, label }, [], { ...(label === BLADDER.label && { denseFoci: [denseFocus({ suggestion: 'possibleBladderStone' })] }), ...(label.startsWith('Pancreas') && { pancreasDensity }) });
  });
  const BLADDER = mask(2, 'Urinary bladder', { organ: 'urinaryBladder' });
  await open({ masks: [...FOUND, BLADDER], answers: { reviewDicom } });
  expect(screen.getByText(/^The stomach, the lungs and the bones are not searched/)).toBeTruthy();
  await press('Analyse this date');
  await settle(20);
  expect(reviewDicom.mock.calls.map(([request]) => request.mask)).toEqual([FOUND[0], FOUND[3], BLADDER].map(({ key }) => key));
  expect(within(screen.getByRole('region', { name: 'Possible stones' })).getByText(/Possible bladder stone/)).toBeTruthy();
  const pancreas = within(screen.getByRole('region', { name: 'Pancreas, 2025-07-09' }));
  expect(pancreas.getByText('Thickness of the body').parentElement.textContent).toContain('18 mm');
  expect(pancreas.getByText('Pancreas minus spleen').parentElement.textContent).toMatch(/12 HU/);
  expect(pancreas.getByText('Small lesions cannot be seen.')).toBeTruthy();
});

test('without the flag the list stays as it was', async () => {
  await openStation({ timeline: patient(), answers: withFeatures({ dicomLocate: true }) });
  expect(screen.queryByRole('region', { name: 'Solid organs' })).toBeNull();
  expect(screen.queryByRole('button', { name: 'Find all' })).toBeNull();
});
