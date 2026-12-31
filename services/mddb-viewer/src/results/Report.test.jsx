// @vitest-environment jsdom
// The report of the server on the page of results, and what leaves the page.
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { apiFailure, mask, openStation, patient, press, settle, stubStation, withFeatures } from '../../test/station-env';
import { errorOf, measuredFocus, raisedHistory, reportOf } from '../../test/report-env';
import { reviewOf } from '../../test/review-env';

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
const fold = (name) => within(section('Statistics').getByText(name).closest('details'));
const cells = (table) => within(table).getAllByRole('row').map((row) => [...row.cells].map(({ textContent }) => textContent));
const FEATURES = withFeatures({ dicomReview: true, dicomReport: true });
const reviewDicom = async ({ mask: name }) => reviewOf({ key: name, label: name.split('/').at(-1) }, []);
const open = async (answers = {}, timeline = undefined) => {
  const opened = await openStation({ timeline, answers: { ...FEATURES, reviewDicom, getDicomReport: async () => reportOf(), getDicomReportText: async ({ deidentify }) => (deidentify ? 'REPORT' : 'REPORT subject-1'), ...answers } });
  await press('Results');
  await settle(20);
  return opened;
};
/** What is saved through the browser. */
const saved = () => {
  const files = [];
  vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: vi.fn((blob) => { files.push(blob); return 'blob:1'; }), revokeObjectURL: vi.fn() }));
  return files;
};

describe('the statistics', () => {
  test('are asked for after the analysis and give every value with its error', async () => {
    const { client } = await open();
    expect(client.getDicomReport.mock.calls.map(([request]) => request)).toEqual([{ collection: 'scans', study: 'dicom/s2', referenceCollection: '' }]);
    const kidney = fold('Left kidney');
    expect(cells(kidney.getAllByRole('table')[0]).slice(1)).toEqual([
      ['Volume', '160.2 ± 5.9 ml', 'voxel size 5.2, limit of the outline 2.8'], ['Mean', '32 HU', '95 % confidence interval 31 to 33; min mean 40'], ['Surface', '9,000 mm²', ''], ['Volume', '50 mm³', ''],
    ]);
    expect(cells(kidney.getByRole('table', { name: '2025-01-10 to 2025-07-09' })).slice(1)).toEqual([['Volumewithin the measurement error', '-3 ± 8 ml', '-1.8 ± 5 %', '-6 ± 16 ml'], ['Mean', '+20 ± 5 HU', '–', '–']]);
    expect(kidney.getByText('From earlier to this scan')).toBeTruthy();
    expect(kidney.getByText('Volume: -2 ml/year over 3 dates, standard error 1.1, 95 % confidence interval -16 to +12.')).toBeTruthy();
    const stone = fold('F1, possible stone, left kidney, middle third: confirmed by a clinician');
    expect(stone.getByText('about 6 months before this scan, not seen, but the density at its place is raised')).toBeTruthy();
    expect(stone.getByText('2 % of 140 comparable places without a finding were marked the same way; the true share may be up to 5 %.')).toBeTruthy();
    expect(stone.getByText('There are too few dates.')).toBeTruthy();
    expect(fold('F2, possible stone, left kidney: not confirmed').getByText('Score above that of 99 % of 300 cubes: the rest of the organ.')).toBeTruthy();
    expect(section('Statistics').getByText('F3, possible stone: seen on an earlier date only')).toBeTruthy();
    const compared = fold('What the organs were compared with');
    for (const line of [/^Left kidney against the rest of the organ: 300 cubes\. 2 % of/, 'Left kidney against its earlier dates: 300 cubes.', 'Left kidney against other patients: not compared, no collection.', 'Left kidney against the organ on the other side: not compared.']) expect(compared.getByText(line)).toBeTruthy();
    expect(fold('What the measures mean').getAllByRole('term').map(({ textContent }) => textContent)).toEqual(['Volume (ml): ', 'Mean (HU): ', 'Coefficient of variation: ']);
    expect(fold('Left against right kidney').getByRole('row', { name: '95th percentile 60 HU' })).toBeTruthy();
    for (const line of ['Spleen is not in the statistics: the outline is out of date', 'Only organs with a mask are measured.', 'Decision support for a clinician.', 'Volume of the voxels inside the outline.', 'Tube voltage']) expect(section('Statistics').getByText(line)).toBeTruthy();
  });

  test('say while they are prepared, and a refusal leaves the text of the page', async () => {
    let answer;
    const getDicomReport = vi.fn(() => new Promise((_, reject) => { answer = reject; }));
    await open({ getDicomReport });
    expect(section('Statistics').getByText(/^Preparing the statistics/)).toBeTruthy();
    expect(sheet().queryByRole('button', { name: 'Copy this page as text' })).toBeNull();
    await act(async () => answer(apiFailure(409, 'too long')));
    await settle();
    expect(section('Statistics').getByText(/too long/)).toBeTruthy();
    await press('Copy this page as text');
    expect(writeText.mock.calls[0][0]).toMatch(/^RESULTS/);
    getDicomReport.mockImplementation(async () => reportOf({ kidneyAsymmetry: [], referenceSets: [] }));
    await press('Try again', section('Statistics'));
    await settle();
    expect(section('Statistics').getByText('What the measures mean')).toBeTruthy();
    expect(section('Statistics').queryByText('Left against right kidney')).toBeNull();
  });
});

