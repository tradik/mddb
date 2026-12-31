// @vitest-environment jsdom
// The station with series, files and servers that are not what one hopes for.
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { answerImage, apiFailure, boxMesh, key, mask, openStation, patient, press, renderer, seriesOf, settle, studyOf, stubStation, timelineOf, type } from '../../test/station-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const AXIAL = { name: '2025-07-09, axial, image' };

const overTime = async (options) => {
  const opened = await openStation(options);
  await press('The liver over time');
  await settle(20);
  return opened;
};
const withLiver = (n, date, patch = {}, study = {}) => studyOf(n, date, [seriesOf(n, { masks: [mask(n, 'Liver')], ...patch })], study);
const two = (patch) => timelineOf([withLiver(1, '2025-01-10', patch), withLiver(2, '2025-07-09')]);

test('an X-ray has its own presets and says that no scale is stored', async () => {
  const xray = seriesOf(2, { modality: 'DX', calibrated: false, sliceCount: 1 });
  const answers = { getDicomImage: async (request) => answerImage({ [xray.key]: 1 }, { pixelWidthMm: null, pixelHeightMm: null, unit: '' })(request) };
  await openStation({ timeline: timelineOf([withLiver(1, '2025-01-10'), studyOf(2, '2025-07-09', [xray])]), answers });
  expect(screen.getByText('No scale stored')).toBeTruthy();
  await press('More contrast');
  await press('As stored');
  await press('Measure a distance');
  await key('Enter');
  await press('Two dates side by side');
  expect(screen.getAllByRole('application')).toHaveLength(2);
});

test('large images are asked for in full, and places without a scale are left out', async () => {
  const { client } = await openStation({ answers: { getDicomImage: async (request) => answerImage({}, { rows: 3000, columns: 2000 })(request) } });
  expect(client.getDicomImage.mock.calls.some(([{ maxSize }]) => maxSize === 2048)).toBe(true);
  expect(screen.getAllByText(/mm from edge/).length).toBeGreaterThan(0);
  cleanup();
  await openStation({ timeline: two({ pixelSpacing: undefined }), date: '2025-01-10' });
  expect(screen.queryAllByText(/mm from edge/)).toHaveLength(0);
});

test('keys and drags wait for the first image', async () => {
  await openStation({ answers: { getDicomImage: async (request) => (request.maxSize === 16 ? answerImage({})(request) : new Promise(() => {})) } });
  const pane = screen.getByRole('application', AXIAL);
  await act(async () => fireEvent.pointerDown(pane, { button: 0, pointerId: 1, clientX: 200, clientY: 210 }));
  await key('ArrowLeft', { shiftKey: true });
  await press('Measure a distance');
  await key('Enter');
  expect(screen.getByRole('slider', { name: '2025-07-09, axial, position' }).value).toBe('41');
});

test('another organ replaces the one that is still being placed', async () => {
  const { client } = await openStation();
  const held = [];
  const surface = client.fetchDicomSurface.getMockImplementation();
  client.fetchDicomSurface.mockImplementation(() => new Promise((resolve) => { held.push(resolve); }));
  await press('The liver over time');
  client.fetchDicomSurface.mockImplementation(surface);
  await act(async () => fireEvent.change(screen.getByRole('combobox', { name: 'Show' }), { target: { value: 'Left kidney' } }));
  await act(async () => held.forEach((resolve) => resolve(boxMesh())));
  await settle(20);
  expect(document.querySelectorAll('[data-outline]')).toHaveLength(2);
  await press(/^Spleen/);
  expect(screen.getByRole('region', { name: 'Extract an organ' })).toBeTruthy();
});

test('another study shows all its series on request', async () => {
  const timeline = timelineOf([studyOf(1, '2025-01-10', [seriesOf(1), seriesOf(1, { key: 'dicom/s1/b', sliceCount: 20 })]), withLiver(2, '2025-07-09')]);
  await openStation({ timeline });
  await press('All 2 series');
  expect(within(screen.getByRole('region', { name: 'Study of 2025-01-10' })).getAllByRole('listitem')).toHaveLength(2);
});

test('a busy server is named while the images wait', async () => {
  const { client } = await openStation();
  client.getDicomImage.mockImplementation(async () => { throw Object.assign(apiFailure(429, 'slow down'), { retryAfter: 60 }); });
  await key('Home');
  await settle();
  expect(screen.getByText(/The server is busy/)).toBeTruthy();
});

test('Escape and another tool end a click for an organ, and every organ found leaves nothing to extract', async () => {
  await openStation();
  await press(/^Spleen/);
  await key('Escape');
  expect(screen.queryByRole('region', { name: 'Extract an organ' })).toBeNull();
  await press(/^Spleen/);
  await press('Open CR · CHEST · 1 image · kernel K40, 2025-07-09');
  expect(screen.queryByRole('region', { name: 'Extract an organ' })).toBeNull();
});

test('the 3D view can be active, and a second date can be shown over an organ that is hidden', async () => {
  await openStation();
  const view = screen.getByRole('region', { name: '3D view' });
  await act(async () => fireEvent.pointerDown(view));
  await act(async () => fireEvent.focus(within(view).getByRole('img')));
  expect(view.className).toContain('outline-mark');
  await press('Lay one date over the other');
  await act(async () => fireEvent.click(screen.getByRole('checkbox', { name: /Organ outlines/ })));
  await act(async () => fireEvent.click(screen.getByRole('checkbox', { name: /Organ outlines/ })));
  await press('Hide the left kidney');
});

test.each([
  ['a series scanned at an angle', { orientation: undefined }, {}, /scanned at an angle/],
  ['an empty outline', {}, { fetchDicomSurface: async (url) => (url.includes('s1') ? { empty: true, meta: {} } : boxMesh()) }, /outline of this organ is empty/],
  ['a surface that misses its slice', {}, { fetchDicomSurface: async (url) => (url.includes('s1') ? { ...boxMesh(), positions: new Float32Array(3) } : boxMesh()) }, /could not be placed/],
])('over time, %s is named and the other date is shown', async (_name, patch, answers, message) => {
  await overTime({ timeline: two(patch), answers });
  expect(screen.getByText(message)).toBeTruthy();
  expect(document.querySelectorAll('[data-outline]')).toHaveLength(1);
});

test('over time, slices beyond the scan stay black and one date fills the grid', async () => {
  const timeline = timelineOf([studyOf(1, '2025-01-10', [seriesOf(1, { modality: 'CR', sliceCount: 1 })]), withLiver(2, '2025-07-09')]);
  await overTime({ timeline, answers: { fetchDicomSurface: async () => boxMesh([10, -20, -75]) } });
  expect(document.querySelectorAll('[data-outline]')).toHaveLength(1);
  expect(screen.getAllByRole('application')).toHaveLength(1);
});

test('a stored conclusion comes back, and a direction that points at the viewer has no label', async () => {
  const timeline = patient();
  timeline.studies[1].series[0].findings = [{ key: 'dicom/s2/a/findings/conclusion-liver', text: 'Stored before.', source: 'clinician', reviewStatus: 'written' }];
  renderer.view.camera = { ...renderer.view.camera, yaw: 0, pitch: 0 };
  await overTime({ timeline, readOnly: true });
  expect(within(screen.getByRole('region', { name: 'Liver over time' })).getByText('Stored before.')).toBeTruthy();
  expect(screen.queryByText('Back')).toBeNull();
  await type('Scale', '2');
});
