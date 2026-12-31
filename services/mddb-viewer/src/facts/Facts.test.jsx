// @vitest-environment jsdom
// The facts about a patient: entering them, being asked for them before the results, and what the results make of them.
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { apiFailure, openList, openStation, press, settle, stubStation, type } from '../../test/station-env';
import { FACTS, KINDS, NEEDED, reportedPatient } from '../../test/facts-env';
import { reportOf } from '../../test/report-env';
import { bodyOverTime } from '../../test/system-history-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const answersOf = (patch) => ({
  listFeatures: async () => ({ features: [{ name: 'dicom', enabled: true }], dicomFacts: true, dicomReport: true, dicomAorta: true, dicomBody: true }),
  getDicomFacts: async () => ({ facts: FACTS, kinds: KINDS }), getNeededDicomFacts: async () => ({ needed: [] }), setDicomFacts: async () => ({}), deleteDicomFact: async () => ({}),
  getDicomReport: async () => reportOf({ patient: reportedPatient, limits: ['Common.', 'Not calculated, because the report needs patientWeightKg: bodyMassIndex, bodySurfaceAreaM2.'], body: { measures: [], overTime: bodyOverTime } }),
  getDicomReportText: async () => 'REPORT', ...patch,
});
const dialog = (name = 'Patient card of subject-1') => within(screen.getByRole('dialog', { name }));
const PROMPT = 'These details would add to the report';
const submit = async (form) => { await act(async () => fireEvent.submit(form)); await settle(4); };
const openPatient = async ({ answers, from = openList, ...rest } = {}) => {
  const opened = await from({ answers: answersOf(answers), ...rest });
  await press('Patient card');
  await settle();
  return opened;
};
const openResults = async (answers, options) => {
  const opened = await openStation({ answers: answersOf(answers), ...options });
  await press('Results');
  await settle(20);
  return opened;
};

