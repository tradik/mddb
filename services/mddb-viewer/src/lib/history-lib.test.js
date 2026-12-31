// Events, the history and the explanations: what the screens do not reach.
import { expect, test } from 'vitest';
import { eventRows, eventText, eventTitle, fieldsOf, formOf } from './events';
import { evidenceTexts, focusRequest, lineOf, outdatedText, settingsOf, storedText } from './hypotheses';
import { findingChoices, findingText, findingTitle, historyRows, spanText, STATEMENTS } from './patient-history';
import { historyOf } from '../../test/history-env';

test('events of words this page does not know keep them', () => {
  expect(eventTitle({ kind: 'visit', organ: 'skin', side: 'left' })).toBe('visit, skin, left side');
  expect(eventRows({ test: 'zinc' })).toEqual([['zinc', '']]);
  expect(eventRows({ test: 'other', value: 3, unit: '%' })).toEqual([['Another test', '3 %']]);
  expect(eventText({ kind: 'laboratory', test: 'zinc', note: 'Typed' })).toBe('Laboratory value. zinc. Typed');
});

test('a value without a number has no unit, and fields of another kind are left out', () => {
  expect(fieldsOf({ ...formOf(), date: '2025', kind: 'laboratory', test: 'psa', unit: '%', clearedConfirmedByImaging: 'yes' })).toEqual({ date: '2025', kind: 'laboratory', test: 'psa' });
});

test('spans in days, months and years', () => {
  expect([1, 59, 60, 365, 800].map(spanText)).toEqual(['1 day', '59 days', '2 months', '12 months', '2.2 years']);
});

test('findings and entries of kinds this page does not know', () => {
  expect(findingTitle({ kind: 'shadow', organ: 'liver' })).toBe('shadow, liver');
  expect(findingText({ state: 'moved' })).toBe('moved');
  const history = historyOf({ entries: [{ type: 'decision', ref: 'd', date: '2025-01-01', daysFromFirst: 0, decision: { status: 'open', studyRef: 's' } }, { type: 'study', ref: 's', date: '2025-01-02', daysFromFirst: 1, study: { series: [{ key: 'x', hasPixels: false, sliceCount: 0, analyses: [] }] } }], organs: [{ organ: 'liver', dates: [{ studyRef: 's', state: 'odd' }, { studyRef: 's', state: 'measured' }] }], findings: [] });
  expect(historyRows(history, [STATEMENTS, 'study'])).toMatchObject([{ title: 'open by a clinician', facts: ['Study of 2025-01-02'] }, { gap: '1 day later', seriesKey: undefined, rows: [['Liver', 'odd'], ['Liver', '']] }]);
});

test('a calculation that nothing changed since', () => {
  const calculation = { organ: 'liver', explanations: [], outdated: [], statement: 'A calculation.' };
  expect(historyRows(historyOf({ entries: [{ type: 'calculation', ref: 'c', date: '2025-01-01', calculation }] }), [STATEMENTS])[0].facts).toEqual(['A calculation.']);
});

test('an event can belong to a finding with an outline or a decision', () => {
  expect(findingChoices(historyOf()).map(({ key }) => key)).toEqual(['m2', 'dicom/s2/a/findings/x']);
});

test('a focus is named by its place on the last date it is followed to', () => {
  const area = { label: 'Left kidney', seriesKey: 'a', organKey: 'a/masks/lk', exact: { slice: 1 }, dates: [] };
  const series = [{ key: 'b', masks: [{ key: 'b/masks/lk', label: 'Left kidney' }] }];
  const own = { mask: 'a/masks/lk', centre: { slice: 1 } };
  expect(focusRequest(area, series)).toEqual(own);
  expect(focusRequest({ ...area, dates: [{ seriesKey: 'b', place: { centre: { slice: 9 } } }] }, series)).toEqual({ mask: 'b/masks/lk', centre: { slice: 9 } });
  expect(focusRequest({ ...area, dates: [{ seriesKey: 'b', focus: { centre: { slice: 8 } } }] }, series)).toEqual({ mask: 'b/masks/lk', centre: { slice: 8 } });
  expect(focusRequest({ ...area, dates: [{ seriesKey: 'b' }] }, series)).toEqual(own);
  expect(focusRequest({ ...area, dates: [{ seriesKey: 'c', focus: { centre: { slice: 8 } } }] }, series)).toEqual(own);
});

test('small texts', () => {
  expect(lineOf(3)).toEqual(lineOf(0));
  expect(outdatedText([])).toBeNull();
  expect(storedText({ createdAt: 1700000000 })).toMatch(/2023, \d\d:\d\d$/);
  expect(settingsOf({ a: { value: ' ' }, b: { value: '12.5' } })).toEqual({ factors: { b: { value: 0.125 } } });
  expect(evidenceTexts({ dates: [{ studyDate: '2025', state: 'odd' }], events: [{ key: 'e', date: '2025-01-01', datePrecision: 'day', kind: 'shockWave', reason: 'why' }], notes: [] })).toMatchObject({ dates: ['2025: odd'], events: [{ text: '2025-01-01: Shock wave treatment. Not used: why' }] });
});

test('a decision about a place of a whole series names the analysis and what the server calls the place', () => {
  const factsOf = (place) => historyRows(historyOf({ entries: [{ type: 'decision', ref: 'd', date: '2025-01-01', decision: { status: 'confirmed', place } }] }), [STATEMENTS])[0].facts;
  expect(factsOf({ analysis: 'entheses', state: 'listed', name: 'possibleTendonCalcification left greaterTrochanter' })).toEqual(['About: Tendon attachments: possible tendon calcification left greater trochanter']);
  expect(factsOf({ analysis: 'spine', state: 'listed', name: 'vertebra bodyHeight L3' })).toEqual(['About: Spine: vertebra body height L3']);
  expect(factsOf({ analysis: 'wall', state: 'notListed' })).toEqual(['About: Abdominal wall: the place is not in the stored result any more']);
  expect(factsOf({ analysis: 'newOne', state: 'newState' })).toEqual(['About: newOne: newState']);
});
