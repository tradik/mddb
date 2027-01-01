// @vitest-environment jsdom
// Masks in the viewer: the list of a series with its actions, their 3D view and
// the notice about series that show a face.
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { apiFailure, maskOf, seriesOf, studyOf, timelineOf } from '../../test/imaging-fixtures.js';
import { answerImage, stubViewerEnv } from '../../test/viewer-env.js';

vi.mock('../lib/mddb-client', () => ({
  default: {
    listFeatures: vi.fn(async () => ({ features: [] })), getDicomImage: vi.fn(), measureDicom: vi.fn(), deleteDocument: vi.fn(), fetchDicomSurface: vi.fn(),
    dicomSurfaceUrl: ({ key, mask, huMin }) => `${key}|${mask}|${huMin}`,
  },
}));

const { default: client } = await import('../lib/mddb-client');
const { default: ImagingWorkspace } = await import('./ImagingWorkspace');

const NOTICE = 'This series shows a head or face. A 3D model of it can identify the person.';
const measured = { slices: { start: 0, end: 60 }, voxels: 1234, padding: 0, calibrated: true, unit: 'HU', geometryIssues: [], intervals: [] };
const left = maskOf(2, 'left');
const studies = (first = {}, second = {}) => [
  studyOf(1, '2025-01-10', [seriesOf(1, { masks: [maskOf(1, 'left')], ...first })]),
  studyOf(2, '2025-07-09', [seriesOf(2, { masks: [left, maskOf(2, 'old', { stale: true, method: 'imported' })], ...second })]),
];
const list = () => within(screen.getByRole('region', { name: 'Masks of this series' }));
const press = (name) => act(async () => {
  const button = within(screen.getByRole('dialog')).getByRole('button', { name });
  button.focus(); // as a real click does
  fireEvent.click(button);
});
const settle = () => act(() => new Promise((resolve) => { setTimeout(resolve, 30); }));
const open = async (...patches) => {
  render(<ImagingWorkspace timeline={timelineOf(studies(...patches))} />);
  fireEvent.click(screen.getByRole('button', { name: 'Open study 2025-07-09 in viewer' }));
  await settle();
  fireEvent.click(screen.getByRole('tab', { name: 'Masks' }));
};
const drawnMask = () => screen.getByRole('img', { name: /^Axial/ }).getAttribute('aria-label').split('outline of ')[1];

beforeEach(() => {
  stubViewerEnv();
  vi.mocked(client.getDicomImage).mockReset().mockImplementation(answerImage({}));
  vi.mocked(client.measureDicom).mockReset().mockResolvedValue(measured);
  vi.mocked(client.deleteDocument).mockReset().mockResolvedValue({});
  vi.mocked(client.fetchDicomSurface).mockReset().mockRejectedValue(apiFailure(409, 'mask is out of date'));
});
afterEach(cleanup);

describe('the list', () => {
  test('says what each mask is; one out of date can only be deleted', async () => {
    await open();
    expect(list().getByText('A region grown from your point')).toBeTruthy();
    expect(list().getByText(/Out of date: the series changed/)).toBeTruthy();
    expect(list().getAllByRole('button').map((b) => b.getAttribute('aria-label'))).toEqual([
      'Show outline: left', 'Measure in mask: left', 'Build 3D view of mask: left', 'Delete: left', 'Delete: old']);
  });

  test('the outline is switched on and off', async () => {
    await open();
    await press('Show outline: left');
    expect(screen.getByRole('button', { name: 'Show outline: left' }).getAttribute('aria-pressed')).toBe('true');
    await settle();
    expect(drawnMask()).toBe('the mask "left"');
    await press('Show outline: left');
    await settle();
    expect(drawnMask()).toBeUndefined();
  });

  test('a picture the mask does not reach is not said to show it', async () => {
    vi.mocked(client.getDicomImage).mockImplementation(answerImage({}, { mask: 'none' }));
    await open();
    await press('Show outline: left');
    await settle();
    expect(drawnMask()).toBeUndefined();
  });

  test('side by side, the other date shows its own mask with the label', async () => {
    await open();
    await press('Show outline: left');
    await press(/^Side by side/);
    await settle();
    const drawn = screen.getAllByRole('img').map((img) => img.getAttribute('aria-label'));
    expect(drawn.map((name) => name.endsWith('the mask "left"'))).toEqual([true, true]);
    expect(client.getDicomImage.mock.calls.some(([{ mask }]) => mask === maskOf(1, 'left').key)).toBe(true);
  });

  test('a series without masks says so; one image alone has no 3D view', async () => {
    await open({}, { masks: [] });
    expect(list().getByText('No masks stored.')).toBeTruthy();
    cleanup();
    await open({}, { sliceCount: 1 });
    expect(screen.queryByRole('button', { name: /Build 3D view of mask/ })).toBeNull();
  });
});

