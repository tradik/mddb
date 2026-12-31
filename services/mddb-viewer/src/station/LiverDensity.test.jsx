// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { cleanup, screen, within } from '@testing-library/react';
import { apiFailure, openStation, patient, press, settle, stubStation, type, withFeatures } from '../../test/station-env';
import { liverDensity, reviewOf } from '../../test/review-env';
import { besideSpleen, dateRows, densitiesOf, partRows } from '../lib/liver-density';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const FEATURES = withFeatures({ dicomReview: true });
const LIVER = 'dicom/s2/a/masks/Liver';
const KEY = 'dicom/s2/a/findings/density-liver';
/** Answers with `density` for the liver of the newest date. */
const reviewer = (density) => vi.fn(async ({ mask: name }) => reviewOf({ key: name, label: name.split('/').at(-1) }, [], name === LIVER && density ? { liverDensity: density } : {}));
const block = () => within(screen.getByRole('region', { name: 'Liver density, 2025-07-09' }));
const sheet = () => within(screen.getByRole('dialog', { name: 'Results' }));
const cells = (table) => within(table).getAllByRole('row').map((row) => [...row.cells].map((cell) => cell.textContent));
const analysed = async (density, options = {}) => {
  const reviewDicom = reviewer(density);
  const opened = await openStation({ ...options, answers: { ...FEATURES, reviewDicom } });
  await press('Analyse this date');
  await settle(10);
  return { ...opened, reviewDicom };
};
const withDecision = (reviewStatus) => {
  const timeline = patient();
  timeline.studies[1].series[0].findings = [{ key: KEY, text: 'Low liver density in: Liver.\n\nSeen before.', reviewStatus }];
  return timeline;
};

test('published values of the density stand here, those of the volume beside the organ', () => {
  const reference = (name) => ({ measurement: { name } });
  const [density] = densitiesOf([{ series: { key: 's' }, mask: { key: 'm', label: 'Liver' }, answer: { liverDensity: liverDensity(), references: [reference('volumeMl'), reference('meanHu')] } }]);
  expect(density.references).toEqual([reference('meanHu')]);
});

describe('the density of the liver', () => {
  test('stands in the review beside the spleen, and the suggestion is confirmed like others', async () => {
    const { client } = await analysed(liverDensity());
    expect(cells(block().getByRole('table'))).toEqual([['Organ', 'Mean', 'Median'], ['Liver', '38.2 HU', '38.2 HU'], ['Spleen', '52 HU', '52 HU']]);
    expect(block().getByText('Liver minus spleen: -13.8 HU, liver to spleen ratio 0.74.')).toBeTruthy();
    expect(block().getByText('The mean of the liver is low.')).toBeTruthy();
    expect(block().queryByText(/^Nothing is suggested/)).toBeNull();
    await type('Note', 'To discuss', block());
    await press('Confirm', block());
    await settle();
    const [[document]] = client.addDocument.mock.calls;
    expect(document).toMatchObject({ key: KEY, meta: { reviewStatus: ['confirmed'], studyDate: ['2025-07-09'] }, contentMd: 'Low liver density in: Liver. Confirmed, by a clinician.\n\nTo discuss' });
    expect(document.meta.sliceIndex).toBeUndefined();
    expect(block().getByText('Confirmed, by a clinician')).toBeTruthy();
  });

  test('a part of an uneven liver has a suggestion of its own', async () => {
    const parts = [{ name: 'upperRight', meanHu: 40, medianHu: 40 }, { name: 'lowerLeft', meanHu: 22, medianHu: 22 }];
    const { client } = await analysed(liverDensity({ spleen: undefined, parts, partSpreadHu: 18, suggestions: [{ suggestion: 'lowLiverDensity', part: 'lowerLeft', reasons: ['less dense than the rest'] }] }));
    expect(cells(block().getAllByRole('table')[1])).toEqual([['Part', 'Median', 'From the whole'], ['upper right part', '40 HU', '+1.8 HU'], ['lower left part', '22 HU', '-16.2 HU']]);
    expect(block().getByText(/^The spleen is not measured/)).toBeTruthy();
    await press('Reject', block());
    await settle();
    expect(client.addDocument.mock.calls[0][0]).toMatchObject({ key: `${KEY}-lower-left-part`, contentMd: 'Low liver density in: Liver, lower left part. Rejected, by a clinician.' });
    await press('Results');
    await settle(10);
    expect(sheet().getByText(/^Uneven\. .*lower left part 22 HU \(-16\.2 HU\)\.$/)).toBeTruthy();
  });

  test('contrast is named, and nothing is suggested', async () => {
    await analysed(liverDensity({ suggestions: [], contrastLimitsDensity: true, contrastReason: 'a kidney is bright' }));
    expect(block().getByText(/^Nothing is suggested .*: a kidney is bright\.$/)).toBeTruthy();
    expect(block().queryByText(/^Low liver density/)).toBeNull();
    await press('Results');
    await settle(10);
    expect(sheet().getByText(/^Nothing is suggested .*: a kidney is bright\.$/)).toBeTruthy();
  });

  test('a server without it shows nothing', async () => {
    await analysed(undefined);
    expect(screen.queryByText('Liver density')).toBeNull();
  });
});

