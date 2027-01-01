// @vitest-environment jsdom
// Explanations compared for a dense focus: the inputs, the result, what is stored, and the fold in the results.
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { apiFailure, expectFocusBack, key, openStation, press, settle, stubStation, type, withFeatures } from '../../test/station-env';
import { PRIORS, calculated, needsInput, notApplicable, storedCalculation } from '../../test/history-env';
import { reportOf } from '../../test/report-env';
import { denseFocus, reviewOf } from '../../test/review-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const MASK = 'dicom/s2/a/masks/Left kidney';
const dialog = () => within(screen.getByRole('dialog', { name: /^Explanations compared/ }));
const part = (name) => within(dialog().getByRole('region', { name }));
const group = (name) => within(dialog().getByRole('group', { name }));
const enter = (name, field, value) => type(`${field}, %`, value, group(name));
const calculate = async () => { await act(async () => fireEvent.submit(dialog().getByRole('form', { name: 'Inputs' }))); await settle(4); };
const open = async ({ answers, readOnly, weigh = async () => needsInput, stored = [] } = {}) => {
  const focus = denseFocus();
  const opened = await openStation({ readOnly, answers: {
    ...withFeatures({ dicomReview: true, dicomHypotheses: true }), weighDicomHypotheses: vi.fn(weigh), getStoredDicomHypotheses: async () => ({ hypotheses: stored }),
    reviewDicom: async ({ mask }) => reviewOf({ key: mask, label: mask.split('/').at(-1) }, [], mask === MASK ? { denseFoci: [focus], focusHistory: [{ centreMm: focus.centreMm, dates: [{ studyDate: '2025-07-09', seriesKey: 'dicom/s2/a', state: 'present', focus }] }] } : {}),
    ...answers,
  } });
  await press('Analyse this date');
  await settle(10);
  await key('n');
  await press('Compare explanations');
  await settle();
  return opened;
};

describe('the inputs', () => {
  test('start empty, with what to look for, and are sent as shares', async () => {
    const { client } = await open({ weigh: async ({ settings }) => (Object.keys(settings.factors).length === 0 ? needsInput : calculated({ settings })) });
    expect(client.weighDicomHypotheses.mock.calls[0][0]).toEqual({ collection: 'scans', subjectId: 'subject-1', focus: { mask: MASK, centre: { slice: 41, row: 26, column: 51 } }, settings: { factors: {} }, store: undefined });
    expect(dialog().getByText(/This is a calculation. It is not a diagnosis./)).toBeTruthy();
    expect(dialog().getAllByRole('spinbutton').map(({ value }) => value).filter(Boolean)).toEqual([]);
    expect(dialog().getAllByText('To be entered')).toHaveLength(3);
    expect(dialog().getByText(`What to look for: ${PRIORS[0]}.`)).toBeTruthy();
    expect(dialog().getByText('Basis: the published rates do not cover this time.')).toBeTruthy();
    expect(dialog().getByText('Inputs are missing, so only ranges can be given.')).toBeTruthy();
    expect([...document.querySelectorAll('[data-range]')].map((bar) => bar.dataset.range)).toEqual(['0.9', '1']);
    expect(document.querySelector('[data-share]')).toBeNull();

    await enter(PRIORS[0], 'Value', '40');
    await enter(PRIORS[1], 'Value', '90');
    expect(dialog().getByText('The priors add up to 130 %. They must add up to 100 %.')).toBeTruthy();
    expect(dialog().getByRole('button', { name: 'Calculate' }).disabled).toBe(true);
    await enter(PRIORS[1], 'Value', '60');
    await enter(PRIORS[0], 'Lowest', '50');
    expect(dialog().getByText('Enter both ends of the range or neither.')).toBeTruthy();
    await enter(PRIORS[0], 'Highest', '45');
    expect(dialog().getByText('The lowest value is above the highest.')).toBeTruthy();
    await enter(PRIORS[0], 'Highest', '60');
    expect(dialog().getByText('The value lies outside its range.')).toBeTruthy();
    await enter(PRIORS[0], 'Lowest', '20');
    await enter('A new stone forms', 'Value', '');
    expect(dialog().getByText('The inputs changed. The result is of those before.')).toBeTruthy();
    await calculate();
    expect(client.weighDicomHypotheses.mock.calls[1][0].settings).toEqual({ factors: { priorResidual: { value: 0.4, low: 0.2, high: 0.6 }, priorCleared: { value: 0.6 } } });
    expect(dialog().queryByText('To be entered')).toBeNull();
    expect(dialog().getByText('Not used here (1)')).toBeTruthy();
  });

  test('a refusal keeps what was typed', async () => {
    let calls = 0;
    await open({ weigh: async () => { calls += 1; if (calls > 1) throw apiFailure(400, 'wrong'); return needsInput; } });
    await enter(PRIORS[0], 'Value', '40');
    await calculate();
    expect(dialog().getByRole('alert')).toBeTruthy();
    expect(group(PRIORS[0]).getByLabelText('Value, %').value).toBe('40');
  });
});

