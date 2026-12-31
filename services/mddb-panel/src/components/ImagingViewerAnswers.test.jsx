// @vitest-environment jsdom
// What the viewer makes of the server's answers: warnings, refusals, a busy or
// older server, the value at the crosshair and the 3D surface.
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { apiFailure, seriesOf, studyOf, timelineOf } from '../../test/imaging-fixtures.js';
import { answerImage, stubViewerEnv } from '../../test/viewer-env.js';

vi.mock('../lib/mddb-client', () => ({
  default: { getDicomImage: vi.fn(), measureDicom: vi.fn(), listFeatures: vi.fn(async () => ({ features: [] })), dicomSurfaceUrl: ({ key }) => key, fetchDicomSurface: vi.fn() },
}));

const { default: client } = await import('../lib/mddb-client');
const { default: ImagingWorkspace } = await import('./ImagingWorkspace');

const COUNTS = { 'dicom/s1/a': 80, 'dicom/s2/a': 40 };
const settle = (ms = 400) => act(() => vi.advanceTimersByTimeAsync(ms));
const studies = (first = {}, second = {}) => [
  studyOf(1, '2025-01-10', [seriesOf(1, first), seriesOf(9, { hasPixels: false, sliceCount: 2, description: 'Report' })]),
  studyOf(2, '2025-07-09', [seriesOf(2, { sliceCount: 40, ...second })]),
];
const pane = (name) => screen.getByRole('application', { name: `${name} image` });
const position = () => screen.getByLabelText('Position, 2025-01-10').textContent;
const open = async (list = studies(), date = '2025-01-10') => {
  render(<ImagingWorkspace timeline={timelineOf(list)} />);
  const opener = screen.getByRole('button', { name: `Open study ${date} in viewer` });
  opener.focus();
  fireEvent.click(opener);
  await settle();
};

beforeEach(() => {
  vi.useFakeTimers();
  stubViewerEnv();
  vi.mocked(client.getDicomImage).mockReset().mockImplementation(answerImage(COUNTS));
  vi.mocked(client.measureDicom).mockReset().mockResolvedValue({ statistics: { mean: 43 }, unit: 'HU' });
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe('what the server says', () => {
  test('a warning is shown once, as the server wrote it', async () => {
    vi.mocked(client.getDicomImage).mockImplementation(answerImage(COUNTS, { warning: 'May identify a person.' }));
    await open();
    expect(screen.getAllByText('May identify a person.')).toHaveLength(1);
  });

  test('a plane it cannot draw is explained in its place, and can be asked for again', async () => {
    const refuse = (request) => (request.plane === 'coronal' ? Promise.reject(apiFailure(409, 'slices are missing')) : answerImage(COUNTS)(request));
    vi.mocked(client.getDicomImage).mockImplementation(refuse);
    await open();
    const coronal = within(screen.getByRole('region', { name: 'Coronal' }));
    expect(coronal.getByRole('alert').textContent).toBe('Not available for this seriesslices are missing');
    expect(screen.getByRole('img', { name: /^Axial/ })).toBeTruthy();
    vi.mocked(client.getDicomImage).mockImplementation(answerImage(COUNTS));
    fireEvent.click(coronal.getByRole('button', { name: 'Try again' }));
    await settle();
    expect(coronal.queryByRole('alert')).toBeNull();
    expect(coronal.getByRole('img')).toBeTruthy();
  });

  test('an older server draws axial slices only', async () => {
    vi.mocked(client.getDicomImage).mockImplementation(({ plane: _plane, ...request }) => answerImage(COUNTS, { origin: null, stepX: null, stepY: null, pixelWidthMm: null, pixelHeightMm: null })(request));
    await open();
    expect(screen.getByRole('img', { name: /^Axial/ })).toBeTruthy();
    expect(within(screen.getByRole('region', { name: 'Sagittal' })).getByRole('alert').textContent).toBe('This server cannot do this yetThis server draws axial slices only.');
  });

  test('without the last slice the position along the scan is left out', async () => {
    vi.mocked(client.getDicomImage).mockImplementation((request) => (request.maxSize && request.index === 79 ? Promise.reject(apiFailure(500, 'damaged')) : answerImage(COUNTS)(request)));
    await open();
    expect(position()).toContain('41/80, 51/100, 101/200');
    expect(position()).not.toContain('Slice position');
  });

  test('a pane without a size draws nothing', async () => {
    vi.stubGlobal('ResizeObserver', class {
      constructor(callback) { this.callback = callback; }
      observe() { this.callback([{ contentRect: { width: 0, height: 0 } }]); }
      disconnect() {}
    });
    await open();
    expect(screen.queryByRole('img', { name: /^Axial/ })).toBeNull();
  });

  test('a busy server gets time, and the page says so', async () => {
    await open();
    vi.mocked(client.getDicomImage).mockRejectedValueOnce(Object.assign(apiFailure(503, 'busy'), { retryAfter: 2 }));
    fireEvent.keyDown(pane('Axial'), { key: 'Home' });
    await settle();
    expect(screen.getByText('The server is busy. The images follow in a moment.')).toBeTruthy();
    await settle(2000);
    expect(screen.queryByText(/server is busy/)).toBeNull();
    expect(screen.getByRole('img', { name: /^Axial image 1 of 80/ })).toBeTruthy();
  });

  test.each([
    ['outside the image', { unit: 'HU' }, 'Value: outside the scanned area'],
    ['not calibrated', { statistics: { mean: 7 }, unit: '' }, 'Value 7 (not calibrated)'],
  ])('the value at the crosshair: %s', async (_name, answer, text) => {
    vi.mocked(client.measureDicom).mockResolvedValue(answer);
    await open();
    expect(position()).toContain(text);
  });

  test('a value that cannot be read, and one still to come', async () => {
    vi.mocked(client.measureDicom).mockRejectedValue(apiFailure(409, 'no'));
    await open();
    expect(position()).toContain('Value not read: Not available for this series: no');
    cleanup();
    vi.mocked(client.measureDicom).mockReturnValue(new Promise(() => {}));
    await open();
    expect(position()).toContain('Value …');
  });
});

describe('the 3D surface', () => {
  const surface = () => within(screen.getByRole('region', { name: '3D surface' }));

  test('is built on request for the open series, with the notice about a face before it', async () => {
    vi.mocked(client.fetchDicomSurface).mockRejectedValue(apiFailure(409, 'too many triangles'));
    await open(studies({ recognizable: 'yes' }));
    expect(surface().getByText(/can identify the person/)).toBeTruthy();
    fireEvent.click(surface().getByRole('button', { name: '100..300' }));
    await act(async () => fireEvent.click(surface().getByRole('button', { name: 'Build 3D view' })));
    await vi.waitFor(() => surface().getByText(/too many triangles/));
    expect(surface().getByText(/Range shown: 100 to 300 HU/)).toBeTruthy();
    expect(client.fetchDicomSurface.mock.calls.map(([url]) => url)).toEqual(['dicom/s1/a']);
    fireEvent.click(surface().getByRole('button', { name: 'Change range' }));
    expect(surface().getByRole('button', { name: 'Build 3D view' })).toBeTruthy();
  });
});
