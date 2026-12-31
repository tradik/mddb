// @vitest-environment jsdom
// The spine, the aorta and the trunk on the page of results.
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { cleanup, screen, within } from '@testing-library/react';
import { apiFailure, openStation, press, settle, stubStation } from '../../test/station-env';
import { errorOf, reportOf } from '../../test/report-env';
import { DISCLAIMER, aortaOf, systemAnswers } from '../../test/systems-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

const writeText = vi.fn(async () => {});
beforeEach(() => {
  stubStation();
  writeText.mockClear();
  vi.stubGlobal('navigator', { clipboard: { writeText } });
});
afterEach(cleanup);

const sheet = () => within(screen.getByRole('dialog', { name: 'Results' }));
const section = (name) => within(sheet().getByRole('region', { name }));
const open = async (answers = {}, options = {}) => {
  const opened = await openStation({ answers: systemAnswers(answers), ...options });
  await press('Results');
  await settle(12);
  return opened;
};

test('what was not measured can be asked for, and a refusal is shown', async () => {
  let isFailing = true;
  await open({ getDicomAorta: async () => { if (isFailing) throw apiFailure(422, 'not in view', { error: 'not in view', reason: 'notInView' }); return { aorta: aortaOf({ zonesCertain: false }), spineUsed: true, disclaimer: DISCLAIMER }; } });
  await press('Measure the aorta', section('Aorta'));
  await settle(12);
  expect(section('Aorta').getByRole('alert')).toBeTruthy();
  isFailing = false;
  await press('Measure the aorta', section('Aorta'));
  await settle(12);
  expect(section('Aorta').getByText('34 ± 2.1 mm, abdominal part, at L2')).toBeTruthy();
  expect(section('Aorta').getByText(/^The parts of the vessel are estimated/)).toBeTruthy();
  expect(section('Spine').getByRole('table', { name: /^Vertebral bodies/ })).toBeTruthy(); // measured for the aorta
  await press('Measure body composition', section('Body composition'));
  expect(section('Body composition').getByText('Weight, stated with the scan and not measured: 92.5 kg.')).toBeTruthy();
});

test('places to review are findings, the changes stand below and the text has all of it', async () => {
  await openStation({ answers: systemAnswers() });
  await press('Measure all');
  await settle(20);
  await press('Results');
  await settle(30);
  expect(section('Findings').getByRole('heading', { name: 'Height of the vertebral body, L1' })).toBeTruthy();
  expect(section('Findings').getByRole('heading', { name: 'Largest diameter, aorta, abdominal part, at L2' })).toBeTruthy();
  const spine = section('Spine over time');
  expect(spine.getByText('2 of 4 entries changed by as much as the limit. They are listed here.')).toBeTruthy();
  expect(spine.queryByText('L3')).toBeNull();
  expect(section('Aorta over time').getByRole('table', { name: 'Parts of 20 mm that changed by as much as the limit' })).toBeTruthy();
  expect(section('Body composition over time').getByText('+12.5 kg')).toBeTruthy();
  await press('Copy this page as text');
  const text = writeText.mock.calls[0][0];
  for (const line of ['SPINE', 'AORTA', 'BODY COMPOSITION', 'Largest diameter: 34 ± 2.1 mm, abdominal part, at L2.', 'Fat under the skin: 130.9 ± 11 cm².']) expect(text).toContain(line);
  await press('Open in the station: Largest diameter, aorta, abdominal part, at L2');
  expect(screen.queryByRole('dialog', { name: 'Results' })).toBeNull();
  expect(document.querySelectorAll('[data-area="aorta, abdominal part, at L2"]').length).toBeGreaterThan(0);
});

test('the oldest date has nothing before it', async () => {
  await openStation({ answers: systemAnswers(), date: '2025-01-10' });
  await press(/Measure the spine$/);
  await settle(12);
  await press('Results');
  await settle(12);
  expect(sheet().queryByRole('region', { name: 'Spine over time' })).toBeNull();
});

test('the statistics of the server have a part for each', async () => {
  const report = reportOf({
    spine: { measures: [{ name: 'vertebraeMeasured', value: 7 }], notes: ['No error is worked out for the measurements of the spine.'] },
    aorta: { notes: [] }, body: { measures: [{ name: 'subcutaneousFatCm2', value: 130.9, unit: 'cm2', uncertainty: errorOf(11, { source: 'half a cell', plusMinus: 11 }, { source: 'none', plusMinus: 0 }) }] },
  });
  const features = async () => ({ features: [{ name: 'dicom', enabled: true }], dicomReport: true, dicomSpine: true, dicomAorta: true });
  const { client } = await open({ listFeatures: features, getDicomReport: async () => report });
  const calls = client.getDicomReport.mock.calls.length;
  await press('Measure the spine', section('Spine'));
  await settle(12);
  expect(client.getDicomReport.mock.calls.length).toBe(calls + 1);
  const statistics = section('Statistics');
  expect(statistics.getByRole('row', { name: 'Vertebral bodies measured 7' })).toBeTruthy();
  expect(statistics.getByRole('row', { name: 'Fat under the skin 130.9 ± 11 cm² half a cell 11' })).toBeTruthy();
  expect(statistics.getByText('No error is worked out for the measurements of the spine.')).toBeTruthy();
});
