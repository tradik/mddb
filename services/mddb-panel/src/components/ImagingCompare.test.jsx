// @vitest-environment jsdom
// ImagingCompare: choosing the series, and the answer in the server's words.
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { apiFailure, seriesOf } from '../../test/imaging-fixtures.js';

vi.mock('../lib/mddb-client', () => ({ default: { compareDicom: vi.fn() } }));

const { default: client } = await import('../lib/mddb-client');
const { default: ImagingCompare } = await import('./ImagingCompare');

const series = [
  { ...seriesOf(1), studyDate: '2025-01-10' },
  { ...seriesOf(2), studyDate: '2025-07-09' },
  { ...seriesOf(3, { modality: 'DX', sliceCount: 1, kernel: undefined }), studyDate: '2025-08-01' },
];
const from = (value, difference, percent) => ({ studyDate: '2025-01-10', seriesKey: 'dicom/s1/a', value, difference, percent });
const interval = { min: -20, max: 100 };
const answer = {
  summary: { statement: 'Two candidates for review.', caveats: ['The studies are not aligned to each other.'] },
  points: [
    { seriesKey: 'dicom/s1/a', studyDate: '2025-01-10', baseline: true, status: 'comparable', statement: 'This point is the baseline.', comparability: [], measures: [
      { measure: 'fraction:-20..100', kind: 'fraction', interval, value: 0.2, reviewCandidate: false, basis: 'none', statement: 'There is no earlier point.' },
    ] },
    { seriesKey: 'dicom/s2/a', studyDate: '2025-07-09', baseline: false, status: 'flagSuppressed', statement: 'Kernel differs.', comparability: [
      { code: 'kernel', outcome: 'suppresses', reference: 'K40', value: 'K70', statement: 'The kernels differ.' },
    ], measures: [
      { measure: 'fraction:-20..100', kind: 'fraction', interval, value: 0.27, previous: from(0.2, 0.07, 35), fromBaseline: from(0, 0.27), reviewCandidate: true, basis: 'threshold', threshold: { changePercent: 35, limitPercent: 20 }, statement: 'It changed by +35 %.' },
      { measure: 'volumeMm3:-20..100', kind: 'volumeMm3', interval, value: 1000, reviewCandidate: false, suppressedBy: ['kernel', 'coverage'], basis: 'history', band: { low: 900, high: 1100, points: 5 }, statement: 'It lies in the band.' },
      { measure: 'scalar:mean', kind: 'scalar', reviewCandidate: false, basis: 'none', statement: 'No value.' },
    ] },
    { seriesKey: 'dicom/unknown', studyDate: '2025-08-01', baseline: false, status: 'technicalOnly', statement: 'X-ray values are not compared.', comparability: [], measures: [] },
  ],
};

const box = (name) => screen.getByRole('checkbox', { name });
const compare = () => act(async () => fireEvent.click(screen.getByRole('button', { name: 'Compare' })));
const cells = (row) => [...row.children].map((c) => c.textContent);

beforeEach(() => {
  vi.mocked(client.compareDicom).mockReset().mockResolvedValue(answer);
  render(<ImagingCompare collection="scans" seriesList={series} current={series[1]} />);
});
afterEach(cleanup);

describe('the request', () => {
  test('starts with the series of the same modality and body part', async () => {
    expect([box(/2025-01-10/).checked, box(/2025-07-09/).checked, box(/2025-08-01/).checked]).toEqual([true, true, false]);
    await compare();
    expect(client.compareDicom).toHaveBeenCalledWith(
      { collection: 'scans', series: ['dicom/s1/a', 'dicom/s2/a'], baseline: undefined, minChangePercent: 20 }, { signal: expect.any(AbortSignal) });
  });

  test('sends the chosen series, baseline and threshold', async () => {
    fireEvent.click(box(/2025-08-01/));
    fireEvent.change(screen.getByLabelText('Baseline'), { target: { value: 'dicom/s2/a' } });
    fireEvent.change(screen.getByLabelText('Mark changes above, %'), { target: { value: '10' } });
    await compare();
    expect(client.compareDicom.mock.calls[0][0]).toEqual({
      collection: 'scans', series: ['dicom/s1/a', 'dicom/s2/a', 'dicom/s3/a'], baseline: 'dicom/s2/a', minChangePercent: 10,
    });
  });

  test('a series taken out is no baseline any more; one series is too few', () => {
    fireEvent.change(screen.getByLabelText('Baseline'), { target: { value: 'dicom/s2/a' } });
    fireEvent.click(box(/2025-07-09/));
    expect(screen.getByLabelText('Baseline').value).toBe('');
    expect(screen.getByRole('status').textContent).toBe('Choose 2 to 64 series.');
    expect(screen.getByRole('button', { name: 'Compare' }).disabled).toBe(true);
  });

  test('shows a running request and a refusal', async () => {
    let refuse;
    client.compareDicom.mockReturnValue(new Promise((_, reject) => { refuse = reject; }));
    await compare();
    expect(screen.getByRole('button', { name: 'Comparing…' }).disabled).toBe(true);
    await act(async () => refuse(apiFailure(501, 'not implemented')));
    expect(screen.getByRole('alert').textContent).toBe('This server cannot do this yetnot implemented');
  });
});

describe('the answer', () => {
  beforeEach(compare);

  test('the summary and its caveats are the sentences of the server', () => {
    expect(screen.getByRole('status').textContent).toBe('Two candidates for review.');
    expect(screen.getByText('The studies are not aligned to each other.')).toBeTruthy();
  });

  test('each date says how far it could be compared', () => {
    expect(screen.getByText('Baseline. This point is the baseline.')).toBeTruthy();
    expect(screen.getByText('Values shown, no candidates marked. Kernel differs.')).toBeTruthy();
    expect(screen.getByText('No candidates marked: The kernels differ.')).toBeTruthy();
    expect(screen.getByText('Technical differences only. X-ray values are not compared.')).toBeTruthy();
    expect(screen.getByRole('heading', { name: 'dicom/unknown' })).toBeTruthy();
    expect(screen.getAllByRole('table')).toHaveLength(2); // none for the X-ray
    expect(screen.getAllByRole('table').map((table) => table.parentElement.tabIndex)).toEqual([0, 0]); // wide tables scroll by key
  });

  test('values with their differences, rule and statement', () => {
    const [, second] = screen.getAllByRole('table');
    const rows = within(second).getAllByRole('row').slice(1).map(cells);
    expect(rows).toEqual([
      ['Share of voxels, -20..100 HU', '0.27', '+0.07 (+35 %)from 2025-01-10', '+0.27 (—)from 2025-01-10', 'threshold: 20 %', 'Candidate for review', 'It changed by +35 %.'],
      ['Volume in mm³, -20..100 HU', '1,000', '—', '—', 'history: 900 to 1,100 from 5 other dates', 'Nowithheld by: kernel, coverage', 'It lies in the band.'],
      ['mean', '—', '—', '—', 'none', 'No', 'No value.'],
    ]);
  });
});