describe('the report for a language model', () => {
  test('is copied and saved without whose study it is, unless asked to', async () => {
    const { client } = await open();
    await press('Copy for a language model');
    expect(writeText.mock.calls).toEqual([['REPORT']]);
    const files = saved();
    await press('Download as text');
    await press('Download as JSON');
    await settle();
    expect(await files[0].text()).toBe('REPORT');
    expect(JSON.parse(await files[1].text()).schemaVersion).toBe(1);
    expect(client.getDicomReport.mock.calls.at(-1)[0]).toMatchObject({ study: 'dicom/s2', deidentify: true });
    await act(async () => fireEvent.click(sheet().getByRole('checkbox', { name: 'Include patient ID, keys and dates' })));
    await settle();
    expect(sheet().getByText('The text now tells whose study this is.')).toBeTruthy();
    await press('Copy for a language model');
    expect(writeText.mock.calls.at(-1)).toEqual(['REPORT subject-1']);
  });

  test('says when it cannot be made', async () => {
    let calls = 0;
    await open({ getDicomReportText: async () => { throw apiFailure(409, 'no text'); }, getDicomReport: () => { calls += 1; return calls === 1 ? Promise.resolve(reportOf()) : new Promise(() => {}); } });
    expect(sheet().getByText(/no text/)).toBeTruthy();
    await press('Download as JSON');
    expect(sheet().getByRole('button', { name: 'Preparing the file…' }).disabled).toBe(true);
  });
});

describe('the page itself', () => {
  test('has the errors of the organs and the findings, the weight, and the place before a focus was seen', async () => {
    const timeline = patient();
    const [before, now] = timeline.studies;
    before.patientWeightKg = 92;
    Object.assign(now, { patientSex: 'F', patientAgeBand: '45-49', patientWeightKg: 80.5, patientHeightM: 1.7 });
    const errors = { volumeMm3: errorOf(3000), meanHu: errorOf(1) };
    before.series[0].masks[0] = mask(1, 'Left kidney', { uncertainty: errors });
    now.series[0].masks[0] = mask(2, 'Left kidney', { uncertainty: { ...errors, volumeMm3: errorOf(30000) } });
    const review = async (request) => ({ ...(await reviewDicom(request)), ...(request.mask.endsWith('Left kidney') && { denseFoci: [measuredFocus], focusHistory: raisedHistory }) });
    await open({ ...withFeatures({ dicomReview: true }), reviewDicom: review }, timeline);
    expect(sheet().queryByRole('region', { name: 'Statistics' })).toBeNull();
    expect(section('Patient').getAllByRole('definition').map((item) => item.textContent)).toEqual(['female', '45-49', '80.5 kg', '1.7 m']);
    expect(cells(section('Organs').getByRole('table'))[1].slice(0, 3)).toEqual(['Left kidney', '60 ± 30 ml', '33 ± 1 HU']);
    expect(section('Organs').getByText(/^± is the measurement error/)).toBeTruthy();
    expect(section('Findings').getByText('Volume 50 ± 12 mm³, highest 900 HU, mean 480 HU, densest part 800 HU (780 to 1,100)')).toBeTruthy();
    expect(cells(section('Over time').getByRole('table', { name: 'Left kidney' }))[2]).toEqual(['2025-07-09', '60 ± 30 ml', '33 ± 1 HU', '-20 ± 30 ml (-25 %), within the measurement error']);
    expect(cells(section('Over time').getByRole('table', { name: 'Possible stone, left kidney' })).slice(3)).toEqual([
      ['2025-01-10', 'raised density', 'not measured', '78 ± 9 HU', '45 HU above the tissue around it (4.2 times its spread)'],
      ['2025-07-09', 'present', '5.2 ± 1.4 mm', '900 HU', '+1.2 ± 2 mm (+30 %), within the measurement error'],
    ]);
    expect(cells(section('Over time').getByRole('table', { name: 'Body weight, as stored with the scans' })).slice(1)).toEqual([['2025-01-10', '92 kg', '–', '–'], ['2025-07-09', '80.5 kg', '1.7 m', '-11.5 kg (-12.5 %)']]);
    await press('Copy this page as text');
    expect(writeText.mock.calls[0][0]).toContain('± is the measurement error');
  });
});
