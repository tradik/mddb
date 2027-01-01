// @vitest-environment jsdom
// The patient card: from the list and from the station, with the events a clinician enters.
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { apiFailure, expectFocusBack, openList, openStation, press, settle, stubStation, type, withFeatures } from '../../test/station-env';
import { EVENTS, SHOCK_WAVE, SYMPTOM, calculated, historyOf, storedCalculation } from '../../test/history-env';
import { reviewOf } from '../../test/review-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const sheet = () => within(screen.getByRole('dialog', { name: /^Patient card of/ }));
const entry = (name) => within(sheet().getByRole('article', { name }));
const form = (name = 'New event') => within(sheet().getByRole('form', { name }));
const submit = async (name) => { await act(async () => fireEvent.submit(sheet().getByRole('form', { name }))); await settle(4); };
const answersOf = (patch) => ({
  ...withFeatures({ dicomReview: true, dicomEvents: true, dicomHypotheses: true }), getDicomHistory: async () => historyOf(), getDicomEvents: async () => ({ events: EVENTS }), getStoredDicomHypotheses: async () => ({ hypotheses: [storedCalculation] }),
  addDicomEvent: async () => ({}), updateDicomEvent: async () => ({}), deleteDicomEvent: async () => ({}), reviewDicom: async () => reviewOf({}, []), ...patch,
});
const open = async ({ answers, from = openList, ...rest } = {}) => {
  const opened = await from({ answers: answersOf(answers), ...rest });
  await press('Patient card');
  await settle();
  return opened;
};

test('without the module there is no card', async () => {
  await openList();
  expect(screen.queryByRole('button', { name: 'Patient card' })).toBeNull();
});

