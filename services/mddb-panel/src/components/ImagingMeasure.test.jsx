// @vitest-environment jsdom
// ImagingMeasure: the statistics and the ranges of a series, or some slices.
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { apiFailure, seriesOf } from '../../test/imaging-fixtures.js';

vi.mock('../lib/mddb-client', () => ({ default: { measureDicom: vi.fn() } }));

const { default: client } = await import('../lib/mddb-client');
const { default: ImagingMeasure } = await import('./ImagingMeasure');

const answer = {
  key: 'dicom/s1/a', unit: 'HU', calibrated: true, slices: { start: 9, end: 20 }, voxels: 144000, padding: 12,
  statistics: { min: -80, max: 120, mean: 32.5, stdDev: 18.2, histogram: { low: 0, high: 1, binWidth: 1, counts: [1] }, percentiles: { p1: -9, p5: 4, p25: 21, p50: 33, p75: 45, p95: 61, p99: 78 } },
  intervals: [{ min: -20, max: 100, voxels: 143280, fraction: 0.995, volumeMm3: 91699.2 }, { min: 100, max: 300, voxels: 0, fraction: 0 }],
  geometryIssues: [],
};
const rows = (name) => within(screen.getByRole('table', { name })).getAllByRole('row').map((row) => [...row.children].map((c) => c.textContent).join('|'));
const measure = () => act(async () => fireEvent.click(screen.getByRole('button', { name: 'Measure' })));

beforeEach(() => {
  vi.mocked(client.measureDicom).mockReset().mockResolvedValue(answer);
  render(<ImagingMeasure collection="scans" series={{ ...seriesOf(1), studyDate: '2025-01-10' }} />);
});
afterEach(cleanup);

describe('ImagingMeasure', () => {
  test('measures the whole series at first', async () => {
    await measure();
    expect(client.measureDicom).toHaveBeenCalledWith({ collection: 'scans', key: 'dicom/s1/a', slices: { start: 0, end: 80 } }, { signal: expect.any(AbortSignal) });
  });

  test('a range of slices, counted from 1 with both ends', async () => {
    fireEvent.change(screen.getByLabelText('From slice'), { target: { value: '' } });
    expect(screen.getByLabelText('To slice').min).toBe('1');
    fireEvent.change(screen.getByLabelText('From slice'), { target: { value: '10' } });
    fireEvent.change(screen.getByLabelText('To slice'), { target: { value: '20' } });
    await measure();
    expect(client.measureDicom.mock.calls[0][0].slices).toEqual({ start: 9, end: 20 });
    expect(screen.getByText('Slices 10 to 20: 144,000 voxels measured, 12 padding voxels left out.')).toBeTruthy();
    expect(rows('Values in HU')).toEqual([
      'Lowest|-80', 'Highest|120', 'Mean|32.5', 'Standard deviation|18.2', 'Percentile 1|-9', 'Percentile 5|4', 'Percentile 25|21',
      'Percentile 50|33', 'Percentile 75|45', 'Percentile 95|61', 'Percentile 99|78',
    ]);
    expect(rows('Ranges in HU')).toEqual(['Range|Voxels|Share, %|Volume, mm³', '-20..100|143,280|99.5|91,699', '100..300|0|0|—']);
  });

  test('uncalibrated values say so and have no unit', async () => {
    client.measureDicom.mockResolvedValue({ ...answer, unit: '', calibrated: false });
    await measure();
    expect(screen.getByText('The values are not calibrated and cannot be compared with those of another image.')).toBeTruthy();
    expect(screen.getByRole('table', { name: 'Values' })).toBeTruthy();
    expect(screen.getByRole('table', { name: 'Ranges' })).toBeTruthy();
  });

  test('missing slices make the volumes lower bounds; nothing measured shows no table', async () => {
    client.measureDicom.mockResolvedValue({ ...answer, statistics: undefined, intervals: [], geometryIssues: ['sliceGap'] });
    await measure();
    expect(screen.getByText('Geometry: slices missing.')).toBeTruthy();
    expect(screen.getByText('Slices are missing, so the volumes are lower bounds.')).toBeTruthy();
    expect(screen.queryByRole('table')).toBeNull();
  });

  test('shows a running request and a refusal', async () => {
    let refuse;
    client.measureDicom.mockReturnValue(new Promise((_, reject) => { refuse = reject; }));
    await measure();
    expect(screen.getByRole('button', { name: 'Measuring…' }).disabled).toBe(true);
    await act(async () => refuse(apiFailure(409, 'the series has no stored pixels')));
    expect(screen.getByRole('alert').textContent).toBe('Not available for this seriesthe series has no stored pixels');
  });
});
