// @vitest-environment jsdom
// The blood vessels: with contrast agent, without it, over time, in 3D and on the page of results. And what a scan too large for full resolution says.
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { apiFailure, openStation, press, renderer, settle, stubStation } from '../../test/station-env';
import { plainVessels, vesselsAnswers, vesselsComparison, vesselsOf } from '../../test/vessels-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

const writeText = vi.fn(async () => {});
beforeEach(() => {
  stubStation();
  renderer.setModels.mockClear();
  vi.stubGlobal('navigator', { clipboard: { writeText } });
});
afterEach(cleanup);

const panel = () => within(screen.getByRole('region', { name: 'Spine, aorta and body' }));
const dock = () => within(screen.getByRole('region', { name: 'Blood vessels, measurements' }));
const measure = async (vessels, patch) => {
  const opened = await openStation({ answers: vesselsAnswers(vessels, patch) });
  await press(/Examine the blood vessels$/, panel());
  await settle(12);
  return opened;
};
const axial = () => screen.getByRole('application', { name: '2025-07-09, axial, image' }).closest('section').textContent;
const LIMIT = { setting: 'MADE_UP_LIMIT', limitBytes: 805306368, neededBytes: 840957952 };
const REASON = 'The series is too large to be measured at full resolution.';

describe('the blood vessels', () => {
  test('that were followed have a chart, tables and places to review', async () => {
    const { client } = await measure();
    const view = dock();
    expect(view.getByText('Arteries: Two segments were followed.')).toBeTruthy();
    for (const name of ['Vessels that were followed', 'Left beside right', 'Blood and large vessels']) expect(view.getByRole('table', { name })).toBeTruthy();
    expect(document.querySelectorAll('[data-system="vessels"] path').length).toBeGreaterThan(0);
    await press('Left renal artery', view);
    expect(axial()).toContain('51/80');
    expect(dock().getByLabelText('Vessel in the chart').value).toBe('arterial 1');
    await act(async () => fireEvent.change(dock().getByRole('slider'), { target: { value: '4' } }));
    await settle();
    expect(dock().getByText(/below what this scan can measure$/)).toBeTruthy();
    await act(async () => fireEvent.change(dock().getByLabelText('Vessel in the chart'), { target: { value: 'arterial 0' } }));
    expect(dock().getByText('It is taken for the aorta.')).toBeTruthy();
    await press(/^Right renal artery, 12 mm/, dock());
    expect(axial()).toContain('49/80');
    await press(/^1\. Narrow place, left renal artery/, dock());
    await press('Confirm', dock());
    expect(client.addDocument.mock.calls[0][0].key).toBe('dicom/s2/a/findings/vessels-narrowing-50-45-135');
  });

  test('show in 3D without a stored outline', async () => {
    await measure();
    await press('In 3D', panel());
    await settle(8);
    expect(screen.getByText('Arteries, 2025-07-09')).toBeTruthy();
    expect(renderer.setModels.mock.calls.at(-1)[0].length).toBeGreaterThan(0);
  });

  test('without contrast agent the page says so and has no chart', async () => {
    await measure(plainVessels());
    const view = dock();
    expect(view.getByText(/^No contrast agent: branches cannot be followed\./)).toBeTruthy();
    expect(view.queryByRole('slider')).toBeNull();
    expect(view.queryByRole('table', { name: 'Vessels that were followed' })).toBeNull();
    expect(view.getByText(/^No place is suggested\./)).toBeTruthy();
  });

  test('two dates are compared, and what was measured in averaged voxels is named for each', async () => {
    const reduced = { reason: REASON, limit: LIMIT };
    await measure(undefined, { compareDicomVessels: async () => ({ beforeDate: '2025-01-10', afterDate: '2025-07-09', comparison: vesselsComparison(), beforeReducedResolution: reduced }) });
    await press('Changes over time', dock());
    await settle(12);
    expect(dock().getByRole('table', { name: 'Left renal artery' })).toBeTruthy();
    expect(dock().getByRole('table', { name: 'Calcium in the walls beside the aorta' })).toBeTruthy();
    expect(dock().getByText(`2025-01-10: ${REASON}`)).toBeTruthy();
    expect(dock().queryByText(`2025-07-09: ${REASON}`)).toBeNull();
    expect(dock().getByText(/^MADE_UP_LIMIT allows 768 MiB\. Full resolution of this series needs 802 MiB\.$/).closest('details').open).toBe(false);
  });

  test('are part of the results and of their text', async () => {
    await measure(vesselsOf({ warnings: [`${REASON} Small vessels can be missing.`, 'The slices are thick.'], reducedResolution: { reason: REASON } }));
    expect(dock().getAllByText(`${REASON} Small vessels can be missing.`)).toHaveLength(1);
    await press('Results');
    await settle(20);
    const sheet = within(screen.getByRole('dialog', { name: 'Results' }));
    expect(sheet.getByRole('table', { name: 'Vessels that were followed' })).toBeTruthy();
    await press('Copy this page as text', sheet);
    expect(writeText.mock.calls.at(-1)[0]).toContain(`BLOOD VESSELS\n${REASON} Small vessels can be missing.\nThe arteries are filled.`);
  });

  test('a refusal has the sentence for the clinician, and the setting of the server folded away', async () => {
    const operator = 'MADE_UP_LIMIT allows 100 MiB.';
    await measure(undefined, { getDicomVessels: async () => { throw apiFailure(413, 'too large', { error: 'too large', reason: 'tooLarge', message: REASON, operator }); } });
    const detail = panel().getByText(operator).closest('details');
    expect(detail.open).toBe(false);
    expect(within(detail).getByText('For the operator of the server')).toBeTruthy();
  });
});