describe('what is on the page', () => {
  test('everything in order of time, with the time between and what is not measured yet', async () => {
    await open();
    const order = within(sheet().getByRole('region', { name: 'Timeline' }));
    expect(order.getAllByRole('article').map((item) => item.getAttribute('aria-label'))).toEqual([
      '2024, Laboratory value', '2025-01-10, Study, CT, ABDOMEN', '2025-01-20, Shock wave treatment, left kidney', '2025-03, Symptom, kidney, both sides', '2025-07-09, Study',
    ]);
    const decided = within(sheet().getByRole('region', { name: 'Decisions and texts' }));
    expect(decided.getAllByRole('article').map((item) => item.getAttribute('aria-label'))).toEqual([
      '2025-07-09, Finding confirmed by a clinician', '2025-07-10, Conclusion written', '2025-07-11, Explanation for the patient approved', 'No date, Explanation for the patient approved', '2025-07-12, Explanations compared, left kidney',
    ]);
    expect(decided.getAllByText('1 day later')).toHaveLength(2);
    ['about 12 months later', '10 days later', 'about 40 days later', 'about 2.2 years later'].forEach((text) => expect(order.getByText(text)).toBeTruthy());
    const facts = (name) => [...sheet().getByRole('article', { name }).querySelectorAll('dl > div')].map((row) => [...row.children].map(({ textContent }) => textContent));
    expect(facts('2025-01-10, Study, CT, ABDOMEN')).toEqual([
      ['Left kidney', '159.2 ± 10 ml, mean 31.5 ± 1 HU'], ['Dense focus, left kidney, in the collecting system, middle third', 'seen, 3.7 ± 1.4 mm, highest 420 ± 12 HU'],
      ['Area of another density, liver', 'cannot be judged, contrast medium'], ['Spine', 'measured'], ['Aorta', 'measured'],
    ]);
    expect(facts('2025-07-09, Study')).toEqual(expect.arrayContaining([['Left kidney', 'at least 90 ml'], ['Liver', 'the series changed after the outline was made'], ['Unusual region, right kidney', 'not measured yet'], ['Spine', 'not measured yet']]));
    expect(facts(/Explanations compared/)).toEqual([['A fragment left by the treatment', '67.5 % (37 to 80.5 %)'], ['A new stone', 'between 10 and 40 %']]);
    ['Something changed since this was calculated', 'A calculation.', 'Study of 2025-07-09'].forEach((text) => expect(entry(/Explanations compared/).getByText(text)).toBeTruthy());
    expect(entry(/Shock wave/).getByText('A scan afterwards showed no stone: not known')).toBeTruthy();
    expect(entry(/Shock wave/).getByText(/^About: Dense focus, left kidney/)).toBeTruthy();
    expect(facts('2024, Laboratory value')).toEqual([['Urine pH', '6']]);
  });

  test('the findings against the dates, and a place that opens', async () => {
    await open();
    const table = sheet().getByRole('table', { name: 'Findings on every date' });
    expect([...table.rows].map((row) => [...row.cells].map(({ textContent }) => textContent))).toEqual([
      ['Finding', '2025-01-10', '2025-07-09'],
      ['Dense focus, left kidney, in the collecting system, middle third', 'seen, 3.7 ± 1.4 mm, highest 420 ± 12 HU', 'not seen, density raised, highest 80 HU'],
      ['Unusual region, right kidney', '–', 'not measured yet'], ['Area of another density, liver', 'cannot be judged, contrast medium', '–'],
    ]);
    expect(within(table).getAllByRole('button')).toHaveLength(2);
    await press(/not seen, density raised/, within(table));
    await settle();
    expect(screen.queryByRole('dialog', { name: /^Patient card of/ })).toBeNull();
    expect(screen.getByRole('button', { name: 'Results' })).toBeTruthy();
  });

  test('from the station a place moves the crosshair and a study opens', async () => {
    await open({ from: openStation });
    await press(/^seen, 3.7/, sheet());
    await settle();
    expect(screen.getAllByText('2025-01-10').length).toBeGreaterThan(0);
    await press('Patient card');
    await settle();
    await press('Open', entry('2025-07-09, Study'));
    expect(screen.queryByRole('dialog', { name: /^Patient card of/ })).toBeNull();
  });

  test('an empty history, one that is cut, printing and closing', async () => {
    const print = vi.spyOn(window, 'print').mockImplementation(() => {});
    await open({ answers: { getDicomHistory: async () => ({ studiesTotal: 40, truncated: true, entries: [], organs: [], findings: [] }), getDicomEvents: async () => ({ events: [] }) } });
    expect(sheet().getAllByText('Nothing is stored or entered here yet.')).toHaveLength(2);
    expect(sheet().getByText(/No finding is known yet/)).toBeTruthy();
    expect(sheet().getByText('The patient has 40 studies. The oldest are left out.')).toBeTruthy();
    expect(sheet().queryByRole('button', { name: 'Look for findings on all dates' })).toBeNull();
    await press('Add an event', sheet());
    expect(form().queryByLabelText('Finding')).toBeNull();
    await press('Print or save as PDF', sheet());
    expect(print).toHaveBeenCalled();
    await act(async () => fireEvent(screen.getByRole('dialog', { name: /^Patient card of/ }), new Event('cancel', { cancelable: true })));
    expect(screen.queryByRole('dialog', { name: /^Patient card of/ })).toBeNull();
  });

  test('Escape gives the focus back to the button that opened it', async () => {
    await openStation({ answers: answersOf() });
    await expectFocusBack('Patient card', /^Patient card of/);
  });

  test('a history that does not load can be asked for again', async () => {
    let fails = true;
    await open({ answers: { getDicomHistory: async () => { if (fails) throw apiFailure(500, 'broken'); return historyOf(); } } });
    expect(sheet().queryByRole('region', { name: 'Timeline' })).toBeNull();
    fails = false;
    await press(/again/i, sheet());
    await settle();
    expect(sheet().getByRole('region', { name: 'Timeline' })).toBeTruthy();
  });

  test('a stored calculation opens over the history and closes alone', async () => {
    const { client } = await open({ answers: { weighDicomHypotheses: async () => calculated() } });
    await press('Open', entry(/Explanations compared/));
    await settle();
    const dialog = screen.getByRole('dialog', { name: /^Explanations compared/ });
    expect(within(dialog).getByText('Stored')).toBeTruthy();
    await act(async () => fireEvent.submit(within(dialog).getByRole('form', { name: 'Inputs' })));
    await settle();
    expect(client.weighDicomHypotheses.mock.calls[0][0]).toMatchObject({ focus: { mask: storedCalculation.focus.mask, denseMinHu: 130, denseMinVoxels: 2 }, settings: { factors: { priorCleared: { value: 0.6 } } } });
    await act(async () => fireEvent(dialog, new Event('cancel', { cancelable: true, bubbles: true })));
    await settle();
    expect(screen.queryByRole('dialog', { name: /^Explanations compared/ })).toBeNull();
    expect(sheet().getByRole('heading', { name: 'Timeline' })).toBeTruthy();
  });
});

describe('looking for findings', () => {
  test('goes through the newest outline of every organ and loads the history again', async () => {
    const answers = answersOf({ getDicomHistory: vi.fn(async () => historyOf()) });
    let release;
    const { client } = await open({ answers: { ...answers, reviewDicom: () => new Promise((resolve) => { release = resolve; }) } });
    await press('Look for findings on all dates', sheet());
    expect(sheet().getByText('Looking for findings in: left kidney. This can take a minute.')).toBeTruthy();
    await act(async () => release({}));
    await settle();
    expect(client.reviewDicom.mock.calls.map(([request]) => request)).toEqual([{ collection: 'scans', key: 'dicom/s2/a', mask: 'dicom/s2/a/masks/Left kidney' }]);
    expect(client.getDicomHistory).toHaveBeenCalledTimes(2);
    expect(sheet().queryByText(/Looking for findings in/)).toBeNull();
  });

  test('a refusal is shown', async () => {
    await open({ answers: { reviewDicom: async () => { throw apiFailure(400, 'no such outline'); } } });
    await press('Look for findings on all dates', sheet());
    await settle();
    expect(sheet().getByRole('alert')).toBeTruthy();
  });

  test('closing stops it', async () => {
    const { client } = await open({ answers: { reviewDicom: (_request, { signal }) => new Promise((_resolve, reject) => { signal.addEventListener('abort', () => reject(signal.reason)); }) } });
    await press('Look for findings on all dates', sheet());
    await press('Close the patient card', sheet());
    await settle();
    expect(client.getDicomHistory).toHaveBeenCalledTimes(1);
  });
});

