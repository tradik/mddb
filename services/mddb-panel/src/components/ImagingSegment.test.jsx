// @vitest-environment jsdom
// Marking a structure in the viewer: points at the crosshair, the form, the
// request, and the mask or the refusal that comes back.
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { apiFailure, maskOf, seriesOf, studyOf, timelineOf } from '../../test/imaging-fixtures.js';
import { answerImage, stubViewerEnv } from '../../test/viewer-env.js';

vi.mock('../lib/mddb-client', () => ({
  default: { getDicomImage: vi.fn(), segmentDicom: vi.fn(), measureDicom: vi.fn(async () => ({ unit: 'HU' })), listFeatures: vi.fn(async () => ({ features: [] })) },
}));

const { default: client } = await import('../lib/mddb-client');
const { default: ImagingWorkspace } = await import('./ImagingWorkspace');

const settle = () => act(() => vi.advanceTimersByTimeAsync(400));
const set = () => screen.getByRole('button', { name: 'Segment from this point' });
const area = (plane = 'Axial') => screen.getByRole('application', { name: `${plane} image` });
const key = (name, plane) => fireEvent.keyDown(area(plane), { key: name });
const form = () => screen.getByRole('form', { name: 'Region from the points' });
const change = (label, value) => fireEvent.change(within(form()).getByLabelText(label), { target: { value } });
const points = () => within(form()).queryAllByRole('listitem').map((li) => li.firstChild.textContent);
const submit = () => act(async () => fireEvent.click(screen.getByRole('button', { name: 'Create mask' })));
const open = async (patch = {}) => {
  render(<ImagingWorkspace timeline={timelineOf([studyOf(1, '2025-01-10', [seriesOf(1, patch), seriesOf(2)])])} />);
  fireEvent.click(screen.getByRole('button', { name: 'Open study 2025-01-10 in viewer' }));
  await settle();
  fireEvent.click(screen.getByRole('tab', { name: 'Masks' }));
};

