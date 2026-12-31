// Results of other examinations and what they belong to: what the screens do not reach.
import { expect, test } from 'vitest';
import { cardText } from './card-text';
import { entriesOfStudy, keysOfFinding } from './entries';
import { eventTitle, groupOf, today } from './events';
import { examinationText, flagText, itemText, statedRange } from './laboratory';
import { amountOf, measureRow } from './report';
import { organOfFocus } from './focus-masks';
import { itemOf, rangeOf, readLines, rowOf, rowOfLine } from './result-lines';
import { cardHistory } from '../../test/card-env';
import { errorOf } from '../../test/report-env';

const row = (name, value, unit = '', range = '', flag = '') => ({ name, value, unit, range, flag });

test.each([
  ['Potassium 4.2 mmol/L [3.5–5.1]', row('Potassium', '4.2', 'mmol/L', '3.5–5.1')],
  ['Potassium: 3,1 mmol/L (3,5 - 5,1) L', row('Potassium', '3,1', 'mmol/L', '3,5 - 5,1', 'low')],
  ['Vitamin D 25 OH 30 ng/mL 30-50', row('Vitamin D 25 OH', '30', 'ng/mL', '30-50')],
  ['Glucose\t99\tmg/dL\t70 - 99', row('Glucose', '99', 'mg/dL', '70–99')],
  ['CRP < 0.5 mg/L', row('CRP', '<0.5', 'mg/L')],
  ['CRP 12 mg/L < 5 H', row('CRP', '12', 'mg/L', '<5', 'high')],
  ['Volume 2 L', row('Volume', '2', 'L')],
  ['T-score -2.5', row('T-score', '-2.5')],
  ['Colour: pale (clear)', row('Colour', 'pale (clear)')],
  ['Potassium', null], ['42', null],
])('a line of a result: %s', (line, expected) => expect(rowOfLine(line)).toEqual(expected));

test('empty lines are nothing, and lines without a value are left', () => {
  expect(readLines('\n  \nHeading\nALT 30 U/L\n')).toEqual({ rows: [row('ALT', '30', 'U/L')], left: ['Heading'] });
});

test('a stated range as limits, with its words where they say more', () => {
  expect(['', '3.5–5.1', '3,5 to 5,1', '-2.5–-1', '< 5', '≤5', '>= 60', 'negative'].map(rangeOf)).toEqual([
    {}, { low: 3.5, high: 5.1 }, { low: 3.5, high: 5.1 }, { low: -2.5, high: -1 }, { high: 5, rangeText: '< 5' }, { high: 5, rangeText: '≤5' }, { low: 60, rangeText: '>= 60' }, { rangeText: 'negative' },
  ]);
  expect([{ low: 1 }, { high: 2 }, { low: 1, high: 2 }, {}].map(statedRange)).toEqual(['from 1', 'up to 2', '1 to 2', '']);
});

test('an item goes into the form and comes back the same', () => {
  const items = [{ name: 'potassium', value: 0.123456, unit: 'mmol/L', low: 0.1, high: 0.2, flag: 'normal' }, { name: 'Own name', text: 'not seen', rangeText: 'none' }];
  expect(items.map(rowOf).map(itemOf)).toEqual(items);
  expect(rowOf({ name: 'psa', value: 1, high: 4 }).range).toBe('up to 4');
});

test('a share is a percentage, and words that were left out are named', () => {
  expect(amountOf({ name: 'bowelTracedShare', value: 0.084, uncertainty: { bias: 'x', interval: { low: 0.1, high: 1 } } })).toBe('8 % (10 to 100)');
  const event = { kind: 'result', examination: 'blood', items: [{ name: 'crp', unit: 'mg/L' }] };
  expect(cardText(cardHistory({ patient: undefined, entries: [{ type: 'event', ref: 'e', daysFromFirst: 3, event }] }))).toContain('CRP: given in words, left out');
});

test('a value stands as it was entered', () => {
  expect(itemText({ name: 'psa', value: 0.123456, unit: 'ng/mL', flag: 'unknown' })).toBe('0.123456 ng/mL, mark of the laboratory not clear');
  expect([flagText('odd'), examinationText('odd')]).toEqual(['', 'odd']);
  expect(['mri', 'blood'].map((examination) => eventTitle({ kind: 'result', examination }))).toEqual(['Result, MRI', 'Result, blood']);
  expect(['procedure', 'medication', 'laboratory', 'note'].map(groupOf)).toEqual(['procedure', 'event', 'result', 'note']);
  expect(today(new Date(2025, 0, 2))).toBe('2025-01-02');
});

test('a finding is known by its outlines and decisions on every date, and a new entry needs one of them', () => {
  const focus = { centre: { slice: 1, row: 2, column: 3 }, centreMm: [0, 0, 0] };
  const area = { ...focus, kind: 'focus', label: 'Left kidney', seriesKey: 'a', findingKey: 'a/findings/focus-left-kidney-1-2-3', dates: [{ seriesKey: 'b', focus }, { seriesKey: 'gone', focus }, { seriesKey: 'c' }] };
  const series = [{ key: 'a', masks: [], findings: [] }, { key: 'b', masks: [{ key: 'b/m', focus: { centreMm: [0, 0, 0] } }], findings: [] }];
  expect(keysOfFinding(area, series)).toEqual({ keys: [area.findingKey, 'b/m', area.findingKey, 'b/findings/focus-left-kidney-1-2-3'], link: 'b/m' });
  expect(keysOfFinding({ ...area, dates: [] }, series).link).toBeUndefined();
  expect(keysOfFinding({ ...area, dates: [] }, [{ ...series[0], findings: [{ key: area.findingKey }] }]).link).toBe(area.findingKey);
});

test('an entry about an organ is found under its name', () => {
  const about = (patch) => ({ key: JSON.stringify(patch), kind: 'note', ...patch });
  const events = [about({ organ: 'leftKidney' }), about({ organ: 'kidney' }), about({ organ: 'kidney', side: 'right' }), about({ organ: 'kidney', side: 'both' }), about({ organ: 'bladder' }), about({})];
  expect(entriesOfStudy(events, { study: { key: 's' }, labels: ['Left kidney', 'Stone'], standing: [] })).toEqual([events[0], events[1], events[3]]);
});

test('the text of a card without facts', () => {
  const text = cardText(cardHistory({ patient: undefined, entries: [], disclaimer: undefined }));
  expect(text).toContain('Patient ID: subject-1');
  expect(text).not.toContain('ABOUT THE PATIENT');
});

test('a share is given in percent, and a difference keeps an error that reaches below 0', () => {
  expect(amountOf({ name: 'calciumShare', value: 0.6, uncertainty: errorOf(0.12) })).toBe('60 ± 12 %');
  expect(measureRow({ name: 'calciumShare', value: 0.6, unit: 'mm' }).value).toBe('0.6 mm');
  expect(amountOf({ name: 'volumeDifferenceMl', value: 1, unit: 'ml', uncertainty: errorOf(3) })).toBe('1 ± 3 ml');
});

test('a focus in an outline with a name of its own keeps that name as its organ', () => {
  expect(organOfFocus({ key: 'a/masks/focus-second-spleen-1-2-3' })).toBe('second spleen');
  expect(organOfFocus({ key: 'a/masks/focus-right-kidney-1-2-3' })).toBe('Right kidney');
});
