// @vitest-environment jsdom
// The spine, the aorta and the trunk over all dates, from the report of the server.
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { cleanup, screen, within } from '@testing-library/react';
import { apiFailure, openStation, press, seriesOf, settle, studyOf, stubStation, timelineOf } from '../../test/station-env';
import { reportOf } from '../../test/report-env';
import { aortaOverTime, bodyOverTime, spineOverTime } from '../../test/system-history-env';
import { aortaOf, bodyOf, spineOf } from '../../test/systems-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const section = (name) => within(screen.getByRole('region', { name }));
const cells = (table) => within(table).getAllByRole('row').map((row) => [...row.cells].map(({ textContent }) => textContent));
const listFeatures = async () => ({ features: [{ name: 'dicom', enabled: true }], dicomReport: true, dicomSpine: true, dicomAorta: true, dicomBody: true });
const part = (overTime) => ({ measures: [], notes: ['This study was not measured.'], overTime });
const open = async (sections, answers = {}, timeline = undefined) => {
  const opened = await openStation({ timeline, answers: {
    listFeatures, getDicomReport: async () => reportOf(sections), getDicomReportText: async () => 'REPORT', getDicomSpine: async () => ({ spine: spineOf() }), getDicomAorta: async () => ({ aorta: aortaOf() }), getDicomBody: async () => ({ body: bodyOf() }), ...answers,
  } });
  await press('Results');
  await settle(20);
  return opened;
};

test('the aorta has a chart, a row per date and the change with its yearly rate', async () => {
  await open({ aorta: part(aortaOverTime) });
  const aorta = section('Aorta, history');
  expect(aorta.getByRole('img', { name: 'Largest diameter of the aorta by date, mm' }).querySelectorAll('circle')).toHaveLength(2);
  expect(cells(aorta.getByRole('table', { name: 'Aorta on every date' }))).toEqual([
    ['Date', 'Largest diameter', 'Length', 'Volume of calcium'], ['2023-01-10', '31 ± 1.5 mm', '–', '–'], ['2025-01-10', 'not measured Measure this date'], ['2025-02-10', 'not measured'], ['2025-07-09', '34 ± 1.5 mm', '–', '–'],
  ]);
  expect(cells(aorta.getAllByRole('table', { name: '2023-01-10 to 2025-07-09' })[0])[1]).toEqual(['Largest diameterwithin the measurement error', '+1.2 ± 2 mm', '–', '+0.5 ± 0.8 mm']);
  // No part reached a limit, so they and their changes are folded.
  expect(aorta.queryByText('Places to review on every date')).toBeNull();
  expect(aorta.getByText('All other places on every date').closest('details').textContent).toContain('thoracic aorta, largest diameter27 ± 1.5 mm30 ± 1.5 mm');
  expect(aorta.getByText('Every change between two dates')).toBeTruthy();
  expect(aorta.getByText(/^A trend needs values/)).toBeTruthy();
});

test('a date is measured from its row, and the report is made again', async () => {
  let fails = true;
  const { client } = await open({ aorta: part(aortaOverTime) }, { getDicomAorta: async () => { if (fails) throw apiFailure(400, 'thick slices'); return { aorta: aortaOf() }; } });
  const calls = client.getDicomReport.mock.calls.length;
  await press('Measure this date', section('Aorta, history'));
  await settle(12);
  expect(client.getDicomAorta.mock.calls[0][0]).toMatchObject({ key: 'dicom/s1/a' });
  expect(section('Aorta, history').getByRole('alert')).toBeTruthy();
  fails = false;
  await press('Measure this date', section('Aorta, history'));
  await settle(12);
  expect(client.getDicomReport.mock.calls.length).toBeGreaterThan(calls);
});

test('the spine shows the levels to review on every date, and the others folded', async () => {
  await open({ spine: part(spineOverTime) });
  const spine = section('Spine, history');
  expect(spine.queryByRole('img')).toBeNull();
  expect(cells(spine.getByRole('table', { name: 'Spine on every date' })).filter(({ length }) => length > 1)).toEqual([['Date', 'Vertebral bodies measured', 'Levels to review'], ['2023-01-10', '2', 'none'], ['2025-01-10', '2', 'none'], ['2025-07-09', '3', 'L1']]);
  const review = spine.getByText('Places to review on every date').closest('div').querySelector('table');
  expect(cells(review)).toEqual([['Where', '2023-01-10', '2025-01-10', '2025-07-09', 'Course'], ['L1, height in front', '27 mm', '26 mm', '21 mm', ''], ['L1/L2, disc space in the middle', '8 mm', '8 mm', '8 mm', '']]);
  expect(review.querySelectorAll('polyline')).toHaveLength(2);
  const others = spine.getByText('All other places on every date').closest('details');
  expect(others.textContent).toContain('T12, height in front');
  expect(others.textContent).toContain('L3, depth of the canal––15 mm');
  expect(spine.getByText(/^To review: L1: The body is low/)).toBeTruthy();
  expect(spine.getByText('The slices are thick.')).toBeTruthy();
  expect(cells(spine.getAllByRole('table', { name: '2023-01-10 to 2025-07-09' })[0]).slice(1)).toEqual([['L1, height in front To review', '-6 ± 2 mm', '–', '–']]);
  expect(spine.getByText('The two dates are not compared.')).toBeTruthy();
  expect(spine.getByText('Trends of all other places').closest('details').textContent).toContain('T12, height in front: 0 mm/year');
  expect(spine.getByText(/^L1, height in front: -2 mm\/year over 3 dates/)).toBeTruthy();
});

test('the trunk has its areas in one chart, and a date without a day has its words', async () => {
  await open({ body: part(bodyOverTime) });
  const body = section('Body composition, history');
  expect(body.getByRole('img', { name: 'Fat and muscle at the level by date, cm²' }).querySelectorAll('polyline')).toHaveLength(3);
  expect(body.getByRole('row', { name: /^at an unknown date 140 cm² \(|^at an unknown date 140 ± 5 cm²/ })).toBeTruthy();
  expect(body.queryByText('All other places on every date')).toBeNull();
  expect(body.getAllByRole('table', { name: '2023-01-10 to 2025-07-09' })).toHaveLength(2);
});

test('a study with nothing measured shows what the earlier dates have', async () => {
  const timeline = timelineOf([studyOf(1, '2025-01-10', [seriesOf(1)]), studyOf(2, '2025-07-09', [seriesOf(2)])]);
  const { client } = await open({ aorta: part(aortaOverTime) }, {}, timeline);
  expect(client.getDicomReport).toHaveBeenCalled();
  expect(screen.getByRole('region', { name: 'Aorta, history' })).toBeTruthy();
});

test('one date is no history, and without a report the date before is compared', async () => {
  await open({ aorta: part({ ...aortaOverTime, dates: aortaOverTime.dates.slice(3) }) });
  expect(screen.queryByRole('region', { name: 'Aorta, history' })).toBeNull();
  expect(screen.queryByRole('region', { name: 'Aorta over time' })).toBeNull();
});