beforeEach(() => {
  vi.useFakeTimers();
  stubViewerEnv();
  vi.mocked(client.getDicomImage).mockReset().mockImplementation(answerImage({}));
  vi.mocked(client.segmentDicom).mockReset().mockResolvedValue(maskOf(1, 'left', { sdHu: 9, minHu: 1, maxHu: 70, caveats: ['Check the outline.'] }));
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe('placing points', () => {
  test('the button and Enter set the place of the crosshair, each place once', async () => {
    await open();
    expect(screen.getByText('Crosshair at slice 41, row 51, column 101. Points set: 0.')).toBeTruthy();
    fireEvent.click(set());
    key('Enter');
    key('ArrowUp', 'Coronal');
    key('Enter', 'Sagittal');
    expect(points()).toEqual(['1. slice 41, row 51, column 101', '2. slice 41, row 52, column 101']);
  });

  test('a point is drawn with its number in each plane that runs through it', async () => {
    await open();
    const drawn = () => ['Axial', 'Coronal', 'Sagittal'].map((plane) => [...area(plane).querySelectorAll('text')].map((t) => t.textContent).join());
    fireEvent.click(set());
    expect(drawn()).toEqual(['1', '1', '1']);
    key('ArrowRight');
    await settle();
    key('Enter');
    expect(drawn()).toEqual(['2', '1,2', '1,2']);
    fireEvent.click(screen.getByRole('button', { name: 'Remove point 1' }));
    expect(points()).toEqual(['1. slice 42, row 51, column 101']);
    expect(document.activeElement.textContent).toBe('Points');
    fireEvent.click(screen.getByRole('tab', { name: 'Measure' }));
    expect(drawn()).toEqual(['', '', '']); // only while the tab is open
    key('Enter');
    fireEvent.click(screen.getByRole('tab', { name: 'Masks' }));
    expect(points()).toHaveLength(1);
  });

  test('another series starts without points', async () => {
    await open();
    fireEvent.click(set());
    fireEvent.click(screen.getAllByRole('button', { name: /^Open CT/ })[1]);
    await settle();
    expect(points()).toEqual([]);
  });

  test.each([
    ['an X-ray', { modality: 'DX', calibrated: false, sliceCount: 900 }],
    ['a CT without calibrated values', { calibrated: false, sliceCount: 900 }],
  ])('%s has no such tool', async (_name, patch) => {
    await open(patch);
    expect(screen.queryByRole('button', { name: 'Segment from this point' })).toBeNull();
    expect(key('Enter')).toBe(true);
  });
});

describe('the request', () => {
  test('needs a point and a label; starts with a tolerance', async () => {
    await open();
    const create = screen.getByRole('button', { name: 'Create mask' });
    expect(screen.getByText('Set at least one point inside the structure.')).toBeTruthy();
    change('Label', 'left');
    expect(create.disabled).toBe(true);
    key('Enter');
    change('Label', '  ');
    expect(create.disabled).toBe(true);
    change('Label', ' left ');
    expect(screen.getByLabelText('Label').maxLength).toBe(64);
    change('Tolerance, ± HU', '45');
    await submit();
    expect(client.segmentDicom).toHaveBeenCalledWith({
      collection: 'scans', key: 'dicom/s1/a', label: 'left', seeds: [{ slice: 40, row: 50, column: 100 }], tolerance: 45, openingRadius: 0,
    }, { signal: expect.any(AbortSignal) });
  });

  test('a range, an opening radius and some slices', async () => {
    await open();
    key('Enter');
    change('Label', 'left');
    fireEvent.click(screen.getByLabelText('From a lowest to a highest value'));
    fireEvent.click(within(form()).getByRole('button', { name: '100..300' }));
    change('Highest value, HU', '250');
    change('Opening radius, voxels', '2');
    fireEvent.click(screen.getByLabelText('Only in some slices'));
    expect([screen.getByLabelText('First slice').value, screen.getByLabelText('Last slice').value]).toEqual(['31', '51']);
    change('First slice', '');
    expect(screen.getByLabelText('Last slice').min).toBe('1');
    change('First slice', '25');
    change('Last slice', '35');
    await submit();
    expect(client.segmentDicom.mock.calls[0][0]).toMatchObject({ huMin: 100, huMax: 250, openingRadius: 2, slices: { start: 24, end: 35 } });
    expect(client.segmentDicom.mock.calls[0][0].tolerance).toBeUndefined();
    fireEvent.click(screen.getByLabelText('Only in some slices'));
    fireEvent.click(screen.getByLabelText('Close to the value at the points'));
    await submit();
    expect(client.segmentDicom.mock.calls[1][0].slices).toBeUndefined();
    expect(client.segmentDicom.mock.calls[1][0].tolerance).toBe(30);
  });
});

describe('the outcome', () => {
  const run = async () => {
    await open();
    key('Enter');
    change('Label', 'left');
    await submit();
  };

  test('a stored mask is shown with its numbers and caveats, and outlined in every plane', async () => {
    await run();
    const result = within(form());
    expect(result.getByText('Mask stored as a candidate for review. Check its outline on every slice.')).toBeTruthy();
    for (const text of ['left', '151,000 voxels', 'Volume 96,640 mm³', 'Mean 32.5 HU', 'Check the outline.']) expect(result.getByText(text)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Show outline: left' }).getAttribute('aria-pressed')).toBe('true');
    await settle();
    for (const plane of ['Axial image 41 of 80', 'Coronal image 51 of 100', 'Sagittal image 101 of 200']) {
      expect(screen.getByRole('img', { name: `${plane}, window 50/350, outline of the mask "left"` })).toBeTruthy();
    }
    expect(client.getDicomImage.mock.calls.at(-1)[0]).toMatchObject({ mask: 'dicom/s1/a/masks/left' });
    expect(client.getDicomImage.mock.calls.at(-1)[0].outline).toBeUndefined();
  });

  test('a running request', async () => {
    vi.mocked(client.segmentDicom).mockReturnValue(new Promise(() => {}));
    await run();
    expect(screen.getByRole('button', { name: 'Growing the region…' }).disabled).toBe(true);
  });

  test.each([[true, ' voxels, the most allowed.'], [false, ' voxels.']])('a region without a bound is explained (limit reached: %s)', async (limitReached, end) => {
    vi.mocked(client.segmentDicom).mockRejectedValue(apiFailure(409, '', {
      error: 'the region is not bounded', report: { min: -10, max: 70, voxels: 8000000, limitReached, borderFraction: 0.314 },
    }));
    await run();
    const text = screen.getByRole('alert').textContent;
    expect(text).toContain(`With values from -10 to 70 HU it reached 8,000,000${end} 31.4 % of its surface`);
    expect(text).toContain('Narrow the value range, raise the opening radius or limit the slices');
    expect(text).toContain('the region is not bounded');
    expect(text).not.toContain('{');
    expect(screen.getByText('No masks stored.')).toBeTruthy();
  });

  test.each([
    [400, 'the value at a seed lies outside the range', 'The server did not accept these values'],
    [409, 'the import of this series is not finished', 'Not available for this series'],
  ])('another refusal (%i) keeps the words of the server', async (status, detail, title) => {
    vi.mocked(client.segmentDicom).mockRejectedValue(apiFailure(status, detail));
    await run();
    expect(screen.getByRole('alert').textContent).toBe(title + detail);
  });

  test('an error without a body', async () => {
    vi.mocked(client.segmentDicom).mockRejectedValue(apiFailure(409, 'x', null));
    await run();
    expect(screen.getByRole('alert').textContent).toContain('API Error (409): x');
  });
});
