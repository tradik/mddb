// @vitest-environment jsdom
// Published values beside measurements: in the review, in the system panels and on the page of results.
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { openStation, press, settle, stubStation } from '../../test/station-env';
import { reviewOf } from '../../test/review-env';
import { bodyOf, spineOf, systemAnswers } from '../../test/systems-env';
import { STATEMENT, applied, assessment, volumeAssessment } from '../../test/ranges-env';
import { KINDS } from '../../test/facts-env';
import { barOf, referenceLines } from '../lib/reference-ranges';
import RangeBar from './RangeBar';
import { RangeRow, RangeStatement } from './RangeTable';
import { Assessment } from './ReferenceRanges';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

const writeText = vi.fn(async () => {});
beforeEach(() => {
  stubStation();
  sessionStorage.clear();
  vi.stubGlobal('navigator', { clipboard: { writeText } });
});
afterEach(cleanup);

const flags = { dicomReview: true, dicomReferences: true, dicomFacts: true, dicomSpine: true, dicomBody: true };
const withReferences = (request, references) => (request.references === false ? {} : { references });
const answers = () => ({
  ...systemAnswers(), listFeatures: async () => ({ features: [{ name: 'dicom', enabled: true }], ...flags }), getDicomFacts: async () => ({ facts: [], kinds: KINDS, needed: [] }),
  reviewDicom: vi.fn(async ({ mask: name, ...request }) => reviewOf({ key: name, label: name.split('/').at(-1) }, [], withReferences(request, [volumeAssessment()]))),
  getDicomSpine: vi.fn(async (request) => ({ spine: spineOf(), disclaimer: '', ...withReferences(request, [assessment('trabecularHu', [applied('bone', { unit: 'HU' })], { measurement: { place: 'L1' } })]) })),
  getDicomBody: vi.fn(async (request) => ({ body: bodyOf(), spineUsed: true, stated: {}, disclaimer: '', ...withReferences(request, [assessment('muscleCm2', [])]) })),
});
const analysed = async () => {
  const given = answers();
  await openStation({ answers: given });
  await press('Analyse this date');
  await settle(12);
  return given;
};
const switchOf = () => screen.getAllByRole('checkbox', { name: 'Show reference ranges' }).at(-1);
const toggle = async () => {
  await act(async () => fireEvent.click(switchOf()));
  await settle(12);
};

test('stand in the review with every study, and a missing fact leads to the card of the patient', async () => {
  await analysed();
  const [block] = screen.getAllByRole('region', { name: 'Published values: Volume' });
  const view = within(block);
  expect(view.getAllByRole('img')).toHaveLength(2);
  expect(view.getByRole('img', { name: /^Below the range from the 5th to the 95th percentile/ })).toBeTruthy();
  expect(view.getByText(/They place the value on different sides of their ranges\.$/)).toBeTruthy();
  expect(view.getByText(/Not applicable: height not known; sex not known\./)).toBeTruthy();
  expect(view.getByRole('link', { name: /^doi:10\.0000\/first/ }).getAttribute('href')).toBe('https://doi.org/10.0000/first');
  expect(screen.getAllByText(STATEMENT).length).toBeGreaterThan(0);
  await press('Enter height', view);
  await settle(6);
  expect(screen.getByRole('dialog', { name: /patient/i })).toBeTruthy();
});

test('can be left out, which the server is told, and are asked for again when they are wanted', async () => {
  sessionStorage.setItem('mddb-viewer-reference-ranges', 'off');
  const given = await analysed();
  await press('Measure all');
  await settle(20);
  expect(given.reviewDicom.mock.calls.every(([{ references }]) => references === false)).toBe(true);
  expect(screen.queryByText(STATEMENT)).toBeNull();
  const before = given.reviewDicom.mock.calls.length;
  await toggle();
  expect(sessionStorage.getItem('mddb-viewer-reference-ranges')).toBe('on');
  expect(given.reviewDicom.mock.calls.slice(before).every(([{ references }]) => references === true)).toBe(true);
  expect(given.getDicomSpine.mock.calls.at(-1)[0].references).toBe(true);
  expect(screen.getAllByText(STATEMENT).length).toBeGreaterThan(0);
  const asked = given.reviewDicom.mock.calls.length;
  await toggle();
  await toggle();
  expect(given.reviewDicom.mock.calls).toHaveLength(asked);
});

