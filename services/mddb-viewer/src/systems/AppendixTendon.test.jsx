// @vitest-environment jsdom
// The appendix and the attachments of tendons: what is listed, what is drawn, and that no answer sounds like a healthy finding.
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { openStation, press, settle, stubStation } from '../../test/station-env';
import { amount } from '../../test/systems-env';
import { appendixComparison, appendixOf, appendixTendonAnswers, enthesesComparison, enthesesOf, noAppendix, noEntheses } from '../../test/appendix-tendon-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

const writeText = vi.fn(async () => {});
beforeEach(() => {
  stubStation();
  vi.stubGlobal('navigator', { clipboard: { writeText } });
});
afterEach(cleanup);

const [APPENDIX, ENTHESES] = ['Look for the appendix', 'Examine the attachments'];
const panel = () => within(screen.getByRole('region', { name: 'Spine, aorta and body' }));
const dock = (name) => within(screen.getByRole('region', { name: `${name}, measurements` }));
const measure = async (name, patch) => {
  const opened = await openStation({ answers: appendixTendonAnswers(patch) });
  await press(new RegExp(`${name}$`), panel());
  await settle(12);
  return opened;
};
const marks = (name) => document.querySelectorAll(`[data-system="${name}"] path`).length;
const axial = () => screen.getByRole('application', { name: '2025-07-09, axial, image' }).closest('section').textContent;

describe('the appendix', () => {
  test('that was found has its measurements, a chart, places and no outline to store', async () => {
    const { client } = await measure(APPENDIX);
    const view = dock('Appendix');
    expect(view.getByText('A thin tube near the caecum may be the appendix.')).toBeTruthy();
    expect(view.getAllByText('The scan has no contrast agent.')).toHaveLength(1);
    expect(view.getByText('Longest extent 4 ± 0.8 mm')).toBeTruthy();
    expect(view.getByText(/^2 of 3 checks were passed\..*no probability\.$/)).toBeTruthy();
    expect(view.getByText('not measured, thinner than this scan can show')).toBeTruthy();
    expect(panel().queryByRole('button', { name: /Store outlines/ })).toBeNull();
    await press(/^1\. Dense object, possibly an appendicolith, appendix/, view);
    expect(axial()).toContain('41/80');
    expect(marks('appendix')).toBeGreaterThan(0);
    await press('Confirm', dock('Appendix'));
    expect(client.addDocument.mock.calls[0][0].key).toBe('dicom/s2/a/findings/appendix-possibleappendicolith-40-40-115');
    await press(/^Fluid without a wall, 9 mm from the tube/, dock('Appendix'));
    expect(axial()).toContain('37/80');
    await act(async () => fireEvent.change(dock('Appendix').getByRole('slider'), { target: { value: '1' } }));
    await settle();
    expect(dock('Appendix').getByText('4 mm from the caecum: 6.5 ± 0.8 mm, wall 2.4 mm, holds something dense')).toBeTruthy();
  });

  test('that was not found gives the reason, and neither numbers nor a chart', async () => {
    await measure(APPENDIX, { getDicomAppendix: async () => ({ appendix: noAppendix(), disclaimer: '' }) });
    const view = dock('Appendix');
    expect(view.getByText('The slices are 5 mm apart.')).toBeTruthy();
    expect(view.getByText('No place is suggested. That does not mean that nothing is there.')).toBeTruthy();
    expect(view.getByText('Not assessed: inflammation; tumours.')).toBeTruthy();
    expect(view.queryByRole('table')).toBeNull();
    expect(view.queryByRole('slider')).toBeNull();
  });

  test('is compared between two dates, also when one of them does not show it', async () => {
    await measure(APPENDIX);
    await press('Changes over time', dock('Appendix'));
    await settle(12);
    expect(dock('Appendix').getByText('A tube that may be the appendix was found on both dates.')).toBeTruthy();
    expect(within(dock('Appendix').getByRole('table', { name: 'The tube on both dates' })).getAllByRole('row')).toHaveLength(4);
    expect(dock('Appendix').getByText('Dense objects that may be appendicoliths: 0 on the earlier date, 1 on the later one.')).toBeTruthy();
    cleanup();
    await measure(APPENDIX, { compareDicomAppendix: async () => ({ beforeDate: '2025-01-10', afterDate: '2025-07-09', comparison: appendixComparison({ status: 'onlyAfter', largestDiameterMm: null, lengthMm: null, fatDifferenceHu: null }) }) });
    await press('Changes over time', dock('Appendix'));
    await settle(12);
    expect(dock('Appendix').getByText('A tube was found on the later date only. The scan can be the reason for that.')).toBeTruthy();
    expect(dock('Appendix').queryByRole('table')).toBeNull();
  });
});

