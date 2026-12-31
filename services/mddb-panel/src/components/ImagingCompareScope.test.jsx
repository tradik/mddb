// @vitest-environment jsdom
// Comparing the masks with one label instead of whole series.
import { test, expect, vi, beforeEach, afterEach } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { maskOf, seriesOf } from '../../test/imaging-fixtures.js';

vi.mock('../lib/mddb-client', () => ({ default: { compareDicom: vi.fn() } }));

const { default: client } = await import('../lib/mddb-client');
const { default: ImagingCompare } = await import('./ImagingCompare');

const series = [
  { ...seriesOf(1, { masks: [maskOf(1, 'left'), maskOf(1, 'b')] }), studyDate: '2025-01-10' },
  { ...seriesOf(2, { masks: [maskOf(2, 'left'), maskOf(2, 'b')] }), studyDate: '2025-07-09' },
  { ...seriesOf(3), studyDate: '2025-08-01' },
];
const change = { studyDate: '2025-01-10', seriesKey: 'dicom/s1/a', difference: -500, percent: -5 };
const answer = {
  summary: { statement: 'No candidates.', caveats: ['The series of 2025-08-01 has no mask with this label.'] },
  points: [{
    seriesKey: 'dicom/s2/a', baseline: false, status: 'comparable', statement: 'Comparable with the baseline.', comparability: [],
    measures: [
      { measure: 'volumeMm3', kind: 'volumeMm3', value: 9500, previous: change, fromBaseline: change, reviewCandidate: false, basis: 'none', statement: 'The volume changed.' },
      { measure: 'volumeMm3:mask', kind: 'volumeMm3', value: 1, reviewCandidate: false, basis: 'none', statement: 'By kind.' },
      { measure: 'scalar:meanHu', kind: 'scalar', value: 31, reviewCandidate: false, basis: 'none', statement: 'The mean changed.' },
    ],
  }],
};
const compare = () => act(async () => fireEvent.click(screen.getByRole('button', { name: 'Compare' })));
const byLabel = () => fireEvent.click(screen.getByLabelText('A labelled structure'));
const missing = () => within(screen.getByRole('list', { name: 'Chosen series without a usable mask of this label:' })).getAllByRole('listitem').map((li) => li.textContent);

beforeEach(() => {
  vi.mocked(client.compareDicom).mockReset().mockResolvedValue(answer);
  render(<ImagingCompare collection="scans" seriesList={series} current={series[1]} />);
});
afterEach(cleanup);

test('whole series at first, without a label in the request', async () => {
  expect(screen.queryByLabelText('Mask label')).toBeNull();
  await compare();
  expect(client.compareDicom.mock.calls[0][0].label).toBeUndefined();
});

test('a label found on two dates, with the series that lack it', async () => {
  byLabel();
  expect(screen.getByText('Masks are made separately for each date. Compare only masks made with the same value range and opening radius.')).toBeTruthy();
  expect([...screen.getByLabelText('Mask label').options].map((o) => o.value)).toEqual(['b', 'left']);
  fireEvent.change(screen.getByLabelText('Mask label'), { target: { value: 'left' } });
  expect(missing()).toEqual(['2025-08-01 · CT · CHEST · 80 slices · kernel K40']);
  await compare();
  expect(client.compareDicom.mock.calls[0][0]).toEqual({
    collection: 'scans', series: ['dicom/s1/a', 'dicom/s2/a', 'dicom/s3/a'], label: 'left', baseline: undefined, minChangePercent: 20,
  });
  expect(screen.getByText('The series of 2025-08-01 has no mask with this label.')).toBeTruthy();
  const rows = screen.getAllByRole('row').slice(1).map((row) => [...row.children].slice(0, 4).map((c) => c.textContent));
  expect(rows).toEqual([
    ['Volume in mm³', '9,500', '-500 (-5 %)from 2025-01-10', '-500 (-5 %)from 2025-01-10'],
    ['Volume in mm³', '1', '—', '—'],
    ['Mean value in HU', '31', '—', '—'],
  ]);
  fireEvent.click(screen.getByLabelText('Whole series'));
  expect(screen.queryByLabelText('Mask label')).toBeNull();
});

test('nothing to compare while no label is on two of the chosen series', () => {
  byLabel();
  fireEvent.click(screen.getByRole('checkbox', { name: /2025-08-01/ }));
  expect(screen.queryByText(/without a usable mask/)).toBeNull();
  fireEvent.click(screen.getByRole('checkbox', { name: /2025-08-01/ }));
  fireEvent.click(screen.getByRole('checkbox', { name: /2025-07-09/ }));
  expect(screen.getByText(/No label is on two of the chosen series/)).toBeTruthy();
  expect(screen.getByLabelText('Mask label').disabled).toBe(true);
  expect(screen.getByRole('button', { name: 'Compare' }).disabled).toBe(true);
});