test('are a column on the page of results that opens, and a part of its text', async () => {
  await analysed();
  await press('Measure all');
  await settle(20);
  await press('Results');
  await settle(20);
  const sheet = within(screen.getByRole('dialog', { name: 'Results' }));
  const organs = within(sheet.getByRole('region', { name: 'Organs' }));
  const [opener] = organs.getAllByRole('button', { name: /first A et al\. 2020: at the 38th percentile/ });
  expect(opener.getAttribute('aria-expanded')).toBe('false');
  await act(async () => fireEvent.click(opener));
  expect(organs.getByRole('region', { name: 'Published values: Volume' })).toBeTruthy();
  expect(sheet.getByRole('table', { name: 'Spine, against published values' })).toBeTruthy();
  expect(within(sheet.getByRole('table', { name: 'Body composition, against published values' })).getByText('no published values')).toBeTruthy();
  await press('Copy this page as text', sheet);
  expect(writeText.mock.calls.at(-1)[0]).toContain('AGAINST PUBLISHED VALUES\nLeft kidney\n  Volume: 160 ± 6 ml');
  await act(async () => fireEvent.click(sheet.getByRole('checkbox', { name: 'Show reference ranges' })));
  expect(organs.queryByText('Against published values')).toBeNull();
  await press('Copy this page as text', sheet);
  expect(writeText.mock.calls.at(-1)[0]).not.toContain('AGAINST PUBLISHED VALUES');
});

test('a bar tells its parts apart by shape, and an end the study does not give is open', () => {
  const partsOf = (patch) => {
    const { container } = render(<RangeBar bar={barOf(applied('a', patch))} label="Within" />);
    const count = (name) => container.querySelectorAll(`[data-${name}]`).length;
    const shown = [count('range'), count('expected'), count('cut-off'), count('error'), count('value'), container.querySelectorAll('[stop-opacity="0"]').length];
    cleanup();
    return shown;
  };
  expect(partsOf({})).toEqual([1, 1, 0, 1, 1, 0]);
  expect(partsOf({ range: { to: 200 } })).toEqual([1, 1, 0, 1, 1, 1]);
  expect(partsOf({ range: { from: 100 } })).toEqual([1, 1, 0, 1, 1, 1]);
  expect(partsOf({ range: undefined, expected: undefined, cutOffs: [{ value: 110 }] })).toEqual([0, 0, 1, 1, 1, 0]);
});

test('without the right to write no fact can be entered from here, and nothing published needs no statement', () => {
  render(<Assessment assessment={volumeAssessment()} />);
  expect(screen.getAllByRole('img')).toHaveLength(2);
  expect(screen.queryByRole('button')).toBeNull();
  const { container } = render(<RangeStatement lists={[{}, { references: [] }]} />);
  expect(container.childElementCount).toBe(0);
});

test('a row about several measurements names each, and one without any has a dash', () => {
  render(<table><tbody><RangeRow span={1} references={[volumeAssessment(), assessment('meanHu', [])]}><td>Liver</td></RangeRow><RangeRow span={1}><td>Spleen</td></RangeRow></tbody></table>);
  const [liver, spleen] = screen.getAllByRole('row');
  expect(within(liver).getByText('Mean density, no published values')).toBeTruthy();
  expect(within(spleen).getByText('–')).toBeTruthy();
});

test('a weight taken too long before the scan is warned of beside the bar, in the row and in the text', () => {
  const warning = 'The weight was taken 400 days from the study.';
  const old = { ...volumeAssessment(), outsideWindow: true, warning };
  render(<table><tbody><RangeRow span={1} references={[old, { ...assessment('meanHu', [applied('b')]), warning }]}><td>Liver</td></RangeRow></tbody></table>);
  expect(screen.getAllByText(warning)).toHaveLength(1);
  fireEvent.click(screen.getByRole('button', { name: /first A/ }));
  expect(within(screen.getByRole('region', { name: 'Published values: Volume' })).getByText(warning)).toBeTruthy();
  expect(screen.getAllByText(warning)).toHaveLength(2);
  expect(referenceLines([old]).slice(0, 2)).toEqual(['Volume: 160 ± 6 ml', `  ${warning}`]);
});
