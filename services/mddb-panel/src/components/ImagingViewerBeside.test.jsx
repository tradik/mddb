// @vitest-environment jsdom
// Two dates side by side in the viewer: how they move together, and what is
// said while one is not there.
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
const viewer = () => screen.getByRole('dialog', { name: 'Studies of subject-1' });
const button = (name) => within(viewer()).getByRole('button', { name });
const press = (name) => act(async () => fireEvent.click(button(name)));
const pane = (name) => screen.getByRole('application', { name: `${name} image` });
const slider = (name) => screen.getByRole('slider', { name: `${name}, position` });
const sliders = (...names) => names.map((name) => slider(name).value);
const position = (date) => screen.getByLabelText(`Position, ${date}`).textContent;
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

describe('two dates side by side', () => {
  const beside = async (first, second) => {
    await open(studies(first, second));
    await press(/^Side by side/);
    await settle();
  };
  const both = (plane = 'Axial') => sliders(`${plane}, 2025-01-10`, `${plane}, 2025-07-09`);

  test('move together by millimetres when the series share a frame and a grid', async () => {
    await beside();
    expect(screen.getByText(/^Matched by slice position in millimetres/)).toBeTruthy();
    expect(both()).toEqual(['41', '40']); // the second scan ends at -41 mm
    fireEvent.keyDown(pane('Axial, 2025-01-10'), { key: 'PageDown' });
    fireEvent.keyDown(pane('Axial, 2025-01-10'), { key: 'PageDown' });
    expect(both()).toEqual(['21', '21']);
    fireEvent.keyDown(pane('Axial, 2025-07-09'), { key: 'ArrowUp' });
    expect(both()).toEqual(['22', '22']);
    await settle();
    expect(position('2025-07-09')).toContain('22/40');
  });

  test('otherwise by share of the scanned range, and the page says so', async () => {
    await beside({}, { frameOfReferenceUid: 'other' });
    expect(screen.getByText(/^Matched by share of the scanned range only/)).toBeTruthy();
    fireEvent.keyDown(pane('Axial, 2025-01-10'), { key: 'End' });
    expect(both()).toEqual(['80', '40']);
  });

  test('the lock can be opened, and closing it brings the second back', async () => {
    await beside({}, { frameOfReferenceUid: 'other' });
    await press('Move together');
    expect(screen.getByText('Each series moves on its own.')).toBeTruthy();
    fireEvent.keyDown(pane('Axial, 2025-01-10'), { key: 'Home' });
    expect(both()).toEqual(['1', '21']);
    await press('Move together');
    expect(both()).toEqual(['1', '1']);
  });

  test('both show the same plane; the second goes with the same button', async () => {
    await beside();
    await press('Sagittal');
    expect(both('Sagittal')).toEqual(['101', '101']);
    expect(within(viewer()).queryByRole('button', { name: /Show only/ })).toBeNull();
    await press(/^Side by side/);
    expect(screen.getAllByRole('application')).toHaveLength(3);
  });

  test('a series still being read says so, a refused one says why', async () => {
    vi.mocked(client.getDicomImage).mockImplementation((request) => (request.key === 'dicom/s2/a' ? new Promise(() => {}) : answerImage(COUNTS)(request)));
    await beside();
    expect(screen.getByText('Reading the series…')).toBeTruthy();
    fireEvent.keyDown(pane('Axial, 2025-01-10'), { key: 'Home' });
    expect(slider('Axial, 2025-01-10').value).toBe('1');
    cleanup();
    vi.mocked(client.getDicomImage).mockImplementation((request) => (request.key === 'dicom/s2/a' ? Promise.reject(apiFailure(500, 'damaged')) : answerImage(COUNTS)(request)));
    await beside();
    expect(within(viewer()).getByRole('alert').textContent).toBe('The request faileddamaged');
  });
});