describe('events', () => {
  test('a new one is stored with what is filled in and belongs to its kind', async () => {
    const { client } = await open();
    await press('Add an event', sheet());
    expect(form().getByText(/It may hold personal data/)).toBeTruthy();
    expect(form().queryByLabelText('Test')).toBeNull();
    await type('Date', '2025-02', form());
    await type('What happened', 'laboratory', form());
    await type('Test', 'uricAcid', form());
    expect(form().getByLabelText('Unit').disabled).toBe(true);
    await type('Value', '6.1', form());
    await type('Unit', 'mg/dL', form());
    await type('Finding', 'm2', form());
    await type('Note', '  Fasting ', form());
    await submit('New event');
    expect(client.addDicomEvent).toHaveBeenCalledWith({ collection: 'scans', subjectId: 'subject-1', fields: { date: '2025-02', kind: 'laboratory', test: 'uricAcid', value: 6.1, unit: 'mg/dL', finding: 'm2', note: 'Fasting' } });
    expect(sheet().queryByRole('form')).toBeNull();
    expect(client.getDicomEvents).toHaveBeenCalledTimes(2);
  });

  test('an organ of a pair says the side, and a treatment asks for the scan after it', async () => {
    const { client } = await open();
    await press('Add an event', sheet());
    await type('Date', '2025-02-03', form());
    await type('What happened', 'shockWave', form());
    await type('Organ', 'rightKidney', form());
    await type('Did a scan afterwards show no stone?', 'yes', form());
    expect([form().getByLabelText('Side').value, form().getByLabelText('Side').disabled]).toEqual(['right', true]);
    await submit('New event');
    expect(client.addDicomEvent.mock.calls[0][0].fields).toEqual({ date: '2025-02-03', kind: 'shockWave', organ: 'rightKidney', side: 'right', clearedConfirmedByImaging: 'yes' });
    await press('Add an event', sheet());
    await press('Cancel', form());
    expect(sheet().queryByRole('form')).toBeNull();
  });

  test('one that somebody else changed is not lost, and is saved over the current version', async () => {
    let revision = SYMPTOM.revision;
    const updateDicomEvent = async (request) => {
      if (request.revision !== 'r6') {
        revision = 'r6';
        throw Object.assign(apiFailure(409, 'changed'), { body: { reason: 'changed' } });
      }
      return {};
    };
    const { client } = await open({ answers: { updateDicomEvent, getDicomEvents: async () => ({ events: [SHOCK_WAVE, { ...SYMPTOM, revision }] }) } });
    await press('Change', entry(/Symptom/));
    const change = () => form('Change the event');
    expect(change().getByLabelText('Finding').selectedOptions[0].textContent).toBe('The finding chosen before');
    await type('Note', 'Pain', change());
    await submit('Change the event');
    expect(change().getByText(/If you save again, your entries replace it/)).toBeTruthy();
    expect(change().getByLabelText('Note').value).toBe('Pain');
    await submit('Change the event');
    expect(client.updateDicomEvent.mock.calls.map(([request]) => request.revision)).toEqual(['r5', 'r6']);
    expect(client.updateDicomEvent.mock.calls[1][0]).toMatchObject({ collection: 'scans', key: SYMPTOM.key, fields: { date: '2025-03', kind: 'symptom', organ: 'kidney', side: 'both', note: 'Pain' } });
    expect(sheet().queryByRole('form')).toBeNull();
  });

  test('earlier versions are there, and deleting asks first', async () => {
    const { client } = await open();
    expect(entry(/Symptom/).getByText('Earlier versions (2)')).toBeTruthy();
    expect(entry(/Symptom/).getByText(/Laboratory value\. Uric acid: 6\.1 mg\/dL/)).toBeTruthy();
    expect(entry(/Symptom/).getByText(/^Entered by ann.*Changed by bob/)).toBeTruthy();
    const item = entry(/Shock wave/);
    await press('Delete', item);
    await press('Keep it', item);
    await press('Delete', item);
    await press('Delete it with its versions?', item);
    expect(client.deleteDicomEvent).toHaveBeenCalledWith({ collection: 'scans', key: SHOCK_WAVE.key });
  });

  test('an account that may only read enters nothing', async () => {
    await open({ readOnly: true });
    expect(sheet().getByText('Your account can read this card but not add to it.')).toBeTruthy();
    ['Add an event', 'Change', 'Delete'].forEach((name) => expect(sheet().queryByRole('button', { name })).toBeNull());
    expect(entry(/Shock wave/).getByText('Session 1')).toBeTruthy();
  });
});