describe('measuring in a mask', () => {
  test('shows the values under the label', async () => {
    let answer;
    client.measureDicom.mockReturnValue(new Promise((resolve) => { answer = resolve; }));
    await open();
    await press('Measure in mask: left');
    expect(list().getByText('Measuring…').getAttribute('aria-live')).toBe('polite');
    await act(async () => answer(measured));
    expect(client.measureDicom).toHaveBeenCalledWith({ collection: 'scans', key: 'dicom/s2/a', mask: left.key }, { signal: expect.any(AbortSignal) });
    expect(list().getByText('Values inside the mask "left"')).toBeTruthy();
    expect(list().getByText(/1,234 voxels measured/)).toBeTruthy();
  });

  test('a refusal is readable', async () => {
    client.measureDicom.mockRejectedValue(apiFailure(409, 'mask is out of date'));
    await open();
    await press('Measure in mask: left');
    expect(list().getByRole('alert').textContent).toBe('Not available for this seriesmask is out of date');
  });
});

describe('deleting', () => {
  test('asks first, then takes the mask and its values away', async () => {
    await open();
    await press('Measure in mask: left');
    await press('Delete: left');
    expect(screen.getByRole('alertdialog').textContent).toContain('The mask "left" of 2025-07-09 is deleted.');
    await press('Cancel');
    expect(client.deleteDocument).not.toHaveBeenCalled();
    await press('Delete: left');
    await press('Delete');
    expect(client.deleteDocument).toHaveBeenCalledWith({ collection: 'scans', key: left.key, lang: 'en_US' });
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Delete: left' })).toBeNull();
    expect(screen.queryByText('Values inside the mask "left"')).toBeNull();
    expect(document.activeElement.textContent).toBe('Masks of this series');
  });

  test('a refusal leaves the mask', async () => {
    client.deleteDocument.mockRejectedValue(apiFailure(403, 'read only'));
    await open();
    await press('Delete: left');
    await press('Delete');
    expect(list().getByRole('alert').textContent).toBe('Access refusedread only');
    expect(screen.getByRole('button', { name: 'Delete: left' })).toBeTruthy();
  });
});

describe('the 3D view of a mask', () => {
  test('one model per date with the label, and the focus moves there', async () => {
    await open();
    await press('Build 3D view of mask: left');
    const view = screen.getByRole('region', { name: '3D view of the mask "left"' });
    expect(document.activeElement).toBe(view);
    await within(view).findByRole('combobox', { name: 'Date' });
    await act(async () => {});
    expect(client.fetchDicomSurface.mock.calls.map(([url]) => url)).toEqual([`dicom/s2/a|${left.key}|undefined`]);
    expect(within(view).getAllByRole('option')).toHaveLength(2);
    fireEvent.click(within(view).getByLabelText('Show several dates together'));
    expect(within(view).queryByRole('combobox', { name: 'Date' })).toBeNull();
  });

  test('takes the place of the range, and gives it back', async () => {
    await open();
    await press('Build 3D view of mask: left');
    await press('Back to a range of values');
    expect(screen.queryByRole('region', { name: '3D view of the mask "left"' })).toBeNull();
    expect(within(screen.getByRole('region', { name: '3D surface' })).getByRole('button', { name: 'Build 3D view' })).toBeTruthy();
  });

  test('is shown alone while two dates stand side by side', async () => {
    await open();
    await press(/^Side by side/);
    await settle();
    await press('Build 3D view of mask: left');
    expect(screen.getByRole('region', { name: '3D view of the mask "left"' })).toBeTruthy();
    expect(screen.queryByRole('application')).toBeNull();
  });

  test('goes when the last mask with the label goes', async () => {
    await open({ masks: [] });
    await press('Build 3D view of mask: left');
    await press('Delete: left');
    await press('Delete');
    expect(screen.queryByRole('region', { name: '3D view of the mask "left"' })).toBeNull();
  });
});

describe('a series that shows a face', () => {
  test('is named before a 3D view is built, which stays possible', async () => {
    await open({ recognizable: 'yes' }, { recognizable: 'unknown' });
    expect(screen.getAllByText(NOTICE)).toHaveLength(2); // the masks here and the 3D view of the page
    expect(list().getAllByText('2025-01-10 · CT · CHEST · 80 slices · kernel K40')).toHaveLength(1);
    expect(screen.getByRole('button', { name: 'Build 3D view of mask: left' }).disabled).toBe(false);
  });

  test('no notice otherwise', async () => {
    await open();
    expect(screen.queryByText(NOTICE)).toBeNull();
  });
});
