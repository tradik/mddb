// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { apiFailure, expectFocusBack, openStation, patient, press, settle, stubStation, type, withFeatures } from '../../test/station-env';
import { denseFocus, reviewOf } from '../../test/review-env';
import { languageCodes } from '../lib/explanations';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(() => {
  stubStation();
  window.print = vi.fn();
});
afterEach(cleanup);

const FEATURES = withFeatures({ dicomReview: true, dicomExplain: true });
const explanation = (n, patch = {}) => ({ key: `e${n}`, status: 'draft', text: `Text ${n}`, language: 'en', readingLevel: 'simple', sent: { instructions: 'Explain it.', message: '{"organs":[]}' }, disclaimer: 'Checked by your clinician.', createdAt: 1751970000 + n, ...patch });
const approvedOne = (n, patch) => explanation(n, { key: `e${n}/approved`, draftKey: `e${n}`, sent: undefined, status: 'approved', approvedBy: 'dr-a', approvedAt: 1751990000 + n, ...patch });
const dialog = () => within(screen.getByRole('dialog', { name: 'Explanation for the patient' }));
/** Opens the explanations of the newest study, with `foci` in its left kidney and what is `stored`. */
const open = async ({ stored = [], foci = [], readOnly, answers } = {}) => {
  const timeline = patient();
  timeline.studies[1].series[0].findings = [{ key: 'dicom/s2/a/findings/x', text: 'Differs.\n\nA note.', reviewStatus: 'confirmed' }];
  const opened = await openStation({ timeline, readOnly, answers: {
    ...FEATURES, getDicomExplanations: async () => stored,
    reviewDicom: async ({ mask: name }) => reviewOf({ key: name, label: name.split('/').at(-1) }, [], { denseFoci: name.endsWith('Left kidney') ? foci : [] }), ...answers,
  } });
  await press('Results');
  await settle(12);
  await press('Explanation for the patient');
  await settle();
  return opened;
};

