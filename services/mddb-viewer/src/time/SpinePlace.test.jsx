// @vitest-environment jsdom
// A place carried from one date to the others by the spine.
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { apiFailure, mask, openStation, patient, press, seriesOf, settle, studyOf, stubStation, timelineOf } from '../../test/station-env';
import { spineComparison, systemAnswers } from '../../test/systems-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const bare = (patch = {}) => timelineOf([studyOf(1, '2025-01-10', [seriesOf(1, patch)]), studyOf(2, '2025-07-09', [seriesOf(2)])]);
const show = async () => {
  await press('This place on all dates');
  await settle(20);
};
const outline = (date) => within(screen.getByRole('region', { name: date }));

test('far from every organ the spine is offered, and then says where the place lies', async () => {
  const { client } = await openStation({ timeline: bare(), answers: systemAnswers() });
  await show();
  expect(screen.getByText(/which is only approximate/)).toBeTruthy();
  await press('Use the spine');
  await settle(30);
  expect(client.getDicomSpine).toHaveBeenCalledWith({ collection: 'scans', key: 'dicom/s2/a' }, expect.anything());
  expect(screen.getByText('The place chosen on 2025-07-09, carried to the other dates by the spine. The nearest vertebra is L2.')).toBeTruthy();
  expect(outline('2025-01-10').getByText('by the spine')).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Use the spine' })).toBeNull();
});

test('a measured spine is used by itself, also from one of its places', async () => {
  await openStation({ timeline: bare(), answers: systemAnswers({ compareDicomSpine: async () => ({ comparison: spineComparison({ matchedBy: 'shape' }) }) }) });
  await press(/Measure the spine$/);
  await settle(12);
  await press(/^1\. Height of the vertebral body, L1/);
  await press('The same place on every date');
  await settle(30);
  expect(screen.getByText(/The nearest vertebra is L1\.$/)).toBeTruthy();
  expect(outline('2025-01-10').getByText('by the spine, whose levels were matched by their shape')).toBeTruthy();
});

test('inside an organ the organ carries the place', async () => {
  await openStation({ answers: systemAnswers() });
  await press(/Measure the spine$/);
  await settle(12);
  await show();
  expect(screen.getByText(/carried to the other dates by the (left|right) kidney/)).toBeTruthy();
});

test('a spine that cannot be measured or compared leaves the position in the scan', async () => {
  const refuse = async () => { throw apiFailure(422, 'no spine', { error: 'no spine', reason: 'noSpine' }); };
  const answers = systemAnswers({ getDicomSpine: refuse, compareDicomSpine: refuse });
  const { client } = await openStation({ timeline: bare(), answers });
  await show();
  await press('Use the spine');
  await settle(12);
  expect(screen.getByRole('alert')).toBeTruthy();
  expect(screen.getByText(/which is only approximate/)).toBeTruthy();
  client.getDicomSpine.mockImplementation(systemAnswers().getDicomSpine);
  await press('Use the spine');
  await settle(30);
  expect(outline('2025-01-10').getByText(/Placed by the position in the scan only/)).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Use the spine' })).toBeNull();
});

test('a date scanned at an angle is not placed by the spine', async () => {
  await openStation({ timeline: bare({ orientation: [0.8, 0.6, 0, 0, 0, 1] }), answers: systemAnswers() });
  await show();
  await press('Use the spine');
  await settle(30);
  expect(screen.getByText(/scanned at an angle/)).toBeTruthy();
});

test('a place beside the spine says how far away it is', async () => {
  const timeline = patient();
  timeline.studies[1].series[0].masks = [mask(2, 'Liver')];
  await openStation({ timeline, answers: { ...systemAnswers(), fetchDicomSurface: async () => { throw apiFailure(500, 'broken'); } } });
  await press(/Measure the spine$/);
  await settle(12);
  const slider = screen.getByRole('slider', { name: '2025-07-09, sagittal, position' });
  await act(async () => fireEvent.change(slider, { target: { value: '150' } }));
  await show();
  expect(screen.getByText(/The nearest vertebra is L2, about \d+ mm away, which is less exact than beside it\.$/)).toBeTruthy();
  await press('One study');
  await act(async () => fireEvent.change(screen.getByRole('slider', { name: '2025-07-09, sagittal, position' }), { target: { value: '131' } }));
  await show();
  expect(screen.getByText(/The nearest vertebra is L2, about \d+ mm away\.$/)).toBeTruthy();
});
