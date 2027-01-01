// @vitest-environment jsdom
// Notes and results of other examinations: on the patient card, beside the findings and in the export.
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { apiFailure, mask, openList, openStation, patient, press, settle, stubStation, type, withFeatures } from '../../test/station-env';
import { ALL_EVENTS, NOTE, anonymousHistory, cardHistory, cardOf } from '../../test/card-env';
import { FACTS, KINDS } from '../../test/facts-env';
import OtherResults from './OtherResults';
import ValueChart from './ValueChart';
import { denseFocus, reviewOf } from '../../test/review-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

const TODAY = '2025-08-01';
beforeEach(() => {
  stubStation();
  vi.useFakeTimers({ toFake: ['Date'], now: new Date(`${TODAY}T10:00:00`) });
  window.HTMLElement.prototype.scrollIntoView = vi.fn();
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const answersOf = (patch) => ({
  ...withFeatures({ dicomEvents: true, dicomCard: true }), getDicomHistory: async ({ deidentify }) => (deidentify ? anonymousHistory() : cardHistory()), getDicomEvents: async () => ({ events: ALL_EVENTS }), getDicomCard: async () => cardOf(),
  addDicomEvent: async () => ({}), updateDicomEvent: async () => ({}), deleteDicomEvent: async () => ({}), ...patch,
});
const card = () => within(screen.getByRole('dialog', { name: /^Patient card of/ }));
const part = (name) => within(card().getByRole('region', { name }));
const texts = (items) => items.map(({ textContent }) => textContent);
const submit = async (form) => { await act(async () => fireEvent.submit(form)); await settle(4); };
const open = async ({ answers, from = openList, ...rest } = {}) => {
  const opened = await from({ answers: answersOf(answers), ...rest });
  await press('Patient card');
  await settle(4);
  return opened;
};

describe('the card', () => {
  test('its parts can be reached, and the timeline shows one kind at a time', async () => {
    await open();
    expect(texts(within(card().getByRole('navigation', { name: 'Parts of the card' })).getAllByRole('button'))).toEqual(['Timeline', 'Imaging over time', 'Other results', 'Decisions and texts']);
    await press('Other results', card());
    expect(window.HTMLElement.prototype.scrollIntoView).toHaveBeenCalled();
    await press('Notes', part('Timeline'));
    const notes = part('Timeline').getAllByRole('article');
    expect(notes.map((item) => item.getAttribute('aria-label'))).toEqual(['2025-07-10, Note', '2025-01-22, Note']);
    expect(within(notes[0]).getByText('Study of 2025-07-09')).toBeTruthy();
    expect(within(notes[1]).getByText('Belongs to: Shock wave treatment, left kidney, 2025-01-20')).toBeTruthy();
    expect(within(notes[1]).getByText('Typed after the treatment.')).toBeTruthy();
    await press('Procedures', part('Timeline'));
    expect(part('Timeline').getAllByRole('article')).toHaveLength(1);
    await press('Everything', part('Timeline'));
    expect(part('Timeline').getAllByRole('article').length).toBeGreaterThan(8);
  });

  test('the scans against the dates, and a study that opens', async () => {
    const { client } = await open();
    const rows = (name) => [...card().getByRole('table', { name }).rows].map((row) => texts([...row.cells]));
    expect(rows('Organs on every date')).toEqual([['Organ', '2025-01-10', '2025-07-09'], ['Left kidney', '159.2 ± 10 ml, mean 31.5 ± 1 HU', 'at least 90 ml'], ['Liver', '–', 'the series changed after the outline was made']]);
    expect(rows('Aorta on every date').slice(1)).toEqual([['Largest diameter', '31 ± 1 mm', '33 ± 1 mm'], ['Length', '300 ± 4 mm', '–']].map(([, ...cells]) => [expect.any(String), ...cells]));
    await press('Open 2025-07-09', part('Imaging over time'));
    await settle(4);
    expect(screen.queryByRole('dialog', { name: /^Patient card/ })).toBeNull();
    expect(client.getDicomImage).toHaveBeenCalled();
  });

  test('results by type, with the range and the mark of the laboratory and a chart of what was measured twice', async () => {
    await open();
    const blood = within(part('Other results').getByRole('region', { name: 'Blood' }));
    expect([...blood.getByRole('table').rows].map((row) => texts([...row.cells]))).toEqual([
      ['Value', '2025-01-15', '2025-07-08'], ['Potassium', '3.1 mmol/Lstated range 3.5 to 5.1marked low by the laboratory', '4.2 mmol/Lstated range 3.5 to 5.1'], ['CRP', '<0.5 mg/Lstated range <5', '–'], ['zinc', '–', '12'],
    ]);
    const charts = blood.getAllByRole('img');
    expect(charts.map((chart) => chart.getAttribute('aria-label'))).toEqual(['Potassium (mmol/L) by date']);
    expect(charts[0].querySelectorAll('circle')).toHaveLength(2);
    // The second range has no upper limit, so it is shaded to the edge.
    const [first, second] = [...charts[0].querySelectorAll('[data-range]')].map((band) => Number(band.getAttribute('y')));
    expect(second).toBeLessThan(first);
    expect(part('Other results').getByText('No widening.', { exact: false })).toBeTruthy();
  });

  test('a fact changes the values calculated from it', async () => {
    const { client } = await open({ answers: { ...withFeatures({ dicomEvents: true, dicomCard: true, dicomFacts: true }), getDicomFacts: async () => ({ facts: FACTS, kinds: KINDS }), getNeededDicomFacts: async () => ({ needed: [] }), setDicomFacts: async () => ({}), deleteDicomFact: async () => ({}) } });
    const about = part('Patient');
    const calculated = within(about.getByRole('table', { name: 'Calculated for the studies' })).getAllByText('25.4 kg/m²');
    expect(calculated).toHaveLength(1);
    expect(calculated[0].closest('tr').textContent).toContain('2025-07-09');
    await type('Was the gallbladder removed?', 'no', about);
    await submit(about.getByRole('form', { name: 'About the patient' }));
    expect(client.setDicomFacts).toHaveBeenCalled();
    expect(client.getDicomCard).toHaveBeenCalledTimes(2);
  });

  test('a chart of equal values has a scale around them, and one limit is shaded to the edge', () => {
    const points = (value) => ['2024', '2025'].map((date) => ({ date, value }));
    const { container, rerender } = render(<ValueChart title="A" points={points(5)} />);
    const scale = () => texts([...container.querySelectorAll('text')]).slice(0, 2);
    expect(scale()).toEqual(['4.4', '5.6']);
    expect(container.querySelector('[data-range]')).toBeNull();
    rerender(<ValueChart title="A" points={points(0)} />);
    expect(scale()).toEqual(['-1', '1']);
    rerender(<ValueChart title="A" points={[{ date: '2025', value: 5, high: 6 }, { date: '2025', value: 7 }]} />);
    expect(container.querySelectorAll('[data-range]')).toHaveLength(1);
  });

  test('without any result it says so, and a server without the card has no notes and results', async () => {
    await open({ answers: { getDicomCard: async () => ({ results: [] }) } });
    expect(card().getByText('No result of another examination is entered.')).toBeTruthy();
    cleanup();
    await open({ answers: withFeatures({ dicomEvents: true }) });
    ['Add a note', 'Add a result', 'Notes', 'Copy for a language model'].forEach((name) => expect(card().queryByRole('button', { name })).toBeNull());
    expect(card().queryByRole('region', { name: 'Other results' })).toBeNull();
    expect(card().getByRole('button', { name: 'Add an event' })).toBeTruthy();
  });

  test('an account that may only read adds nothing', async () => {
    await open({ readOnly: true });
    expect(card().queryAllByRole('button', { name: /^Add/ })).toEqual([]);
    expect(card().getByRole('button', { name: 'Copy for a language model' })).toBeTruthy();
  });
});

test('a value that was entered twice on one date is shown twice', () => {
  const warn = vi.spyOn(console, 'error').mockImplementation(() => {});
  const item = { name: 'crp', value: 4, unit: 'mg/L' };
  const event = { key: 'e', kind: 'result', examination: 'blood', items: [item, item, { ...item, flag: 'high' }] };
  render(<OtherResults results={[{ examination: 'blood', entries: [{ ref: 'r', date: '2025-01-15', event }], series: [] }]} />);
  expect(within(screen.getByRole('table')).getAllByText('4 mg/L')).toHaveLength(3);
  expect(warn).not.toHaveBeenCalled();
});

describe('adding to it', () => {
  test('a note belongs to the study or the treatment it is added to', async () => {
    const { client } = await open();
    await press('Add a note to: 2025-01-20, Shock wave treatment, left kidney', card());
    const form = within(card().getByRole('form', { name: 'New note' }));
    expect(form.getByLabelText('Date').value).toBe(TODAY);
    expect(form.getByLabelText('Event or result').selectedOptions[0].textContent).toBe('2025-01-20, Shock wave treatment, left kidney');
    expect(form.queryByLabelText('What happened')).toBeNull();
    await type('Note', 'No pain.', form);
    await submit(card().getByRole('form'));
    expect(client.addDicomEvent.mock.calls[0][0].fields).toEqual({ date: TODAY, kind: 'note', event: 'dicom/events/1', note: 'No pain.' });
    await press('Add a note to: 2025-07-09, Study', card());
    expect(within(card().getByRole('form')).getByLabelText('Study').value).toBe('dicom/s2');
    await press('Cancel', card());
    await press('Add a note', card());
    await type('Study', 'dicom/s1', card());
    await type('Note', 'Alone.', card());
    await submit(card().getByRole('form'));
    expect(client.addDicomEvent.mock.calls[1][0].fields).toMatchObject({ study: 'dicom/s1', note: 'Alone.' });
  });

  test('a result is read from pasted lines, checked and stored', async () => {
    const { client } = await open();
    await press('Add a result', card());
    const form = within(card().getByRole('form', { name: 'New result' }));
    await type('Date', '2025-07-20', form);
    await type('Examination', 'blood', form);
    const pasted = form.getByLabelText('Paste values, one per line');
    await type('Paste values, one per line', 'Potassium 3,1 mmol/L [3,5-5,1] L\nnothing here', form);
    expect(pasted.validationMessage).toBe('Read these lines, or empty this field.');
    await press('Read the lines', form);
    expect(form.getByRole('alert').textContent).toBe('No value was found in what is left above. Enter it below.');
    expect(pasted.value).toBe('nothing here');
    await type('Paste values, one per line', '', form);
    expect(pasted.validationMessage).toBe('');
    expect(['Name', 'Value', 'Unit', 'Stated range', 'Mark'].map((name) => form.getByLabelText(`${name}, row 1`).value)).toEqual(['Potassium', '3,1', 'mmol/L', '3,5-5,1', 'low']);
    await press('Add a row', form);
    await type('Name, row 2', 'Colour', form);
    await type('Value, row 2', 'clear', form);
    await type('Mark, row 2', 'normal', form);
    await press('Add a row', form);
    await press('Add a row', form);
    await press('Remove row 4', form);
    await type('Conclusion of the report', ' As worded. ', form);
    await submit(card().getByRole('form'));
    expect(client.addDicomEvent.mock.calls[0][0].fields).toEqual({
      date: '2025-07-20', kind: 'result', examination: 'blood', conclusion: 'As worded.', items: [{ name: 'potassium', value: 3.1, unit: 'mmol/L', low: 3.5, high: 5.1, flag: 'low' }, { name: 'Colour', text: 'clear', flag: 'normal' }],
    });
  });

  test('removing a row keeps the others, and the focus goes to the row that takes its place', async () => {
    await open();
    await press('Add a result', card());
    const form = within(card().getByRole('form', { name: 'New result' }));
    for (const [at, name] of ['First', 'Second', 'Third'].entries()) {
      await press('Add a row', form);
      await type(`Name, row ${at + 1}`, name, form);
    }
    const names = () => form.getAllByLabelText(/^Name, row/).map(({ value }) => value);
    const third = form.getByLabelText('Name, row 3');
    await press('Remove row 2', form);
    expect(names()).toEqual(['First', 'Third']);
    expect(form.getByLabelText('Name, row 2')).toBe(third);
    expect(document.activeElement).toBe(form.getByRole('button', { name: 'Remove row 2' }));
    await press('Remove row 2', form);
    await press('Add a row', form);
    expect(names()).toEqual(['First', '']);
  });

  test('one that is stored is changed with its values as they are', async () => {
    const { client } = await open();
    await press('Change', within(card().getByRole('article', { name: '2025-01-15, Result, blood' })));
    const form = within(card().getByRole('form', { name: 'Change the result' }));
    expect(form.getByLabelText('Stated range, row 2').value).toBe('<5');
    await submit(card().getByRole('form'));
    expect(client.updateDicomEvent.mock.calls[0][0].fields.items).toEqual([{ name: 'potassium', value: 3.1, unit: 'mmol/L', low: 3.5, high: 5.1, flag: 'low' }, { name: 'crp', text: '<0.5', unit: 'mg/L', high: 5, rangeText: '<5' }]);
  });
});

describe('the export for a language model', () => {
  const copied = async () => {
    const writeText = vi.fn(async () => {});
    vi.stubGlobal('navigator', { ...window.navigator, clipboard: { writeText } });
    await press('Copy for a language model', card());
    return writeText.mock.calls[0][0];
  };

  test('leaves out who it is, dates and what was typed, and keeps the numbers', async () => {
    const { client } = await open();
    const text = await copied();
    ['Day 1225: Study', 'Potassium: 3.1 mmol/L, stated range 3.5 to 5.1, marked low by the laboratory', 'Height: 1.8 m, day 547', 'Body mass index: 25.4 kg/m², study of day 1225', 'Gallbladder removed: Yes, 2010', 'For a clinician to assess.'].forEach((part_) => expect(text).toContain(part_));
    expect(text).toMatch(/33 ± 1 mm \(day 1225\)/);
    expect(text).not.toMatch(/2025-|subject-1|Typed after|Mostly one/);
    const createObjectURL = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:x');
    vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {});
    await press('Download as JSON', card());
    await settle();
    expect(client.getDicomCard).toHaveBeenLastCalledWith({ collection: 'scans', subjectId: 'subject-1', deidentify: true }, expect.anything());
    expect(createObjectURL.mock.calls[0][0].type).toBe('application/json');
  });

  test('with who it is only when asked for', async () => {
    await open();
    await act(async () => fireEvent.click(card().getByLabelText('Include patient ID, dates, notes and texts of reports')));
    await settle(4);
    expect(card().getByText('The text now tells who the patient is.')).toBeTruthy();
    const text = await copied();
    ['Patient ID: subject-1', '2025-07-10: Note', 'Typed after the scan.', 'Mostly one component.'].forEach((part_) => expect(text).toContain(part_));
  });
});

describe('in the station', () => {
  const FOCUS = mask(2, 'Left kidney focus 1', { key: 'dicom/s2/a/masks/focus-left-kidney-40-25-50', focus: { parentMask: 'dicom/s2/a/masks/Left kidney', centreMm: [12, -18, -38], maxDiameterMm: 5.2, maxHu: 900 }, sizeMm: [5, 5, 5] });
  const withFocus = () => {
    const timeline = patient();
    timeline.studies[1].series[0].masks.push(FOCUS);
    return timeline;
  };
  const answers = { ...withFeatures({ dicomEvents: true, dicomCard: true, dicomReview: true }), reviewDicom: async ({ mask: key }) => reviewOf({ key, label: key.split('/').at(-1) }, [], key.endsWith('Left kidney') ? { denseFoci: [denseFocus()] } : {}) };

  test('a result stands beside the finding it belongs to, in the list and on the page of results', async () => {
    const { client } = await openStation({ timeline: withFocus(), answers: answersOf(answers) });
    const section = within(screen.getByRole('region', { name: 'Notes and results' }));
    expect(section.getByText('Typed after the scan.')).toBeTruthy();
    expect(section.queryByText('Mostly one component.')).toBeNull();
    await press('Results');
    await settle(20);
    const results = within(screen.getByRole('dialog', { name: 'Results' }));
    const finding = results.getAllByText('Mostly one component.');
    expect(finding).toHaveLength(1);
    expect(finding[0].closest('li').textContent).toContain('Calcium oxalate: 80 %');
    const others = within(results.getByRole('region', { name: 'Notes and other results' }));
    expect(texts(others.getAllByRole('listitem')).map((text) => text.slice(0, 10))).toEqual(['2025-07-10', '2025-07-08', '2025-07-11']);
    await press('Add a result', others);
    const form = within(screen.getByRole('dialog', { name: 'Add a result of another examination' }));
    expect(form.getByLabelText('Study').value).toBe('dicom/s2');
    await type('Date', '2025-07-20', form);
    await type('Examination', 'mri', form);
    await type('Conclusion of the report', 'As worded.', form);
    await submit(form.getByRole('form'));
    expect(client.addDicomEvent.mock.calls[0][0].fields).toEqual({ date: '2025-07-20', kind: 'result', study: 'dicom/s2', examination: 'mri', conclusion: 'As worded.' });
    expect(screen.queryByRole('dialog', { name: 'Add a result of another examination' })).toBeNull();
  });

  test('a finding with an outline takes a note', async () => {
    const { client } = await openStation({ timeline: withFocus(), answers: answersOf(answers) });
    await press('Analyse this date');
    await settle(20);
    const item = screen.getByText('Mostly one component.').closest('li').parentElement.closest('li');
    await act(async () => fireEvent.click(within(item).getAllByRole('button')[0]));
    await settle(4);
    await press('Add a note', within(item));
    const form = within(screen.getByRole('dialog', { name: 'Add a note' }));
    expect(form.getByLabelText('Finding').selectedOptions[0].textContent).toMatch(/Left kidney/);
    await type('Note', 'About it.', form);
    await submit(form.getByRole('form'));
    expect(client.addDicomEvent.mock.calls[0][0].fields).toEqual({ date: TODAY, kind: 'note', finding: FOCUS.key, note: 'About it.' });
  });

  test('entries that do not load can be asked for again, and the card brings what was added on it', async () => {
    let fails = true;
    const { client } = await openStation({ answers: answersOf({ getDicomEvents: async () => { if (fails) throw apiFailure(500, 'broken'); return { events: [NOTE] }; } }) });
    const section = within(screen.getByRole('region', { name: 'Notes and results' }));
    fails = false;
    await press(/again/i, section);
    await settle();
    expect(section.getByText('Typed after the scan.')).toBeTruthy();
    const before = client.getDicomEvents.mock.calls.length;
    await press('Patient card');
    await settle(4);
    await press('Close the patient card');
    await settle();
    expect(client.getDicomEvents.mock.calls.length).toBe(before + 2);
  });

  test('an account that may only read sees them without buttons', async () => {
    await openStation({ readOnly: true, answers: answersOf() });
    const section = within(screen.getByRole('region', { name: 'Notes and results' }));
    expect(section.getByText('Typed after the scan.')).toBeTruthy();
    expect(section.queryByRole('button')).toBeNull();
  });
});