describe('an explanation for the patient', () => {
  test('is drafted, edited and approved, and only then printed or copied', async () => {
    const { client } = await open({ stored: [approvedOne(0)], answers: {
      explainDicom: async () => ({ explanation: explanation(1), notIncluded: ['dicom/s2/a/findings/x', 'gone'] }),
      approveDicomExplanation: async ({ text }) => ({ explanation: approvedOne(1, { text }) }),
    } });
    expect(dialog().getByText(/^Sent to the model provider .* Not sent: who the patient is, dates and images\./)).toBeTruthy();
    expect(dialog().queryByText(/not yet confirmed/)).toBeNull();
    await type('Language', 'pl', dialog());
    await type('Reading level', 'simple', dialog());
    await type('Note to the model (optional)', ' Keep it calm. ', dialog());
    await press('Write a draft', dialog());
    expect(client.getDicomExplanations.mock.calls[0][0]).toEqual({ collection: 'scans', key: 'dicom/s2' });
    expect(client.explainDicom.mock.calls[0][0]).toEqual({ collection: 'scans', key: 'dicom/s2', language: 'pl', readingLevel: 'simple', focus: 'Keep it calm.' });
    expect(dialog().getByText(/^DRAFT, not for the patient/)).toBeTruthy();
    expect(dialog().getByText(/^Explain it\.[^]*"organs"/)).toBeTruthy();
    expect(dialog().getByText('gone')).toBeTruthy();
    expect(dialog().getByText('Differs.')).toBeTruthy();
    expect(dialog().getByText('Only an explanation approved by a clinician can be printed.').className).toBe('hidden print:block');
    expect(dialog().queryByRole('button', { name: /Print|Copy/ })).toBeNull();
    await type('Text for the patient', '<b>Edited</b> ', dialog());
    // The edited text stays while the dialog is closed.
    await press('Close the explanation');
    expect(screen.getByRole('dialog', { name: 'Results' })).toBeTruthy();
    await press('Explanation for the patient');
    await press('Open', within(dialog().getByRole('region', { name: 'Drafts' })));
    expect(dialog().getByLabelText('Text for the patient').value).toBe('<b>Edited</b> ');
    await press('Approve', dialog());
    expect(client.approveDicomExplanation.mock.calls[0][0]).toEqual({ collection: 'scans', key: 'e1', text: '<b>Edited</b>' });
    const page = within(dialog().getByRole('article', { name: 'Approved explanation' }));
    expect(page.getByText('<b>Edited</b>')).toBeTruthy(); // plain text, never HTML
    expect(page.getByText(/^Approved by dr-a, .*2025/)).toBeTruthy();
    expect(dialog().queryByText(/^Only an explanation approved/)).toBeNull();
    await press('Print for the patient');
    expect(window.print).toHaveBeenCalled();
    const writeText = vi.fn(async () => {});
    await press('All explanations');
    await press('Open', within(dialog().getByRole('region', { name: 'Drafts' }))); // the approved text can be changed
    expect(dialog().getByLabelText('Text for the patient').value).toBe('<b>Edited</b> ');
    await press('All explanations');
    await act(async () => fireEvent.click(within(dialog().getByRole('region', { name: 'Approved' })).getAllByRole('button')[0]));
    vi.stubGlobal('navigator', { clipboard: { writeText }, language: 'en-GB' });
    await press('Copy as text', dialog());
    expect(writeText.mock.calls[0][0]).toMatch(/^<b>Edited<\/b>\n\nChecked by your clinician\.\n\nApproved by dr-a, .*\.$/);
  });

  test('published estimates go to the model only when they are asked for', async () => {
    const answers = { explainDicom: async () => ({ explanation: explanation(1), notIncluded: [] }), ...withFeatures({ dicomReview: true, dicomExplain: true, dicomStoneFacts: true }) };
    const { client } = await open({ answers });
    const box = dialog().getByRole('checkbox', { name: 'Include the published estimates of treatments' });
    expect(box.checked).toBe(false);
    await act(async () => fireEvent.click(box));
    await press('Write a draft', dialog());
    expect(client.explainDicom.mock.calls[0][0]).toMatchObject({ includeOutcomeEstimates: true });
  });

  test('findings nobody decided about are named, and can be decided first', async () => {
    const other = denseFocus({ centre: { slice: 60, row: 20, column: 40 } });
    await open({ foci: [denseFocus()] });
    expect(dialog().getByText(/^1 finding is not yet confirmed; it will/)).toBeTruthy();
    cleanup();
    await open({ foci: [denseFocus(), other] });
    expect(dialog().getByText(/^2 findings are not yet confirmed; they will/)).toBeTruthy();
    await press('Decide them first');
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.getByRole('tab', { name: 'Review' }).getAttribute('aria-selected')).toBe('true');
  });

  test('approved versions are listed, the newest first', async () => {
    await open({ stored: [approvedOne(1), approvedOne(2, { language: 'de', disclaimer: 'Said by the server.' }), explanation(3), explanation(2, { sent: undefined }), approvedOne(4, { status: 'altered' })] });
    const approved = within(dialog().getByRole('region', { name: 'Approved' }));
    expect(approved.getAllByRole('listitem').map((item) => item.textContent)).toEqual([expect.stringMatching(/^Approved by dr-a.*Deutsch/), expect.stringMatching(/English/)]);
    await act(async () => fireEvent.click(approved.getAllByRole('button')[0]));
    expect(dialog().getByText('Said by the server.')).toBeTruthy();
    await press('All explanations');
    expect(dialog().getByText(/^Approved texts changed afterwards .*: 1\./)).toBeTruthy();
    await act(async () => fireEvent.click(within(dialog().getByRole('region', { name: 'Drafts' })).getAllByRole('button')[1]));
    expect(dialog().getByLabelText('Text for the patient').value).toBe('Text 2');
    expect(dialog().getByText('It is not stored with this draft.')).toBeTruthy();
    await act(async () => fireEvent(screen.getByRole('dialog', { name: 'Explanation for the patient' }), new Event('cancel', { cancelable: true })));
    expect(screen.queryByRole('dialog', { name: 'Explanation for the patient' })).toBeNull();
    expect(screen.getByRole('dialog', { name: 'Results' })).toBeTruthy();
  });

  test('Escape gives the focus back to the button that opened it, in the results below', async () => {
    await open();
    await press('Close the explanation');
    await expectFocusBack('Explanation for the patient', 'Explanation for the patient');
    expect(screen.getByRole('dialog', { name: 'Results' })).toBeTruthy();
  });

  test('an account that may only read sees approved ones', async () => {
    await open({ readOnly: true });
    expect(dialog().getByText(/^Your account can read approved explanations/)).toBeTruthy();
    expect(dialog().getByText('None is approved for this study yet.')).toBeTruthy();
    expect(dialog().queryByRole('region', { name: 'Drafts' })).toBeNull();
    expect(dialog().queryByRole('button', { name: 'Write a draft' })).toBeNull();
  });

  test('says when the model is busy, and when a text was not approved', async () => {
    let fail;
    await open({ stored: [explanation(1)], answers: {
      explainDicom: () => new Promise((_, reject) => { fail = reject; }), approveDicomExplanation: async () => { throw apiFailure(409, 'changed meanwhile'); },
    } });
    await press('Write a draft', dialog());
    expect(dialog().getByRole('button', { name: 'Waiting for the model…' }).disabled).toBe(true);
    await act(async () => fail(apiFailure(503, 'try again later')));
    expect(dialog().getByRole('alert').textContent).toContain('The server is busy, try again in a moment');
    await press('Open', dialog());
    await press('Approve', dialog());
    expect(dialog().getByRole('alert').textContent).toContain('changed meanwhile');
    expect(dialog().getByLabelText('Text for the patient').value).toBe('Text 1');
  });

  test('a server without it says so', async () => {
    await openStation({ answers: { ...withFeatures({}), getDicomExplanations: async () => { throw apiFailure(404, 'not found'); } } });
    await press('Results');
    expect(screen.getByText(/^This server does not draft explanations/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Explanation for the patient' })).toBeNull();
    cleanup();
    await open({ stored: [approvedOne(1)], answers: withFeatures({}) }); // written while it was set up
    expect(dialog().getByText(/^This server does not draft explanations/)).toBeTruthy();
    expect(dialog().getByRole('region', { name: 'Approved' })).toBeTruthy();
  });
});

test('the language of the browser can always be chosen', () => {
  vi.stubGlobal('navigator', { language: 'eo' });
  expect(languageCodes()).toContain('eo');
});