describe('the attachments of tendons', () => {
  test('list the dense foci, both muscles and what was not looked at', async () => {
    const { client } = await measure(ENTHESES);
    const view = dock('Tendon attachments');
    expect(view.getByRole('row', { name: /Right iliac crest not assessed, it lies outside the scan/ })).toBeTruthy();
    expect(view.getByText('Measured at the height of the femoral heads.')).toBeTruthy();
    expect(view.getByText('touches it')).toBeTruthy();
    await press('3, right newSite', view);
    expect(axial()).toContain('61/80');
    expect(marks('entheses')).toBeGreaterThan(0);
    await press('Left greater trochanter', dock('Tendon attachments'));
    expect(axial()).toContain('21/80');
    await press(/^1\. Possible calcium in a tendon, left greater trochanter/, dock('Tendon attachments'));
    await press('Reject', dock('Tendon attachments'));
    expect(client.addDocument.mock.calls[0][0].key).toBe('dicom/s2/a/findings/entheses-possibletendoncalcification-left-greatertrochanter-20-40-130');
  });

  test('without the pelvis in the scan there is the reason and no table', async () => {
    await measure(ENTHESES, { getDicomEntheses: async () => ({ entheses: noEntheses(), disclaimer: '' }) });
    expect(dock('Tendon attachments').getByText('The pelvis was not found.')).toBeTruthy();
    expect(dock('Tendon attachments').queryByRole('table')).toBeNull();
  });

  test('are compared between two dates, with or without foci', async () => {
    await measure(ENTHESES);
    await press('Changes over time', dock('Tendon attachments'));
    await settle(12);
    const view = dock('Tendon attachments');
    expect(view.getByRole('table', { name: 'Dense focus, left greater trochanter' })).toBeTruthy();
    expect(view.getByText('found on the later date only. The scan can be the reason for that.')).toBeTruthy();
    expect(view.getByText('not compared, because the attachment was not looked at on the other date.')).toBeTruthy();
    expect(within(view.getByRole('table', { name: 'The muscle that bends the hip' })).getAllByRole('row')).toHaveLength(4);
    cleanup();
    const nothing = enthesesComparison({ foci: [], iliopsoas: { rightAreaCm2: null, leftAreaCm2: null, rightMeanHu: null, leftMeanHu: null } });
    await measure(ENTHESES, { compareDicomEntheses: async () => ({ beforeDate: '2025-01-10', afterDate: '2025-07-09', comparison: nothing }) });
    await press('Changes over time', dock('Tendon attachments'));
    await settle(12);
    expect(dock('Tendon attachments').getByText(/^No dense focus was found on either date\./)).toBeTruthy();
    expect(dock('Tendon attachments').queryByRole('table')).toBeNull();
  });
});

test('a full answer is not set apart from the rest of the page, a limited one is', async () => {
  const lineOf = (text) => screen.getByText(text).parentElement.className;
  await measure(APPENDIX, { getDicomAppendix: async () => ({ appendix: appendixOf({ status: 'found', statement: 'A thin tube leaves the caecum.' }), disclaimer: '' }), getDicomEntheses: async () => ({ entheses: enthesesOf({ status: 'assessed', statement: 'All sites were searched.' }), disclaimer: '' }) });
  expect(lineOf('A thin tube leaves the caecum.')).toContain('border-line');
  await press(/Examine the attachments$/, panel());
  await settle(12);
  expect(lineOf('All sites were searched.')).toContain('border-line');
  cleanup();
  await measure(APPENDIX);
  expect(lineOf('A thin tube near the caecum may be the appendix.')).toContain('border-info');
});

test('the page of results and its text have both', async () => {
  await measure(APPENDIX);
  await press(/Examine the attachments$/, panel());
  await settle(12);
  await press('Results');
  await settle(20);
  const page = within(screen.getByRole('dialog', { name: 'Results' }));
  expect(page.getByRole('table', { name: 'The tube that may be the appendix' })).toBeTruthy();
  expect(page.getByRole('table', { name: 'Dense foci near the attachments' })).toBeTruthy();
  await press('Copy this page as text', page);
  const text = writeText.mock.calls.at(-1)[0];
  expect(text).toContain('Largest outer diameter: 8 ± 0.8 mm.');
  expect(text).toContain('Dense focus 1, left greater trochanter: possible calcium in a tendon, longest 5 ± 0.8 mm');
});

test('a smaller left muscle keeps its difference below 0, with the error to both sides', async () => {
  const { iliopsoas } = enthesesOf();
  const sizes = { right: { ...iliopsoas.right, areaCm2: amount(27.4, 2) }, left: { ...iliopsoas.left, areaCm2: amount(24.6, 2) } };
  const areaDifferenceCm2 = { ...amount(-2.8, 2.4), percent: -10.2, beyondMeasurementError: true };
  await openStation({ answers: appendixTendonAnswers({ getDicomEntheses: async () => ({ entheses: enthesesOf({ iliopsoas: { ...iliopsoas, ...sizes, areaDifferenceCm2 } }), vesselsUsed: false, disclaimer: 'For a clinician to assess.' }) }) });
  await press(new RegExp(`${ENTHESES}$`), panel());
  await settle(12);
  await press('Results');
  await settle(20);
  const page = within(screen.getByRole('dialog', { name: 'Results' }));
  expect(page.getAllByText(/-2\.8 ± 2\.4 cm² \(-10\.2 %\)/).length).toBeGreaterThan(0);
  await press('Copy this page as text', page);
  const text = writeText.mock.calls.at(-1)[0];
  expect(text).toContain('left less right -2.8 ± 2.4 cm² (-10.2 %)');
  expect(`${text}${screen.getByRole('dialog', { name: 'Results' }).textContent}`).not.toMatch(/up to -/);
});
