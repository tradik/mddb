// @vitest-environment jsdom
// ImagingModels with the real viewer: the range fields, one request per date
// through the client, and the notice about scanner coordinates. jsdom has no
// WebGL, so the viewer describes the surfaces instead of drawing them.
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { apiFailure, seriesOf } from '../../test/imaging-fixtures.js';

vi.mock('../lib/mddb-client', () => ({
  default: {
    fetchDicomSurface: vi.fn(),
    dicomSurfaceUrl: ({ collection, key, huMin, huMax }) => `${collection}/${key}/${huMin}/${huMax}`,
  },
}));

const { default: client } = await import('../lib/mddb-client');
const { default: ImagingModels } = await import('./ImagingModels');

const NOTICE = "Each model is shown in its own scanner's coordinates. The studies are not aligned; an offset between models is not a measured change.";
const series = [{ ...seriesOf(1), studyDate: '2025-01-10' }, { ...seriesOf(2), studyDate: '2025-07-09' }];
const min = () => screen.getByLabelText('Lowest value, HU');
const max = () => screen.getByLabelText('Highest value, HU');
const requested = () => client.fetchDicomSurface.mock.calls.map(([url]) => url);
const build = async () => {
  fireEvent.click(screen.getByRole('button', { name: 'Build 3D view' }));
  await screen.findByText(NOTICE);
  await act(async () => {});
};

beforeEach(() => {
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null);
  vi.mocked(client.fetchDicomSurface).mockReset().mockRejectedValue(apiFailure(409, 'too many triangles'));
  render(<ImagingModels collection="scans" seriesList={series} />);
});
afterEach(cleanup);

describe('ImagingModels', () => {
  test('asks the server only on the button, for the newest date', async () => {
    fireEvent.click(screen.getByRole('button', { name: '-20..100' }));
    expect([min().value, max().value]).toEqual(['-20', '100']);
    expect(screen.getByRole('button', { name: '-20..100' }).getAttribute('aria-pressed')).toBe('true');
    expect(client.fetchDicomSurface).not.toHaveBeenCalled();
    await build();
    expect(screen.getAllByText(NOTICE)).toHaveLength(1);
    expect(screen.getByText('Range shown: -20 to 100 HU')).toBeTruthy();
    expect(client.fetchDicomSurface.mock.calls).toEqual([['scans/dicom/s2/a/-20/100', { signal: expect.any(AbortSignal) }]]);
  });

  test('typed numbers apply on the button too', async () => {
    await build();
    fireEvent.change(max(), { target: { value: '900' } });
    fireEvent.change(min(), { target: { value: '' } });
    expect(max().min).toBe('-32768');
    fireEvent.change(min(), { target: { value: '200' } });
    expect(max().min).toBe('200');
    expect(screen.getByText('Range shown: 300 to 3071 HU')).toBeTruthy();
    await build();
    expect(requested()).toEqual(['scans/dicom/s2/a/300/3071', 'scans/dicom/s2/a/200/900']);
  });

  test('one date at a time, several only when asked for', async () => {
    await build();
    expect(screen.getByRole('combobox', { name: 'Date' })).toBeTruthy();
    fireEvent.click(screen.getByLabelText('Show several dates together'));
    expect(screen.queryByRole('combobox', { name: 'Date' })).toBeNull();
  });

  test('a refusal is one readable line; a model that arrives is handed on', async () => {
    await build();
    expect((await screen.findAllByText(/Not available for this series: too many triangles/)).length).toBeGreaterThan(0);
    client.fetchDicomSurface.mockResolvedValue(new ArrayBuffer(4));
    fireEvent.click(screen.getByRole('button', { name: '100..300' }));
    await build();
    expect(screen.queryByText(/too many triangles/)).toBeNull(); // the viewer now reports the file itself
  });
});