describe('the facts', () => {
  test('stand with their source, and only what changed is saved', async () => {
    const { client } = await openPatient();
    const about = within(dialog().getByRole('form', { name: 'About the patient' }));
    expect(about.getByLabelText('Year of birth').value).toBe('1970');
    expect(about.getByText('The study states: 1971.')).toBeTruthy();
    expect(about.getByText('The study states: Female. It is used as long as nothing is entered.')).toBeTruthy();
    expect(about.getByLabelText('Was the gallbladder removed?').value).toBe('yes');
    expect(about.getByRole('button', { name: 'Save' }).disabled).toBe(true);
    await type('Does the patient smoke?', 'former', about);
    await type('Year, if known', '2001', within(about.getByRole('group', { name: 'Smoking' })));
    await type('Year of birth', '', about);
    await submit(dialog().getByRole('form', { name: 'About the patient' }));
    expect(client.deleteDicomFact).toHaveBeenCalledWith({ collection: 'scans', key: 'dicom/facts/s/patientBirthYear/' });
    expect(client.setDicomFacts).toHaveBeenCalledWith({ collection: 'scans', subjectId: 'subject-1', facts: [{ fact: 'smoking', answer: 'former', year: 2001 }] });
  });

  test('a cleared field alone deletes its fact', async () => {
    const { client } = await openPatient();
    await type('Was the gallbladder removed?', '', dialog());
    await submit(dialog().getByRole('form', { name: 'About the patient' }));
    expect(client.deleteDicomFact).toHaveBeenCalledTimes(1);
    expect(client.setDicomFacts).not.toHaveBeenCalled();
    await press('Close the patient card');
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  test('the weight has its days, a chart, and entries to add and delete', async () => {
    const { client } = await openPatient({ from: openStation });
    const weight = within(dialog().getByRole('region', { name: 'Weight' }));
    expect(weight.getAllByRole('listitem').map(({ textContent }) => textContent)).toEqual(['2025-07-0182.5 kgentered by a clinician Delete', '2025-07-0180 kgstated in the study', '2025-01-1090 kgstated in the study']);
    // The one that was entered goes before that of the files on the same day.
    expect(dialog().getByRole('img', { name: 'Weight by date, kg' }).querySelectorAll('circle')).toHaveLength(2);
    await type('Weight, kg', '84', weight);
    await type('Taken on', '2025-08-01', weight);
    await submit(weight.getByLabelText('Weight, kg').closest('form'));
    expect(client.setDicomFacts.mock.calls[0][0].facts).toEqual([{ fact: 'patientWeightKg', value: 84, date: '2025-08-01' }]);
    expect(weight.getByLabelText('Weight, kg').value).toBe('');
    await press('Delete the entry of 2025-07-01', weight);
    expect(client.deleteDicomFact).toHaveBeenCalledWith({ collection: 'scans', key: 'dicom/facts/s/patientWeightKg/2025-07-01' });
    expect(within(dialog().getByRole('region', { name: 'Height' })).getByText('Not entered.')).toBeTruthy();
    await press('Close the patient card');
    expect(screen.queryByRole('dialog', { name: 'Patient card of subject-1' })).toBeNull();
  });

  test('what is typed while a save runs stays', async () => {
    let release;
    await openPatient({ answers: { setDicomFacts: () => new Promise((resolve) => { release = resolve; }) } });
    const weight = within(dialog().getByRole('region', { name: 'Weight' }));
    await type('Weight, kg', '84', weight);
    await type('Taken on', '2025-08-01', weight);
    await submit(weight.getByLabelText('Weight, kg').closest('form'));
    await type('Weight, kg', '85', weight);
    await act(async () => release({}));
    await settle(4);
    expect(weight.getByLabelText('Weight, kg').value).toBe('85');
    const about = within(dialog().getByRole('form', { name: 'About the patient' }));
    await type('Year of birth', '1972', about);
    await submit(dialog().getByRole('form', { name: 'About the patient' }));
    await type('Does the patient smoke?', 'former', about);
    await act(async () => release({}));
    await settle(4);
    expect(about.getByLabelText('Does the patient smoke?').value).toBe('former');
    expect(about.getByLabelText('Year of birth').value).toBe('1970');
  });

  test('an account that may only read sees them as text', async () => {
    await openPatient({ readOnly: true });
    expect(dialog().getByText('Your account can read these facts but not enter them.')).toBeTruthy();
    expect(dialog().getByText('1970, entered by a clinician')).toBeTruthy();
    expect(dialog().getByText('Yes, 2010, entered by a clinician')).toBeTruthy();
    expect(dialog().queryAllByRole('spinbutton')).toEqual([]);
    expect(dialog().queryByText('Enter or change facts')).toBeNull();
  });

  test('nothing is entered, and a failure can be tried again', async () => {
    let fails = true;
    await openPatient({ readOnly: true, answers: { getDicomFacts: async () => { if (fails) throw apiFailure(500, 'broken'); return { facts: [], kinds: KINDS }; } } });
    expect(dialog().getByRole('alert')).toBeTruthy();
    fails = false;
    await press(/again/i, dialog());
    await settle();
    expect(dialog().getByText('Nothing is entered.')).toBeTruthy();
  });

  test('explain why an organ is not there', async () => {
    const single = { fact: 'singleKidney', answer: 'yes', source: 'clinician', key: 'k' };
    const spleen = { fact: 'spleenRemoved', answer: 'yes', source: 'clinician', key: 's' };
    await openStation({ date: '2025-01-10', answers: answersOf({ getDicomFacts: async () => ({ facts: [...FACTS, spleen, single], kinds: KINDS }) }) });
    const organs = within(screen.getByRole('region', { name: 'Organs' }));
    expect(organs.getAllByText('removed, as entered by a clinician')).toHaveLength(2);
  });
});

describe('before the results', () => {
  test('what is missing can be entered at once', async () => {
    const { client } = await openResults({ getNeededDicomFacts: async () => ({ needed: NEEDED }) });
    expect(screen.queryByRole('dialog', { name: 'Results' })).toBeNull();
    const prompt = dialog(PROMPT);
    expect(prompt.getByText('Adds: body mass index, organ volume per body surface area.')).toBeTruthy();
    expect(prompt.getByText('Missing for the studies of 2025-01-10, an unknown date. One taken up to 180 days before or after a study counts for it.')).toBeTruthy();
    expect(prompt.getByText('Operations and conditions (1)')).toBeTruthy();
    expect(prompt.getByRole('button', { name: 'Save and continue' }).disabled).toBe(true);
    await type('Year of birth', '1970', prompt);
    await type('Was the gallbladder removed?', 'no', prompt);
    await submit(prompt.getByLabelText('Year of birth').closest('form'));
    expect(client.setDicomFacts.mock.calls[0][0].facts).toEqual([{ fact: 'patientBirthYear', value: 1970 }, { fact: 'gallbladderRemoved', answer: 'no' }]);
    await settle(20);
    expect(screen.getByRole('dialog', { name: 'Results' })).toBeTruthy();
  });

  test('or left out, and nobody is asked twice; the page still says what is missing', async () => {
    await openResults({ getNeededDicomFacts: async () => ({ needed: NEEDED.slice(0, 1) }) }, { readOnly: true });
    expect(dialog(PROMPT).getByText(/An account with write access to this collection can do it/)).toBeTruthy();
    expect(dialog(PROMPT).queryByRole('button', { name: 'Save and continue' })).toBeNull();
    await press('Continue without', dialog(PROMPT));
    await settle(20);
    expect(dialog('Results').getByText('Weight is not entered. Needed for: body mass index, body surface area.')).toBeTruthy();
    await press('Facts about the patient', dialog('Results'));
    expect(dialog()).toBeTruthy();
    await press('Close the patient card');
    await press('Close the results');
    await press('Results');
    expect(screen.getByRole('dialog', { name: 'Results' })).toBeTruthy();
  });

  test('a study that is compared with published values says how many wait for it', async () => {
    const [born, ...others] = NEEDED;
    await openResults({ getNeededDicomFacts: async () => ({ needed: [{ ...born, references: ['a'] }, { ...others[0], references: ['a', 'b'] }] }) });
    expect(dialog(PROMPT).getByText('Needed to compare with 1 published reference value.')).toBeTruthy();
    expect(dialog(PROMPT).getByText('Needed to compare with 2 published reference values.')).toBeTruthy();
  });

  test('closing the question goes back to the station', async () => {
    await openResults({ getNeededDicomFacts: async () => ({ needed: NEEDED }) });
    await act(async () => fireEvent(screen.getByRole('dialog', { name: PROMPT }), new Event('cancel', { cancelable: true })));
    expect(screen.queryByRole('dialog')).toBeNull();
  });
});

test('the results have the facts, what is calculated from them and what is missing', async () => {
  await openResults();
  const results = dialog('Results');
  ['1970, entered by a clinician', 'Female, stated in the study', '1.8 m, entered by a clinician, 9 days before the study; the study states 1.79 m', '82.5 kg, entered by a clinician, 3 days after the study', 'gallbladder removed (2010); former smoker'].forEach((text) => expect(results.getByText(text)).toBeTruthy());
  expect(results.getAllByRole('table', { name: 'Calculated from these facts and the measurements' })[0].textContent).toContain('Calculated');
  const rows = [...results.getAllByRole('table', { name: 'Calculated from these facts and the measurements' })[0].rows].slice(1).map((item) => item.textContent);
  expect(rows).toEqual([
    'Age at the study55 ± 1 yearsyear of birth 1970, stated, entered by a clinicianyear of the study - year of birth',
    'Left kidney, organ volume per body surface area78.8 ± 5 ml/m²height 1.8 m, stated, entered by a clinician, 9 days before the study; volume 159 ml, measureda / b',
    expect.stringMatching(/^Aortic diameter per height18.9 mm\/m/), expect.stringMatching(/^Muscle per height squaredat least 37 cm²\/m²/),
  ]);
  expect(results.getAllByText('Weight is not entered. Needed for: body mass index, body surface area.')[0]).toBeTruthy();
  expect(within(results.getByRole('region', { name: 'Body composition, history' })).getByRole('img', { name: 'Weight by date, kg' })).toBeTruthy();
});