describe('the density over time', () => {
  const table = () => screen.getByRole('table', { name: 'Liver density, mean' });

  test('has a row per date with the change, and names another tube voltage', async () => {
    await analysed(liverDensity());
    await press('Density over time');
    expect(cells(table())).toEqual([
      ['Date', 'Liver', 'Change', 'Spleen', 'Liver minus spleen', 'Change of that', 'Tube voltage'],
      ['2025-01-10', '55 HU', '–', '50 HU', '+5 HU', '–', '100 kV'],
      ['2025-07-09', '38.2 HU', '-16.8 HU', '52 HU', '-13.8 HU', '-18.8 HU', '120 kV'],
      ['The tube voltage differs.'],
    ]);
  });

  test('missing values stay open', () => {
    const [first, second] = dateRows({ dates: [{ studyDate: 'a', meanHu: 50 }, { studyDate: 'b', meanHu: 51 }], changes: [{ meanDifferenceHu: 1, limits: [] }] });
    expect(first).toEqual({ date: 'a', liver: '50 HU', change: '–', spleen: '–', difference: '–', differenceChange: '–', voltage: '–', note: '' });
    expect(second).toMatchObject({ change: '+1 HU', differenceChange: '–', note: '' });
    const [least] = densitiesOf([{ series: { key: 's' }, mask: { key: 'm', label: 'Liver' }, answer: { liverDensity: liverDensity({ contrastLimitsDensity: true, liverToSpleenRatio: undefined, partSpreadHu: 10, parts: [{ name: 'middle', medianHu: 30 }] }) } }]);
    expect(least.limit).toBe('');
    expect(besideSpleen(least)).toContain('ratio –');
    expect(partRows(least)[0].name).toBe('middle');
  });

  const openOverTime = async (answers) => {
    await openStation({ answers });
    await press('The liver over time');
    await settle();
  };

  test('is measured when asked for', async () => {
    const reviewDicom = reviewer(liverDensity());
    await openOverTime({ ...FEATURES, reviewDicom });
    await press('Measure the density on every date');
    await settle(10);
    expect(reviewDicom.mock.calls.map(([{ mask }]) => mask)).toEqual([LIVER]);
    expect(table()).toBeTruthy();
  });

  test('says when it fails, and is not offered by a server without the review', async () => {
    let fail;
    await openOverTime({ ...FEATURES, reviewDicom: () => new Promise((_, reject) => { fail = reject; }) });
    await press('Measure the density on every date');
    expect(screen.getByRole('button', { name: 'Measuring the density…' }).disabled).toBe(true);
    fail(apiFailure(409, 'too small'));
    await settle(10);
    expect(screen.getByRole('button', { name: 'Measure the density on every date' })).toBeTruthy();
    expect(screen.getAllByText(/too small/)).toHaveLength(2);
    cleanup();
    await openOverTime({});
    expect(screen.queryByRole('button', { name: /the density/ })).toBeNull();
  });

  test('is not offered where there is nothing to measure or the server does not measure it', async () => {
    await openOverTime({ ...FEATURES, reviewDicom: reviewer(undefined) });
    await press('Measure the density on every date');
    await settle(10);
    expect(screen.queryByRole('button', { name: /the density/ })).toBeNull();
    cleanup();
    const timeline = patient();
    timeline.studies[1].series[0].masks.pop();
    await openStation({ timeline, answers: FEATURES });
    await press('The left kidney over time');
    await type('Show', 'Liver');
    await settle();
    expect(screen.queryByRole('button', { name: /the density/ })).toBeNull();
  });
});

describe('the results', () => {
  const open = async (density, timeline) => {
    await openStation({ timeline, answers: { ...FEATURES, reviewDicom: reviewer(density) } });
    await press('Results');
    await settle(12);
  };

  test('list the values, the suggestion without an image, and the dates', async () => {
    await open(liverDensity());
    expect(sheet().getByText('Liver: mean 38.2 HU, median 38.2 HU.')).toBeTruthy();
    const findings = within(sheet().getByRole('region', { name: 'Findings' }));
    expect(findings.getByRole('heading', { name: 'Low liver density, Liver' })).toBeTruthy();
    expect(findings.getByText('Suggested')).toBeTruthy();
    expect(findings.queryByRole('button', { name: /^Open in/ })).toBeNull();
    expect(findings.queryByText(/^A size across the slices/)).toBeNull();
    expect(sheet().getByRole('table', { name: 'Liver density, mean' })).toBeTruthy();
    const writeText = vi.fn(async () => {});
    vi.stubGlobal('navigator', { clipboard: { writeText } });
    await press('Copy this page as text');
    const [[text]] = writeText.mock.calls;
    for (const line of ['LIVER DENSITY\nLiver: mean 38.2 HU', '- Low liver density, Liver: Suggested\n  The mean of the liver is low', 'LIVER DENSITY OVER TIME\nabout 6 months before this study: liver 55 HU', 'change -18.8 HU, tube voltage 120 kV\n  The tube voltage differs.']) expect(text).toContain(line);
  });

  test('a rejected suggestion is folded away with its note', async () => {
    await open(liverDensity({ dates: [], changes: [] }), withDecision('rejected'));
    const folded = within(within(sheet().getByRole('region', { name: 'Findings' })).getByRole('group'));
    expect(folded.getByText('Note: Seen before.')).toBeTruthy();
    expect(sheet().queryByRole('region', { name: 'Other stored notes' })).toBeNull();
    expect(sheet().queryByRole('table', { name: 'Liver density, mean' })).toBeNull();
  });
});