describe('the result', () => {
  test('has shares with ranges, what moves them, the curve, the evidence and the sources', async () => {
    await open({ weigh: async () => calculated() });
    expect(part('Result').getByText('30 % (20 to 50 %)')).toBeTruthy();
    expect([...document.querySelectorAll('[data-share]')].map((bar) => bar.dataset.share)).toEqual(['0.3', '0.7']);
    // The likeliest one first, with its strongest input on top, in the colour of its class.
    const moves = part('What moves the result');
    expect(moves.getByRole('button', { name: 'A new stone' }).getAttribute('aria-pressed')).toBe('true');
    expect([...document.querySelectorAll('[data-class]')].map((bar) => bar.dataset.class)).toEqual(['assumed', 'published']);
    expect(moves.getByText('50 % with this input at 20 %, 90 % at 60 %')).toBeTruthy();
    expect(moves.getByText('These do not move it: It is found again.')).toBeTruthy();
    expect(moves.getByText('Assumed inputs account for 60 % of the spread of the result.')).toBeTruthy();
    await press('A fragment left by the treatment', moves);
    expect(moves.getByText(/^A fragment left by the treatment: 30 %/)).toBeTruthy();

    const over = part('The result over one input');
    expect(over.getByRole('img', { name: 'Share of every explanation over: A fragment stays' })).toBeTruthy();
    await press('other', over);
    expect(over.getByRole('img', { name: 'Share of every explanation over: other' })).toBeTruthy();
    expect(over.getAllByText('50 % (20 to 80 %)')).toHaveLength(4);

    const from = part('What it starts from');
    ['2025-01-10: dense focus seen', '2025-07-09: cannot be judged, contrast medium', '2025-01-20: Shock wave treatment', '2025-03: Ureteroscopy, counted as 2025-03-15. Not used: it is about the other side', 'The slices are thick.',
      'The focus lies 0.5 mm (0 to 1.6) from its place before the treatment. Places up to 8 mm apart are followed as one.'].forEach((text) => expect(from.getByText(text)).toBeTruthy());
    const sources = part('Sources');
    expect(sources.getByRole('link', { name: 'doi:10.1000/one' }).getAttribute('href')).toBe('https://doi.org/10.1000/one');
    expect(sources.getByText(/Is it so\? Journal 2001;1\(2\):3-4\./)).toBeTruthy();
    expect(sources.getAllByText('3.5 % after 1 year, 10 to 20 % after 3 years, 5 %')).toHaveLength(2);
    expect(sources.getByText(/Counted: A new stone\. Read from a curve\. Checked against: abstract\./)).toBeTruthy();
  });

  test('says so when no input moves an explanation, no input is published and the curve is not there', async () => {
    const answer = calculated();
    const [first] = answer.result.sensitivity;
    await open({ weigh: async () => ({ ...answer, result: { ...answer.result, assumedShare: null, factors: [], functions: [], sensitivity: [{ ...first, atHigh: first.atLow }] } }) });
    ['No input moves this explanation.', 'No published input is used.', 'The curve over an input shows once only one input is missing.'].forEach((text) => expect(dialog().getByText(text)).toBeTruthy());
  });

  test('gives the reasons when the comparison does not fit', async () => {
    await open({ weigh: async () => notApplicable });
    ['The comparison does not fit this finding.', 'No treatment lies between the scans.', 'No treatment is entered for this patient. Add it in the history of the patient.', 'How far the focus lies from its place before the treatment is not known.'].forEach((text) => expect(dialog().getByText(text)).toBeTruthy());
    expect(dialog().queryByRole('button', { name: 'Calculate' })).toBeNull();
    await press('Close the comparison', dialog());
    expect(screen.queryByRole('dialog', { name: /^Explanations compared/ })).toBeNull();
  });

  test('Escape gives the focus back to the button that opened it', async () => {
    await open();
    await press('Close the comparison', dialog());
    await expectFocusBack('Compare explanations', /^Explanations compared/);
  });

  test('a server that refuses the first question', async () => {
    await open({ weigh: async () => { throw apiFailure(404, 'no focus'); } });
    expect(dialog().getByRole('alert')).toBeTruthy();
  });
});

describe('stored calculations', () => {
  test('one is stored, and an older one opens with its inputs and what changed since', async () => {
    const { client } = await open({ weigh: async ({ store }) => calculated(store && { stored: true }), stored: [storedCalculation] });
    await press('Store the calculation', dialog());
    expect(client.weighDicomHypotheses.mock.calls.at(-1)[0].store).toBe(true);
    expect(client.getStoredDicomHypotheses).toHaveBeenCalledTimes(2);
    expect(dialog().getByText('Stored')).toBeTruthy();
    await press('Open', within(dialog().getByRole('region', { name: 'Stored calculations' })));
    expect(group(PRIORS[0]).getAllByRole('spinbutton').map(({ value }) => value)).toEqual(['40', '20', '60']);
    expect(part('Result').getByText('Calculate it again. Since then: the events were changed, something.')).toBeTruthy();
  });

  test('an account that may only read can calculate but not store', async () => {
    await open({ readOnly: true });
    expect(dialog().getByText(/your account cannot store them/)).toBeTruthy();
    expect(dialog().queryByRole('button', { name: 'Store the calculation' })).toBeNull();
    expect(dialog().getByRole('button', { name: 'Calculate' })).toBeTruthy();
  });

  test('are in the results with the statement', async () => {
    const { result } = storedCalculation;
    const hypotheses = [{ key: 'h1', finding: 'F1', organ: 'left kidney', outdated: ['mask'], result }, { key: 'h2', organ: 'liver', outdated: [], result }];
    await openStation({ answers: { ...withFeatures({ dicomReview: true, dicomReport: true }), reviewDicom: async ({ mask }) => reviewOf({ key: mask, label: 'x' }, []), getDicomReport: async () => reportOf({ hypotheses }) } });
    await press('Results');
    await settle(20);
    const fold = within(screen.getByText('Explanations compared, F1, left kidney').closest('details'));
    expect(fold.getByText('Calculate it again. Since then: the outline of the organ was made again.')).toBeTruthy();
    expect(fold.getByText(/This is a calculation. It is not a diagnosis./)).toBeTruthy();
    expect(fold.getByText('70 % (50 to 80 %)')).toBeTruthy();
    expect(screen.getByText('Explanations compared, liver')).toBeTruthy();
  });
});
